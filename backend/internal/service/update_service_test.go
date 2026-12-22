//go:build unit

package service

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type updateServiceCacheStub struct {
	data string
}

func (s *updateServiceCacheStub) GetUpdateInfo(context.Context) (string, error) {
	if s.data == "" {
		return "", errors.New("cache miss")
	}
	return s.data, nil
}

func (s *updateServiceCacheStub) SetUpdateInfo(_ context.Context, data string, _ time.Duration) error {
	s.data = data
	return nil
}

type updateServiceGitHubClientStub struct {
	recentReleases []*GitHubRelease
	recentErr      error
	requestedRepo  string
	downloadErr    error
}

func (s *updateServiceGitHubClientStub) FetchLatestRelease(context.Context, string) (*GitHubRelease, error) {
	panic("WeiLai updater must list releases to include GitHub prereleases")
}

func (s *updateServiceGitHubClientStub) FetchRecentReleases(_ context.Context, repo string, _ int) ([]*GitHubRelease, error) {
	s.requestedRepo = repo
	return s.recentReleases, s.recentErr
}

func (s *updateServiceGitHubClientStub) DownloadFile(context.Context, string, string, int64) error {
	if s.downloadErr != nil {
		return s.downloadErr
	}
	panic("unexpected release download")
}

func (s *updateServiceGitHubClientStub) FetchChecksumFile(context.Context, string) ([]byte, error) {
	panic("unexpected checksum download")
}

func exampleUpdateRelease(tag string) *GitHubRelease {
	const releaseURL = "https://github.com/heiyuan0801/sub2api/releases/"
	prefix := releaseURL + "download/" + tag + "/"
	archive := releaseArchiveName(tag)
	return &GitHubRelease{
		TagName:    tag,
		HTMLURL:    releaseURL + "tag/" + tag,
		Prerelease: true,
		Assets: []GitHubAsset{
			{Name: archive, BrowserDownloadURL: prefix + archive, Size: 100},
			{Name: "checksums.txt", BrowserDownloadURL: prefix + "checksums.txt", Size: 200},
		},
	}
}

func TestUpdateServiceSelectsLatestCompleteWeiLaiRelease(t *testing.T) {
	draft := exampleUpdateRelease("v0.2.28-weilai.11")
	draft.Draft = true
	missingChecksum := exampleUpdateRelease("v0.2.28-weilai.12")
	missingChecksum.Assets = missingChecksum.Assets[:1]
	foreignArchive := exampleUpdateRelease("v0.2.28-weilai.13")
	foreignArchive.Assets[0].BrowserDownloadURL = "https://github.com/Wei-Shaw/sub2api/releases/download/v0.2.28-weilai.13/" + foreignArchive.Assets[0].Name
	wrongArchive := exampleUpdateRelease("v0.2.28-weilai.14")
	wrongArchive.Assets[0].Name += ".sig"
	wrongArchive.Assets[0].BrowserDownloadURL += ".sig"
	stable := exampleUpdateRelease("v0.2.29")
	stable.Prerelease = false
	client := &updateServiceGitHubClientStub{recentReleases: []*GitHubRelease{
		exampleUpdateRelease("v0.2.28-weilai.9"),
		stable,
		exampleUpdateRelease("v0.2.29-rc.1"),
		draft,
		missingChecksum,
		foreignArchive,
		wrongArchive,
		nil,
		exampleUpdateRelease("v0.2.28-weilai.10"),
	}}
	svc := NewUpdateService(&updateServiceCacheStub{}, client, "0.2.28-weilai.9+plaza.price", "release")

	info, err := svc.CheckUpdate(context.Background(), true)

	require.NoError(t, err)
	require.Equal(t, "heiyuan0801/sub2api", client.requestedRepo)
	require.Equal(t, client.requestedRepo, info.SourceRepository)
	require.Equal(t, "0.2.28-weilai.10", info.LatestVersion)
	require.True(t, info.HasUpdate)
	require.Empty(t, info.Warning)
}

func TestUpdateServiceShowsCachedForkReleaseButDoesNotInstallItWhenGitHubIsDown(t *testing.T) {
	ctx := context.Background()
	client := &updateServiceGitHubClientStub{recentReleases: []*GitHubRelease{exampleUpdateRelease("v0.2.28-weilai.1")}}
	svc := NewUpdateService(&updateServiceCacheStub{}, client, "0.2.27-weilai.5", "release")
	_, err := svc.CheckUpdate(ctx, false)
	require.NoError(t, err)
	client.recentErr = errors.New("github unavailable")

	info, err := svc.CheckUpdate(ctx, true)

	require.NoError(t, err)
	require.True(t, info.Cached)
	require.True(t, info.HasUpdate)
	require.Contains(t, info.Warning, client.recentErr.Error())
	require.ErrorIs(t, svc.PerformUpdate(ctx), client.recentErr)
}

func TestUpdateServicePerformUpdateNoUpdateReturnsSentinel(t *testing.T) {
	svc := NewUpdateService(
		&updateServiceCacheStub{},
		&updateServiceGitHubClientStub{recentReleases: []*GitHubRelease{exampleUpdateRelease("v0.2.28-weilai.10")}},
		"v0.2.28-weilai.10+plaza.price",
		"release",
	)

	require.ErrorIs(t, svc.PerformUpdate(context.Background()), ErrNoUpdateAvailable)
}

func newRollbackTestService(current string, releases []*GitHubRelease) *UpdateService {
	return NewUpdateService(
		&updateServiceCacheStub{},
		&updateServiceGitHubClientStub{recentReleases: releases},
		current,
		"release",
	)
}

func TestUpdateServiceListRollbackVersionsFiltersSortsAndCaps(t *testing.T) {
	draft := exampleUpdateRelease("v0.2.28-weilai.8")
	draft.Draft = true
	releases := []*GitHubRelease{
		exampleUpdateRelease("v0.2.28-weilai.11"),
		exampleUpdateRelease("v0.2.28-weilai.10"),
		exampleUpdateRelease("v0.2.28-rc.2"),
		exampleUpdateRelease("v0.2.28-weilai.7"),
		draft,
		exampleUpdateRelease("v0.2.28-weilai.9"),
		exampleUpdateRelease("v0.2.28-weilai.9"),
		exampleUpdateRelease("v0.2.28-weilai.6"),
		exampleUpdateRelease("v0.2.27"),
		exampleUpdateRelease("v0.2.27-weilai.5"),
	}
	svc := newRollbackTestService("0.2.28-weilai.10", releases)

	versions, err := svc.ListRollbackVersions(context.Background())

	require.NoError(t, err)
	require.Len(t, versions, 3)
	require.Equal(t, "0.2.28-weilai.9", versions[0].Version)
	require.Equal(t, "0.2.28-weilai.7", versions[1].Version)
	require.Equal(t, "0.2.28-weilai.6", versions[2].Version)
}

func TestUpdateServiceListRollbackVersionsEmptyWhenNoneOlder(t *testing.T) {
	svc := newRollbackTestService("0.2.28-weilai.9", []*GitHubRelease{
		exampleUpdateRelease("v0.2.28-weilai.9"),
		exampleUpdateRelease("v0.2.28-weilai.10"),
	})

	versions, err := svc.ListRollbackVersions(context.Background())

	require.NoError(t, err)
	require.Empty(t, versions)
}

func TestUpdateServiceListRollbackVersionsPropagatesFetchError(t *testing.T) {
	svc := NewUpdateService(
		&updateServiceCacheStub{},
		&updateServiceGitHubClientStub{recentErr: errors.New("github unavailable")},
		"0.2.28-weilai.9",
		"release",
	)

	_, err := svc.ListRollbackVersions(context.Background())

	require.Error(t, err)
	require.Contains(t, err.Error(), "github unavailable")
}

func TestUpdateServiceRollbackToVersionRejectsDisallowedTargets(t *testing.T) {
	releases := []*GitHubRelease{
		exampleUpdateRelease("v0.2.28-weilai.11"),
		exampleUpdateRelease("v0.2.28-weilai.10"),
		exampleUpdateRelease("v0.2.28-weilai.9"),
		exampleUpdateRelease("v0.2.28-weilai.8"),
		exampleUpdateRelease("v0.2.28-weilai.7"),
		exampleUpdateRelease("v0.2.28-weilai.6"),
		exampleUpdateRelease("v0.2.27"),
	}
	svc := newRollbackTestService("0.2.28-weilai.10", releases)

	for _, target := range []string{
		"",                  // empty
		"0.2.28-weilai.10",  // current version
		"v0.2.28-weilai.10", // current version with prefix
		"0.2.28-weilai.11",  // newer than current
		"0.2.28-weilai.6",   // older than the 3 most recent
		"0.2.27",            // another channel
		"9.9.9-weilai.2",    // nonexistent
	} {
		err := svc.RollbackToVersion(context.Background(), target)
		require.ErrorIs(t, err, ErrRollbackVersionNotAllowed, "target %q should be rejected", target)
	}
}

func TestUpdateServiceRollbackToVersionAcceptsVPrefix(t *testing.T) {
	downloadErr := errors.New("simulated download failure")
	client := &updateServiceGitHubClientStub{
		recentReleases: []*GitHubRelease{exampleUpdateRelease("v0.2.27-weilai.5")},
		downloadErr:    downloadErr,
	}
	svc := NewUpdateService(&updateServiceCacheStub{}, client, "0.2.28-weilai.1", "release")
	exePath := useTemporaryUpdateExecutable(t, svc)

	require.ErrorIs(t, svc.RollbackToVersion(context.Background(), "v0.2.27-weilai.5"), downloadErr)
	held, err := readAutoUpdateHold(exePath)
	require.NoError(t, err)
	require.Empty(t, held)
}

func TestUpdateServiceBlocksBinaryChangesUntilRestart(t *testing.T) {
	svc := newRollbackTestService("0.2.28-weilai.1", nil)
	svc.restartPending = true

	require.ErrorIs(t, svc.PerformUpdate(context.Background()), ErrUpdateRestartRequired)
	_, err := svc.InstallAutomaticUpdate(context.Background())
	require.ErrorIs(t, err, ErrUpdateRestartRequired)
	require.ErrorIs(t, svc.RollbackToVersion(context.Background(), "0.2.27-weilai.5"), ErrUpdateRestartRequired)
	require.ErrorIs(t, svc.Rollback(), ErrUpdateRestartRequired)
}

func useTemporaryUpdateExecutable(t *testing.T, svc *UpdateService) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sub2api")
	require.NoError(t, os.WriteFile(path, []byte("running binary"), 0755))
	svc.executablePath = func() (string, error) { return path, nil }
	return path
}

func TestAutomaticUpdateHonorsRollbackAfterRestart(t *testing.T) {
	ctx := context.Background()
	running := newRollbackTestService("0.2.28-weilai.10+plaza.price", nil)
	exePath := useTemporaryUpdateExecutable(t, running)
	self, err := os.Executable()
	require.NoError(t, err)
	oldBinary, err := os.ReadFile(self)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(exePath+".backup", oldBinary, 0755))
	require.NoError(t, running.Rollback())
	binary, err := os.ReadFile(exePath)
	require.NoError(t, err)
	require.True(t, bytes.Equal(oldBinary, binary))

	// A second rollback must not release the hold recorded by the first.
	require.NoError(t, writeAutoUpdateHold(exePath, "v0.2.28-weilai.9"))
	hold, err := readAutoUpdateHold(exePath)
	require.NoError(t, err)
	require.Equal(t, "v0.2.28-weilai.10", hold)

	downloadErr := errors.New("download reached")
	client := &updateServiceGitHubClientStub{downloadErr: downloadErr}
	restarted := NewUpdateService(&updateServiceCacheStub{}, client, "0.2.28-weilai.8", "release")
	restarted.executablePath = running.executablePath
	for _, tag := range []string{"v0.2.28-weilai.9", "v0.2.28-weilai.10"} {
		client.recentReleases = []*GitHubRelease{exampleUpdateRelease(tag)}
		_, err := restarted.InstallAutomaticUpdate(ctx)
		require.ErrorIs(t, err, ErrNoUpdateAvailable, "held release %s", tag)
	}
	require.ErrorIs(t, restarted.PerformUpdate(ctx), downloadErr, "manual updates bypass the hold")

	client.recentReleases = []*GitHubRelease{exampleUpdateRelease("v0.2.28-weilai.11")}
	_, err = restarted.InstallAutomaticUpdate(ctx)
	require.ErrorIs(t, err, downloadErr, "a newer release resumes automatic updates")
}

func TestReplaceUpdateBinaryPreservesBackup(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "sub2api")
	staged := filepath.Join(dir, "updated")
	backupTemp := filepath.Join(dir, "previous")
	require.NoError(t, os.WriteFile(target, []byte("old binary"), 0755))
	require.NoError(t, os.WriteFile(staged, []byte("new binary"), 0755))

	require.NoError(t, replaceUpdateBinary(target, staged, backupTemp))

	data, err := os.ReadFile(target)
	require.NoError(t, err)
	require.Equal(t, "new binary", string(data))
	data, err = os.ReadFile(target + ".backup")
	require.NoError(t, err)
	require.Equal(t, "old binary", string(data))
}

func TestExtractUpdateZipReadsOnlyWindowsBinary(t *testing.T) {
	dir := t.TempDir()
	file, err := os.Create(filepath.Join(dir, "release.zip"))
	require.NoError(t, err)
	archive := zip.NewWriter(file)
	entry, err := archive.Create("README.txt")
	require.NoError(t, err)
	_, err = entry.Write([]byte("readme"))
	require.NoError(t, err)
	entry, err = archive.Create("sub2api.exe")
	require.NoError(t, err)
	_, err = entry.Write([]byte("windows binary"))
	require.NoError(t, err)
	require.NoError(t, archive.Close())
	require.NoError(t, file.Close())

	target := filepath.Join(dir, "sub2api")
	require.NoError(t, extractUpdateZip(file.Name(), target))

	data, err := os.ReadFile(target)
	require.NoError(t, err)
	require.Equal(t, "windows binary", string(data))
}

type downloadableGitHubClientStub struct {
	updateServiceGitHubClientStub
	archiveBytes []byte
	archiveName  string
}

func (s *downloadableGitHubClientStub) DownloadFile(_ context.Context, _, dest string, _ int64) error {
	return os.WriteFile(dest, s.archiveBytes, 0o600)
}

func (s *downloadableGitHubClientStub) FetchChecksumFile(context.Context, string) ([]byte, error) {
	sum := sha256.Sum256(s.archiveBytes)
	return []byte(fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), s.archiveName)), nil
}

func buildTarGzWithBinary(t *testing.T, name string, payload []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)
	require.NoError(t, tw.WriteHeader(&tar.Header{
		Name:     name,
		Mode:     0o755,
		Size:     int64(len(payload)),
		Typeflag: tar.TypeReg,
	}))
	_, err := tw.Write(payload)
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	require.NoError(t, gzw.Close())
	return buf.Bytes()
}

func buildZipWithBinary(t *testing.T, name string, payload []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
	require.NoError(t, err)
	_, err = w.Write(payload)
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

func TestUpdateServiceExtractBinarySupportsTarGzAndZip(t *testing.T) {
	svc := NewUpdateService(&updateServiceCacheStub{}, &updateServiceGitHubClientStub{}, "0.1.0", "release")
	dir := t.TempDir()

	t.Run("tar.gz extraction", func(t *testing.T) {
		archivePath := filepath.Join(dir, "sub2api_linux_amd64.tar.gz")
		require.NoError(t, os.WriteFile(archivePath, buildTarGzWithBinary(t, "sub2api", []byte("tar-binary")), 0o600))
		dest := filepath.Join(dir, "out-tar")
		require.NoError(t, svc.extractBinary(archivePath, dest))
		got, err := os.ReadFile(dest)
		require.NoError(t, err)
		require.Equal(t, []byte("tar-binary"), got)
	})

	t.Run("windows zip extraction", func(t *testing.T) {
		archivePath := filepath.Join(dir, "sub2api_windows_amd64.zip")
		require.NoError(t, os.WriteFile(archivePath, buildZipWithBinary(t, "sub2api.exe", []byte("zip-binary")), 0o600))
		dest := filepath.Join(dir, "out-zip.exe")
		require.NoError(t, svc.extractBinary(archivePath, dest))
		got, err := os.ReadFile(dest)
		require.NoError(t, err)
		require.Equal(t, []byte("zip-binary"), got)
	})

	t.Run("zip path traversal rejected", func(t *testing.T) {
		archivePath := filepath.Join(dir, "evil.zip")
		require.NoError(t, os.WriteFile(archivePath, buildZipWithBinary(t, "../sub2api", []byte("evil")), 0o600))
		dest := filepath.Join(dir, "out-evil")
		require.ErrorContains(t, svc.extractBinary(archivePath, dest), "path traversal")
	})
}

func TestUpdateServicePerformUpdateRejectsUnverifiedBinaryAndPreservesCurrent(t *testing.T) {
	dir := t.TempDir()
	exePath := filepath.Join(dir, "sub2api")
	originalBytes := []byte("original-valid-binary")
	require.NoError(t, os.WriteFile(exePath, originalBytes, 0o755))

	release := exampleUpdateRelease("v0.2.0-weilai.1")
	archiveName := release.Assets[0].Name
	badPayload := []byte("corrupted-or-wrong-arch-payload-that-is-not-a-valid-executable-at-all")
	archiveBytes := buildTarGzWithBinary(t, "sub2api", badPayload)
	if runtime.GOOS == "windows" {
		archiveBytes = buildZipWithBinary(t, "sub2api.exe", badPayload)
	}

	gh := &downloadableGitHubClientStub{
		archiveBytes: archiveBytes,
		archiveName:  archiveName,
		updateServiceGitHubClientStub: updateServiceGitHubClientStub{
			recentReleases: []*GitHubRelease{release},
		},
	}

	svc := NewUpdateService(&updateServiceCacheStub{}, gh, "0.1.0", "release")
	svc.executablePath = func() (string, error) { return exePath, nil }
	// Use real production verifier: badPayload is neither ELF/Mach-O/PE nor runnable.
	err := svc.PerformUpdate(context.Background())
	require.ErrorContains(t, err, "binary verification failed")

	// Original binary must remain completely untouched and no stale backup created.
	afterBytes, readErr := os.ReadFile(exePath)
	require.NoError(t, readErr)
	require.Equal(t, originalBytes, afterBytes)
	_, backupErr := os.Stat(exePath + ".backup")
	require.True(t, os.IsNotExist(backupErr))
}

func TestUpdateServicePerformUpdateAndImmediateRollbackUsesCanonicalExePath(t *testing.T) {
	selfExe, err := os.Executable()
	require.NoError(t, err)
	validExeBytes, err := os.ReadFile(selfExe)
	require.NoError(t, err)

	dir := t.TempDir()
	exePath := filepath.Join(dir, "sub2api")
	require.NoError(t, os.WriteFile(exePath, validExeBytes, 0o755))

	release := exampleUpdateRelease("v0.2.0-weilai.1")
	archiveName := release.Assets[0].Name
	archiveBytes := buildTarGzWithBinary(t, "sub2api", validExeBytes)
	if runtime.GOOS == "windows" {
		archiveBytes = buildZipWithBinary(t, "sub2api.exe", validExeBytes)
	}

	gh := &downloadableGitHubClientStub{
		archiveBytes: archiveBytes,
		archiveName:  archiveName,
		updateServiceGitHubClientStub: updateServiceGitHubClientStub{
			recentReleases: []*GitHubRelease{release},
		},
	}

	svc := NewUpdateService(&updateServiceCacheStub{}, gh, "0.1.0", "release")
	svc.executablePath = func() (string, error) { return exePath, nil }
	svc.verifyBinaryFn = func(_ context.Context, path string) error {
		// Verify real platform header check passes on extracted binary.
		info, statErr := os.Stat(path)
		if statErr != nil || info.Size() != int64(len(validExeBytes)) {
			return fmt.Errorf("unexpected extracted binary")
		}
		return nil
	}

	require.NoError(t, svc.PerformUpdate(context.Background()))
	_, err = os.Stat(exePath + ".backup")
	require.NoError(t, err, "backup binary must exist right after update")

	// WeiLai requires a restart between mutations. Simulate the newly started worker.
	require.ErrorIs(t, svc.Rollback(), ErrUpdateRestartRequired)
	restarted := NewUpdateService(&updateServiceCacheStub{}, gh, "0.2.0-weilai.1", "release")
	restarted.executablePath = svc.executablePath
	require.NoError(t, restarted.Rollback())
	_, err = os.Stat(exePath)
	require.NoError(t, err)
	_, err = os.Stat(exePath + ".backup")
	require.True(t, os.IsNotExist(err))
}
