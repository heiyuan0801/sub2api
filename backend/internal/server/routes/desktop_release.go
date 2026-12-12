package routes

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

const desktopRepo = "heiyuan0801/opencode-rune"
const desktopReleases = "https://github.com/" + desktopRepo + "/releases/"

var desktopVersion = regexp.MustCompile(`^v?[0-9][0-9A-Za-z._+-]{0,79}$`)

type desktopPackage struct {
	Platform     string         `json:"platform"`
	Architecture string         `json:"arch"`
	Installer    *service.Asset `json:"installer,omitempty"`
	Archive      *service.Asset `json:"archive,omitempty"`
}

type desktopRelease struct {
	Tag         string           `json:"tag"`
	PublishedAt time.Time        `json:"published_at"`
	Notes       string           `json:"notes"`
	URL         string           `json:"url"`
	Checksums   string           `json:"checksums,omitempty"`
	Packages    []desktopPackage `json:"packages"`
	Stale       bool             `json:"stale"`
}

// Only accept assets actually uploaded for this tag by the WeiLai desktop workflow.
// A release can be published while a platform is still building.
func desktopPackages(src service.GitHubRelease) *desktopRelease {
	publishedAt, err := time.Parse(time.RFC3339, src.PublishedAt)
	if err != nil || src.Prerelease || src.Draft || !desktopVersion.MatchString(src.TagName) {
		return nil
	}
	release := &desktopRelease{
		Tag: src.TagName, PublishedAt: publishedAt, Notes: src.Body,
		URL: desktopReleases + "tag/" + src.TagName,
	}
	assets := make(map[string]*service.Asset)
	for _, a := range src.Assets {
		if a.Size > 0 && a.BrowserDownloadURL == desktopReleases+"download/"+src.TagName+"/"+a.Name {
			assets[a.Name] = &service.Asset{Name: a.Name, Size: a.Size, DownloadURL: a.BrowserDownloadURL}
		}
	}
	if sums := assets["SHA256SUMS.txt"]; sums != nil {
		release.Checksums = sums.DownloadURL
	}
	for _, target := range []struct{ platform, arch, installer, archive string }{
		{"macos", "arm64", ".dmg", ".app.zip"},
		{"macos", "x64", ".dmg", ".app.zip"},
		{"windows", "x64", "-setup.exe", ".zip"},
		{"windows", "arm64", "-setup.exe", ".zip"},
	} {
		stem := "WeiLai-" + src.TagName + "-" + target.platform + "-" + target.arch
		p := desktopPackage{
			Platform: target.platform, Architecture: target.arch,
			Installer: assets[stem+target.installer], Archive: assets[stem+target.archive],
		}
		if p.Installer != nil || p.Archive != nil {
			release.Packages = append(release.Packages, p)
		}
	}
	if len(release.Packages) == 0 {
		return nil
	}
	return release
}

// This public feed uses no server updater token, user cookies or request-provided URLs.
func fetchDesktopRelease(client *http.Client) *desktopRelease {
	resp, err := client.Get("https://api.github.com/repos/" + desktopRepo + "/releases/latest")
	if err != nil {
		return nil
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	var release service.GitHubRelease
	if err != nil || len(data) > limit || json.Unmarshal(data, &release) != nil {
		return nil
	}
	return desktopPackages(release)
}

type desktopReleaseCache struct {
	mu                   sync.Mutex
	client               *http.Client
	release              *desktopRelease
	refreshAt, discardAt time.Time
}

func (cache *desktopReleaseCache) current() *desktopRelease {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if !time.Now().Before(cache.refreshAt) {
		if latest := fetchDesktopRelease(cache.client); latest != nil {
			cache.release = latest
			cache.refreshAt = time.Now().Add(10 * time.Minute)
			cache.discardAt = time.Now().Add(24 * time.Hour)
		} else {
			cache.refreshAt = time.Now().Add(time.Minute)
			if cache.release != nil {
				// Never mutate a response which another handler may still be encoding.
				last := *cache.release
				last.Stale = true
				cache.release = &last
			}
		}
	}
	if !time.Now().Before(cache.discardAt) {
		return nil
	}
	return cache.release
}

func newDesktopReleaseHandler() gin.HandlerFunc {
	cache := desktopReleaseCache{client: &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
	return func(c *gin.Context) {
		release := cache.current()
		if release == nil {
			c.Header("Cache-Control", "no-store")
			response.Error(c, http.StatusServiceUnavailable, "Desktop release temporarily unavailable")
			return
		}
		c.Header("Cache-Control", "public, max-age=60")
		response.Success(c, release)
	}
}
