package service

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/sysutil"
	"golang.org/x/mod/semver"
)

var (
	ErrNoUpdateAvailable         = infraerrors.Conflict("ALREADY_UP_TO_DATE", "no update available; current version is latest")
	ErrRollbackVersionNotAllowed = infraerrors.BadRequest("ROLLBACK_VERSION_NOT_ALLOWED", "version is not in the allowed rollback list")
	ErrUpdateRestartRequired     = infraerrors.Conflict("UPDATE_RESTART_REQUIRED", "restart the service to activate the staged binary")
	weiLaiReleaseTag             = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+-weilai\.[0-9]+$`)
)

const (
	updateCacheTTL   = 1200 // 20 minutes
	githubRepo       = "heiyuan0801/sub2api"
	updateHoldSuffix = ".auto-update-hold"

	// Security: max download size (500MB)
	maxDownloadSize = 500 * 1024 * 1024

	// Rollback: expose at most the 3 most recent versions older than current
	maxRollbackVersions = 3
	// Fetch a wider window so packaging jobs and other release channels can be skipped.
	releaseFetchPageSize = 30
)

// UpdateCache defines cache operations for update service
type UpdateCache interface {
	GetUpdateInfo(ctx context.Context) (string, error)
	SetUpdateInfo(ctx context.Context, data string, ttl time.Duration) error
}

// GitHubReleaseClient 获取 GitHub release 信息的接口
type GitHubReleaseClient interface {
	FetchLatestRelease(ctx context.Context, repo string) (*GitHubRelease, error)
	FetchRecentReleases(ctx context.Context, repo string, perPage int) ([]*GitHubRelease, error)
	DownloadFile(ctx context.Context, url, dest string, maxSize int64) error
	FetchChecksumFile(ctx context.Context, url string) ([]byte, error)
}

// UpdateService handles software updates
type UpdateService struct {
	cache          UpdateCache
	githubClient   GitHubReleaseClient
	currentVersion string
	buildType      string // "source" for manual builds, "release" for CI builds
	executablePath func() (string, error)
	verifyBinaryFn func(context.Context, string) error
	installMu      sync.Mutex
	restartPending bool
}

// NewUpdateService creates a new UpdateService
func NewUpdateService(cache UpdateCache, githubClient GitHubReleaseClient, version, buildType string) *UpdateService {
	return &UpdateService{
		cache:          cache,
		githubClient:   githubClient,
		currentVersion: version,
		buildType:      buildType,
		executablePath: sysutil.ExecutablePath,
	}
}

// UpdateInfo contains update information
type UpdateInfo struct {
	SourceRepository string       `json:"source_repository"`
	CurrentVersion   string       `json:"current_version"`
	LatestVersion    string       `json:"latest_version"`
	HasUpdate        bool         `json:"has_update"`
	ReleaseInfo      *ReleaseInfo `json:"release_info,omitempty"`
	Cached           bool         `json:"cached"`
	Warning          string       `json:"warning,omitempty"`
	BuildType        string       `json:"build_type"` // "source" or "release"
}

// ReleaseInfo contains GitHub release details
type ReleaseInfo struct {
	Name        string  `json:"name"`
	Body        string  `json:"body"`
	PublishedAt string  `json:"published_at"`
	HTMLURL     string  `json:"html_url"`
	Assets      []Asset `json:"assets,omitempty"`
}

// Asset represents a release asset
type Asset struct {
	Name        string `json:"name"`
	DownloadURL string `json:"download_url"`
	Size        int64  `json:"size"`
}

// GitHubRelease represents GitHub API response
type GitHubRelease struct {
	TagName     string        `json:"tag_name"`
	Name        string        `json:"name"`
	Body        string        `json:"body"`
	PublishedAt string        `json:"published_at"`
	HTMLURL     string        `json:"html_url"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
	Assets      []GitHubAsset `json:"assets"`
}

// RollbackVersion describes a release version the system can roll back to
type RollbackVersion struct {
	Version     string `json:"version"` // without "v" prefix, e.g. "0.1.146"
	PublishedAt string `json:"published_at"`
	HTMLURL     string `json:"html_url"`
}

type GitHubAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

// CheckUpdate checks for available updates
func (s *UpdateService) CheckUpdate(ctx context.Context, force bool) (*UpdateInfo, error) {
	// Try cache first
	if !force {
		if cached, err := s.getFromCache(ctx); err == nil && cached != nil {
			return cached, nil
		}
	}

	// Fetch from GitHub
	info, err := s.fetchLatestRelease(ctx)
	if err != nil {
		// Return cached on error
		if cached, cacheErr := s.getFromCache(ctx); cacheErr == nil && cached != nil {
			cached.Warning = "Using cached data: " + err.Error()
			return cached, nil
		}
		return &UpdateInfo{
			SourceRepository: githubRepo,
			CurrentVersion:   s.currentVersion,
			LatestVersion:    s.currentVersion,
			HasUpdate:        false,
			Warning:          err.Error(),
			BuildType:        s.buildType,
		}, nil
	}

	// Cache result
	s.saveToCache(ctx, info)
	return info, nil
}

// PerformUpdate downloads and applies the update
// Uses atomic file replacement pattern for safe in-place updates
func (s *UpdateService) PerformUpdate(ctx context.Context) error {
	_, err := s.installLatestUpdate(ctx, false)
	return err
}

// InstallAutomaticUpdate skips releases at or below the version last rolled back.
func (s *UpdateService) InstallAutomaticUpdate(ctx context.Context) (string, error) {
	return s.installLatestUpdate(ctx, true)
}

func (s *UpdateService) installLatestUpdate(ctx context.Context, automatic bool) (string, error) {
	s.installMu.Lock()
	defer s.installMu.Unlock()
	if s.restartPending {
		return "", ErrUpdateRestartRequired
	}

	// Only install assets from a fresh release listing. The check endpoint may show
	// cached metadata if GitHub is temporarily unavailable.
	info, err := s.fetchLatestRelease(ctx)
	if err != nil {
		return "", err
	}
	s.saveToCache(ctx, info)

	if !info.HasUpdate {
		return "", ErrNoUpdateAvailable
	}

	exePath, err := s.resolvedExecutablePath()
	if err != nil {
		return "", err
	}
	if automatic {
		heldVersion, err := readAutoUpdateHold(exePath)
		if err != nil {
			return "", err
		}
		if heldVersion != "" && compareVersions(info.LatestVersion, heldVersion) <= 0 {
			return "", ErrNoUpdateAvailable
		}
	}

	if err := s.applyReleaseAssets(ctx, exePath, "v"+info.LatestVersion, info.ReleaseInfo.Assets, false); err != nil {
		return "", err
	}
	s.restartPending = true
	return info.LatestVersion, nil
}

// applyReleaseAssets downloads the platform archive from the given release assets,
// verifies its checksum, and atomically swaps the running binary.
// Shared by PerformUpdate (latest) and RollbackToVersion (specific older version).
func (s *UpdateService) applyReleaseAssets(ctx context.Context, exePath, tag string, releaseAssets []Asset, rollback bool) error {
	archive, checksum, err := findReleaseAssets(tag, releaseAssets)
	if err != nil {
		return err
	}

	exeDir := filepath.Dir(exePath)

	// Create temp directory in the SAME directory as executable
	// This ensures os.Rename is atomic (same filesystem)
	tempDir, err := os.MkdirTemp(exeDir, ".sub2api-update-*")
	if err != nil {
		return fmt.Errorf("failed to create temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(tempDir) }()

	// Download archive
	archivePath := filepath.Join(tempDir, archive.Name)
	if err := s.githubClient.DownloadFile(ctx, archive.DownloadURL, archivePath, maxDownloadSize); err != nil {
		return fmt.Errorf("download failed: %w", err)
	}

	if err := s.verifyChecksum(ctx, archivePath, checksum.DownloadURL); err != nil {
		return fmt.Errorf("checksum verification failed: %w", err)
	}

	// Extract binary from archive
	extractedName := "sub2api"
	if runtime.GOOS == "windows" {
		extractedName += ".exe"
	}
	newBinaryPath := filepath.Join(tempDir, extractedName)
	if err := s.extractBinary(archivePath, newBinaryPath); err != nil {
		return fmt.Errorf("extraction failed: %w", err)
	}

	// Set executable permission before replacement
	if err := os.Chmod(newBinaryPath, 0755); err != nil {
		return fmt.Errorf("chmod failed: %w", err)
	}

	if err := s.verifyBinary(ctx, newBinaryPath); err != nil {
		return fmt.Errorf("binary verification failed: %w", err)
	}

	if rollback {
		if err := writeAutoUpdateHold(exePath, s.currentVersion); err != nil {
			return err
		}
	}
	return replaceUpdateBinary(exePath, newBinaryPath, filepath.Join(tempDir, "previous"))
}

func (s *UpdateService) resolvedExecutablePath() (string, error) {
	exePath, err := s.executablePath()
	if err != nil {
		return "", fmt.Errorf("failed to get executable path: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(exePath)
	if err != nil {
		return "", fmt.Errorf("failed to resolve symlinks: %w", err)
	}
	return resolved, nil
}

func (s *UpdateService) verifyBinary(ctx context.Context, path string) error {
	if s.verifyBinaryFn != nil {
		return s.verifyBinaryFn(ctx, path)
	}
	return sysutil.VerifyBinaryRunnable(ctx, path)
}

func readAutoUpdateHold(exePath string) (string, error) {
	data, err := os.ReadFile(exePath + updateHoldSuffix)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read automatic update hold: %w", err)
	}
	version := strings.TrimSpace(string(data))
	if !semver.IsValid(version) {
		return "", fmt.Errorf("automatic update hold is not a semantic version")
	}
	return version, nil
}

func writeAutoUpdateHold(exePath, currentVersion string) error {
	current := semver.Canonical("v" + strings.TrimPrefix(strings.TrimSpace(currentVersion), "v"))
	if current == "" {
		return nil
	}
	held, err := readAutoUpdateHold(exePath)
	if err != nil {
		return err
	}
	if semver.Compare(current, held) <= 0 {
		return nil
	}

	temp, err := os.CreateTemp(filepath.Dir(exePath), ".sub2api-update-hold-*")
	if err != nil {
		return fmt.Errorf("create automatic update hold: %w", err)
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	_, writeErr := temp.WriteString(current + "\n")
	closeErr := temp.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return fmt.Errorf("write automatic update hold: %w", err)
	}
	if err := os.Rename(temp.Name(), exePath+updateHoldSuffix); err != nil {
		return fmt.Errorf("publish automatic update hold: %w", err)
	}
	return nil
}

func replaceUpdateBinary(exePath, newBinaryPath, tempBackupPath string) error {
	// Keep the original executable reachable even if the process stops mid-update.
	if err := os.Link(exePath, tempBackupPath); err != nil {
		return fmt.Errorf("backup failed: %w", err)
	}
	if err := os.Rename(tempBackupPath, exePath+".backup"); err != nil {
		return fmt.Errorf("publish backup failed: %w", err)
	}
	if err := os.Rename(newBinaryPath, exePath); err != nil {
		return fmt.Errorf("replace failed: %w", err)
	}
	return nil
}

// Rollback restores the previous version
func (s *UpdateService) Rollback() error {
	s.installMu.Lock()
	defer s.installMu.Unlock()
	if s.restartPending {
		return ErrUpdateRestartRequired
	}

	exePath, err := s.resolvedExecutablePath()
	if err != nil {
		return err
	}

	backupFile := exePath + ".backup"
	if _, err := os.Stat(backupFile); err != nil {
		return fmt.Errorf("access rollback backup: %w", err)
	}
	if err := sysutil.VerifyBinaryForCurrentPlatform(backupFile); err != nil {
		return fmt.Errorf("backup binary verification failed: %w", err)
	}
	if err := writeAutoUpdateHold(exePath, s.currentVersion); err != nil {
		return err
	}

	// Replace current with backup
	if err := os.Rename(backupFile, exePath); err != nil {
		return fmt.Errorf("rollback failed: %w", err)
	}

	s.restartPending = true
	return nil
}

// ListRollbackVersions returns up to maxRollbackVersions release versions that are
// strictly older than the current version (the current version itself is excluded),
// newest first, following the same release channel as updates.
func (s *UpdateService) ListRollbackVersions(ctx context.Context) ([]RollbackVersion, error) {
	releases, err := s.fetchRollbackCandidates(ctx)
	if err != nil {
		return nil, err
	}

	versions := make([]RollbackVersion, 0, len(releases))
	for _, r := range releases {
		versions = append(versions, RollbackVersion{
			Version:     strings.TrimPrefix(r.TagName, "v"),
			PublishedAt: r.PublishedAt,
			HTMLURL:     r.HTMLURL,
		})
	}
	return versions, nil
}

// RollbackToVersion downloads and installs a specific older version.
// The target must be one of the versions returned by ListRollbackVersions;
// anything else (including the current version) is rejected.
func (s *UpdateService) RollbackToVersion(ctx context.Context, version string) error {
	s.installMu.Lock()
	defer s.installMu.Unlock()
	if s.restartPending {
		return ErrUpdateRestartRequired
	}

	target := strings.TrimPrefix(strings.TrimSpace(version), "v")
	if target == "" {
		return ErrRollbackVersionNotAllowed
	}

	releases, err := s.fetchRollbackCandidates(ctx)
	if err != nil {
		return err
	}

	var match *GitHubRelease
	for _, r := range releases {
		if strings.TrimPrefix(r.TagName, "v") == target {
			match = r
			break
		}
	}
	if match == nil {
		return ErrRollbackVersionNotAllowed
	}

	exePath, err := s.resolvedExecutablePath()
	if err != nil {
		return err
	}
	if err := s.applyReleaseAssets(ctx, exePath, match.TagName, releaseAssets(match), true); err != nil {
		return err
	}
	s.restartPending = true
	return nil
}

// fetchRollbackCandidates fetches recent releases and keeps the newest
// maxRollbackVersions entries strictly older than the current version.
func (s *UpdateService) fetchRollbackCandidates(ctx context.Context) ([]*GitHubRelease, error) {
	releases, err := s.fetchCompatibleReleases(ctx)
	if err != nil {
		return nil, err
	}

	candidates := make([]*GitHubRelease, 0, maxRollbackVersions)
	for _, r := range releases {
		if compareVersions(r.TagName, s.currentVersion) >= 0 {
			continue
		}
		candidates = append(candidates, r)
		if len(candidates) == maxRollbackVersions {
			break
		}
	}
	return candidates, nil
}

func (s *UpdateService) fetchLatestRelease(ctx context.Context) (*UpdateInfo, error) {
	releases, err := s.fetchCompatibleReleases(ctx)
	if err != nil {
		return nil, err
	}
	if len(releases) == 0 {
		return nil, fmt.Errorf("no compatible WeiLai release with checksums for %s/%s", runtime.GOOS, runtime.GOARCH)
	}

	release := releases[0]
	latestVersion := strings.TrimPrefix(release.TagName, "v")
	return &UpdateInfo{
		SourceRepository: githubRepo,
		CurrentVersion:   s.currentVersion,
		LatestVersion:    latestVersion,
		HasUpdate:        compareVersions(s.currentVersion, latestVersion) < 0,
		ReleaseInfo: &ReleaseInfo{
			Name:        release.Name,
			Body:        release.Body,
			PublishedAt: release.PublishedAt,
			HTMLURL:     release.HTMLURL,
			Assets:      releaseAssets(release),
		},
		Cached:    false,
		BuildType: s.buildType,
	}, nil
}

func (s *UpdateService) fetchCompatibleReleases(ctx context.Context) ([]*GitHubRelease, error) {
	releases, err := s.githubClient.FetchRecentReleases(ctx, githubRepo, releaseFetchPageSize)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(releases))
	compatible := make([]*GitHubRelease, 0, len(releases))
	for _, release := range releases {
		if release == nil || release.Draft || !isWeiLaiReleaseTag(release.TagName) || seen[release.TagName] {
			continue
		}
		if _, _, err := findReleaseAssets(release.TagName, releaseAssets(release)); err != nil {
			continue
		}
		seen[release.TagName] = true
		compatible = append(compatible, release)
	}
	sort.Slice(compatible, func(i, j int) bool {
		return compareVersions(compatible[i].TagName, compatible[j].TagName) > 0
	})
	return compatible, nil
}

func isWeiLaiReleaseTag(tag string) bool {
	return weiLaiReleaseTag.MatchString(tag) && semver.IsValid(tag)
}

func releaseAssets(release *GitHubRelease) []Asset {
	assets := make([]Asset, len(release.Assets))
	for i, a := range release.Assets {
		assets[i] = Asset{Name: a.Name, DownloadURL: a.BrowserDownloadURL, Size: a.Size}
	}
	return assets
}

func releaseArchiveName(tag string) string {
	ext := ".tar.gz"
	if runtime.GOOS == "windows" {
		ext = ".zip"
	}
	return fmt.Sprintf("sub2api_%s_%s_%s%s", strings.TrimPrefix(tag, "v"), runtime.GOOS, runtime.GOARCH, ext)
}

func findReleaseAssets(tag string, assets []Asset) (archive Asset, checksum Asset, err error) {
	archiveName := releaseArchiveName(tag)
	downloadPrefix := "https://github.com/" + githubRepo + "/releases/download/" + url.PathEscape(tag) + "/"
	for _, asset := range assets {
		// Bind both URLs to this repository, exact release and filename. The download
		// client separately validates GitHub's redirects to its release asset CDN.
		if asset.DownloadURL != downloadPrefix+url.PathEscape(asset.Name) || asset.Size <= 0 {
			continue
		}
		switch asset.Name {
		case archiveName:
			if asset.Size <= maxDownloadSize {
				archive = asset
			}
		case "checksums.txt":
			checksum = asset
		}
	}
	if archive.DownloadURL == "" {
		return archive, checksum, fmt.Errorf("no compatible release found for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	if checksum.DownloadURL == "" {
		return archive, checksum, fmt.Errorf("no checksums.txt found for release %s", tag)
	}
	return archive, checksum, nil
}

func (s *UpdateService) verifyChecksum(ctx context.Context, filePath, checksumURL string) error {
	// Download checksums file
	checksumData, err := s.githubClient.FetchChecksumFile(ctx, checksumURL)
	if err != nil {
		return fmt.Errorf("failed to download checksums: %w", err)
	}

	// Calculate file hash
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	actualHash := hex.EncodeToString(h.Sum(nil))

	// Find expected hash in checksums file
	fileName := filepath.Base(filePath)
	scanner := bufio.NewScanner(strings.NewReader(string(checksumData)))
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.Fields(line)
		if len(parts) == 2 && parts[1] == fileName {
			if parts[0] == actualHash {
				return nil
			}
			return fmt.Errorf("checksum mismatch: expected %s, got %s", parts[0], actualHash)
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}

	return fmt.Errorf("checksum not found for %s", fileName)
}

func (s *UpdateService) extractBinary(archivePath, destPath string) error {
	if strings.HasSuffix(archivePath, ".zip") {
		return extractUpdateZip(archivePath, destPath)
	}

	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	gzr, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer func() { _ = gzr.Close() }()

	tr := tar.NewReader(gzr)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if strings.Contains(hdr.Name, "..") {
			return fmt.Errorf("path traversal attempt detected: %s", hdr.Name)
		}
		if hdr.Typeflag == tar.TypeReg && filepath.Base(hdr.Name) == "sub2api" {
			if hdr.Size <= 0 || hdr.Size > maxDownloadSize {
				return fmt.Errorf("invalid binary size: %d bytes", hdr.Size)
			}
			return writeUpdateBinary(destPath, tr)
		}
	}
	return fmt.Errorf("binary not found in archive")
}

func extractUpdateZip(archivePath, destPath string) error {
	archive, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer func() { _ = archive.Close() }()
	for _, file := range archive.File {
		if strings.Contains(file.Name, "..") {
			return fmt.Errorf("path traversal attempt detected: %s", file.Name)
		}
		if !file.Mode().IsRegular() || (filepath.Base(file.Name) != "sub2api.exe" && filepath.Base(file.Name) != "sub2api") {
			continue
		}
		if file.UncompressedSize64 == 0 || file.UncompressedSize64 > maxDownloadSize {
			return fmt.Errorf("invalid binary size: %d bytes", file.UncompressedSize64)
		}
		reader, err := file.Open()
		if err != nil {
			return err
		}
		defer func() { _ = reader.Close() }()
		return writeUpdateBinary(destPath, reader)
	}
	return fmt.Errorf("binary not found in archive")
}

func writeUpdateBinary(destPath string, reader io.Reader) error {
	out, err := os.Create(destPath)
	if err != nil {
		return err
	}

	written, copyErr := io.Copy(out, io.LimitReader(reader, maxDownloadSize+1))
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if written == 0 || written > maxDownloadSize {
		return fmt.Errorf("invalid binary size: %d bytes", written)
	}
	return closeErr
}

func (s *UpdateService) getFromCache(ctx context.Context) (*UpdateInfo, error) {
	data, err := s.cache.GetUpdateInfo(ctx)
	if err != nil {
		return nil, err
	}

	var cached struct {
		Latest      string       `json:"latest"`
		ReleaseInfo *ReleaseInfo `json:"release_info"`
		Timestamp   int64        `json:"timestamp"`
	}
	if err := json.Unmarshal([]byte(data), &cached); err != nil {
		return nil, err
	}

	if time.Now().Unix()-cached.Timestamp > updateCacheTTL {
		return nil, fmt.Errorf("cache expired")
	}
	tag := "v" + cached.Latest
	if !isWeiLaiReleaseTag(tag) || cached.ReleaseInfo == nil {
		return nil, fmt.Errorf("invalid cached WeiLai release")
	}
	if _, _, err := findReleaseAssets(tag, cached.ReleaseInfo.Assets); err != nil {
		return nil, err
	}

	return &UpdateInfo{
		SourceRepository: githubRepo,
		CurrentVersion:   s.currentVersion,
		LatestVersion:    cached.Latest,
		HasUpdate:        compareVersions(s.currentVersion, cached.Latest) < 0,
		ReleaseInfo:      cached.ReleaseInfo,
		Cached:           true,
		BuildType:        s.buildType,
	}, nil
}

func (s *UpdateService) saveToCache(ctx context.Context, info *UpdateInfo) {
	cacheData := struct {
		Latest      string       `json:"latest"`
		ReleaseInfo *ReleaseInfo `json:"release_info"`
		Timestamp   int64        `json:"timestamp"`
	}{
		Latest:      info.LatestVersion,
		ReleaseInfo: info.ReleaseInfo,
		Timestamp:   time.Now().Unix(),
	}

	data, _ := json.Marshal(cacheData)
	_ = s.cache.SetUpdateInfo(ctx, string(data), time.Duration(updateCacheTTL)*time.Second)
}

// compareVersions compares two semantic versions
func compareVersions(current, latest string) int {
	return semver.Compare("v"+strings.TrimPrefix(strings.TrimSpace(current), "v"), "v"+strings.TrimPrefix(strings.TrimSpace(latest), "v"))
}
