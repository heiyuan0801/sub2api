package routes

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func desktopFixture() service.GitHubRelease {
	const tag = "v2026.12.11"
	source := service.GitHubRelease{
		TagName: tag, PublishedAt: "2026-12-11T06:45:48Z", Body: "## Updates",
	}
	for _, name := range []string{
		"WeiLai-v2026.12.11-windows-x64-setup.exe", "WeiLai-v2026.12.11-windows-x64.zip",
		"WeiLai-v2026.12.11-macos-x64.dmg", "WeiLai-v2026.12.11-macos-x64.app.zip",
		"WeiLai-v2026.12.11-windows-arm64-setup.exe", "WeiLai-v2026.12.11-windows-arm64.zip",
		"WeiLai-v2026.12.11-macos-arm64.dmg", "WeiLai-v2026.12.11-macos-arm64.app.zip",
		"SHA256SUMS.txt", "stable.json",
	} {
		source.Assets = append(source.Assets, service.GitHubAsset{
			Name: name, BrowserDownloadURL: desktopReleases + "download/" + tag + "/" + name, Size: 12345,
		})
	}
	return source
}

func TestDesktopPackages(t *testing.T) {
	source := desktopFixture()
	out := desktopPackages(source)
	require.NotNil(t, out)
	require.Len(t, out.Packages, 4)
	require.Equal(t, "macos", out.Packages[0].Platform)
	require.Equal(t, "arm64", out.Packages[0].Architecture)
	require.Equal(t, "windows", out.Packages[2].Platform)
	require.Equal(t, "x64", out.Packages[2].Architecture)
	require.Equal(t, source.Assets[8].BrowserDownloadURL, out.Checksums)
	require.Equal(t, source.Body, out.Notes)
	for _, p := range out.Packages {
		require.NotNil(t, p.Installer)
		require.NotNil(t, p.Archive)
		require.Equal(t, desktopReleases+"download/"+out.Tag+"/"+p.Installer.Name, p.Installer.DownloadURL)
		require.Equal(t, int64(12345), p.Archive.Size)
	}

	source.Assets = source.Assets[:4]
	source.Assets[0].BrowserDownloadURL = "https://example.org/other.exe"
	source.Assets[2].Size = 0
	source.Assets[3].BrowserDownloadURL = desktopReleases + "download/another-tag/" + source.Assets[3].Name
	out = desktopPackages(source)
	require.NotNil(t, out)
	require.Len(t, out.Packages, 1)
	require.Nil(t, out.Packages[0].Installer)
	require.Equal(t, source.Assets[1].BrowserDownloadURL, out.Packages[0].Archive.DownloadURL)
	require.Empty(t, out.Checksums)

	for _, mutate := range []func(*service.GitHubRelease){
		func(r *service.GitHubRelease) { r.Draft = true },
		func(r *service.GitHubRelease) { r.Prerelease = true },
		func(r *service.GitHubRelease) { r.PublishedAt = "" },
		func(r *service.GitHubRelease) { r.TagName = "../other" },
		func(r *service.GitHubRelease) { r.Assets = r.Assets[8:] },
	} {
		invalid := desktopFixture()
		mutate(&invalid)
		require.Nil(t, desktopPackages(invalid))
	}
}

func TestDesktopReleaseCache(t *testing.T) {
	body, err := json.Marshal(desktopFixture())
	require.NoError(t, err)
	calls, status := 0, http.StatusOK
	cache := desktopReleaseCache{client: &http.Client{Transport: kumaRoundTripper(func(req *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "https://api.github.com/repos/heiyuan0801/opencode-rune/releases/latest", req.URL.String())
		require.Empty(t, req.Header.Get("Authorization"))
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})}}
	first := cache.current()
	require.NotNil(t, first)
	require.Same(t, first, cache.current())
	require.Equal(t, 1, calls)
	status = http.StatusForbidden
	cache.refreshAt = time.Time{}
	require.True(t, cache.current().Stale)
	require.False(t, first.Stale)
	require.True(t, cache.current().Stale)
	require.Equal(t, 2, calls)
	cache.discardAt = time.Time{}
	require.Nil(t, cache.current())
	status = http.StatusOK
	cache.refreshAt = time.Time{}
	require.False(t, cache.current().Stale)
	require.Equal(t, 3, calls)
}
