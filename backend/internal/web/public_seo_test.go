package web

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

type blogIndexFixture struct {
	published bool
	cover     string
	err       error
}

func (b *blogIndexFixture) PublicMetadata(_ context.Context, slug string) (*service.BlogPublication, error) {
	if b.err != nil || !b.published || slug != "first-api-call" {
		return nil, b.err
	}
	return &service.BlogPublication{BlogSummary: service.BlogSummary{
		BlogFields: service.BlogFields{Slug: slug, Title: "First API call", Description: "Send your first request."},
		CoverImage: b.cover,
	}}, nil
}

func (b *blogIndexFixture) PublicSlugs(context.Context) ([]string, error) {
	if b.err != nil || !b.published {
		return nil, b.err
	}
	return []string{"first-api-call"}, nil
}

func TestBlogDiscoveryFollowsPublishedSnapshot(t *testing.T) {
	blog := &blogIndexFixture{published: true}
	seo := NewPublicSEO(func(context.Context) (PublicSEOSettings, error) {
		return PublicSEOSettings{SiteName: "Gateway", FrontendURL: "https://gateway.example"}, nil
	}, "", nil, blog)
	head := func(path string) PageMetadata {
		meta, _ := seo.PageMetadata(httptest.NewRequest(http.MethodGet, path, nil))
		return meta
	}
	sitemap := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		seo.Sitemap(w, httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil))
		return w
	}
	index := head("/blog?lang=zh")
	require.Equal(t, "博客 · Gateway", index.Title)
	require.Contains(t, string(index.Structured), `"@type":"Blog"`)
	require.Equal(t, "https://gateway.example/blog", index.Canonical)
	post := head("/blog/first-api-call?lang=zh")
	require.Equal(t, "First API call · Gateway", post.Title)
	require.Equal(t, "https://gateway.example/blog/first-api-call", post.Canonical)
	require.Equal(t, "article", post.OpenGraph.Type)
	require.Equal(t, "https://gateway.example/blog-assets/default-cover.webp", post.OpenGraph.Image)
	blog.cover = "/api/v1/blog/images/7106e072-38f4-47a4-b252-786311714199"
	require.Equal(t, "https://gateway.example"+blog.cover, head("/blog/first-api-call").OpenGraph.Image)
	require.Empty(t, post.OpenGraph.Locale)
	require.Contains(t, string(post.Structured), `"@type":"BlogPosting"`)
	require.NotContains(t, string(post.Structured), "inLanguage")
	require.Contains(t, sitemap().Body.String(), "<loc>https://gateway.example/blog/first-api-call</loc>")
	blog.published = false
	missing := head("/blog/first-api-call")
	require.True(t, missing.NoIndex)
	require.Equal(t, http.StatusNotFound, missing.Status)
	require.Equal(t, http.StatusNotFound, head("/blog/first-api-call?utm_source=post").Status)
	require.Empty(t, missing.Structured)
	require.NotContains(t, sitemap().Body.String(), "first-api-call")
	blog.err = errors.New("temporarily unavailable")
	require.Equal(t, http.StatusServiceUnavailable, head("/blog/first-api-call").Status)
	require.Equal(t, http.StatusServiceUnavailable, sitemap().Code)
}

func TestPublicSEOPageMetadata(t *testing.T) {
	settings := PublicSEOSettings{
		SiteName: "Example", SiteLogo: "/logo.svg", FrontendURL: "https://gateway.example/api-site/", MarketPublic: true,
	}
	loads := 0
	seo := NewPublicSEO(func(context.Context) (PublicSEOSettings, error) {
		loads++
		return settings, nil
	}, "", func(_ context.Context, slug string) (string, string, bool) {
		return "Quickstart", "Connect your client", slug == "quickstart"
	}, nil)
	allAlternates := len(seoLanguages) + 1 // one alternate per language and x-default
	tests := []struct {
		path, title, canonical, lang string
		noIndex                      bool
		alternateCount               int
	}{
		{"/", "AI Model API Gateway · Example", "/home", "en", false, allAlternates},
		{"/home?lang=zh-TW", "AI 模型 API 閘道 · Example", "/home?lang=zh-TW", "zh-Hant", false, allAlternates},
		{"/model-plaza?lang=en", "Model Market · Example", "/model-plaza", "en", false, allAlternates},
		{"/model-market?lang=ja", "モデルマーケット · Example", "/model-plaza?lang=ja", "ja", false, allAlternates},
		{"/model-plaza?lang=de", "Modellkatalog · Example", "/model-plaza?lang=de", "de", false, allAlternates},
		{"/download?lang=zh", "下载 WeiLai 桌面版 · Example", "/download?lang=zh", "zh-Hans", false, allAlternates},
		{path: "/download?invalid=1", noIndex: true},
		{"/docs?lang=ko", "API 문서 · Example", "/docs", "ko", false, 0},
		{"/docs/quickstart", "Quickstart · Example", "/docs/quickstart", "en", false, 0},
		{path: "/model-plaza?embedded=1", noIndex: true},
		{path: "/model-plaza?search=deepseek&lang=zh", noIndex: true},
		{path: "/model-plaza?lang=it", noIndex: true},
		{path: "/model-plaza?lang=zh&lang=ko", noIndex: true},
		{path: "/docs/private-draft", noIndex: true},
		{path: "/docs/batch-image", noIndex: true},
		{path: "/admin/users", noIndex: true},
		{path: "/login", noIndex: true},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "http://untrusted.example"+test.path, nil)
			request.Header.Set("X-Forwarded-Host", "spoofed.example")
			request.Header.Set("X-Forwarded-Proto", "http")
			meta, found := seo.PageMetadata(request)
			require.True(t, found)
			require.Equal(t, test.noIndex, meta.NoIndex)
			require.Equal(t, "https://gateway.example/api-site", meta.SiteURL)
			require.Equal(t, test.title, meta.Title)
			require.Len(t, meta.Alternates, test.alternateCount)
			if test.noIndex {
				require.Empty(t, meta.Canonical)
				require.Nil(t, meta.OpenGraph)
				require.Empty(t, meta.Structured)
				return
			}
			require.Equal(t, test.lang, meta.Language)
			require.Equal(t, "https://gateway.example/api-site"+test.canonical, meta.Canonical)
			require.Equal(t, "https://gateway.example/logo.svg", meta.OpenGraph.Image)
			require.True(t, json.Valid(meta.Structured))
			require.NotContains(t, string(meta.Structured), "AggregateRating")
			require.NotContains(t, string(meta.Structured), "spoofed.example")
			if test.alternateCount > 0 {
				require.Equal(t, "x-default", meta.Alternates[len(meta.Alternates)-1].Lang)
			}
		})
	}
	require.Equal(t, 1, loads)
	settings.MarketPublic = false
	seo.Invalidate()
	meta, _ := seo.PageMetadata(httptest.NewRequest(http.MethodGet, "/model-plaza", nil))
	require.True(t, meta.NoIndex)

	settings.CustomHome, settings.SiteSubtitle = true, "Custom home summary"
	seo.Invalidate()
	customHome, _ := seo.PageMetadata(httptest.NewRequest(http.MethodGet, "/home?lang=zh", nil))
	require.False(t, customHome.NoIndex)
	require.Equal(t, "Example", customHome.Title)
	require.Equal(t, "Custom home summary", customHome.Description)
	require.Equal(t, "https://gateway.example/api-site/home", customHome.Canonical)
	require.Empty(t, customHome.Alternates)
	require.Empty(t, customHome.OpenGraph.Locale)

	settings.BackendMode = true
	seo.Invalidate()
	home, _ := seo.PageMetadata(httptest.NewRequest(http.MethodGet, "/home", nil))
	require.True(t, home.NoIndex)
	require.Empty(t, home.Title)
}

func TestPublicSEODiscovery(t *testing.T) {
	settings := PublicSEOSettings{FrontendURL: "https://gateway.example"}
	var settingErr error
	seo := NewPublicSEO(func(context.Context) (PublicSEOSettings, error) {
		return settings, settingErr
	}, "", func(_ context.Context, _ string) (string, string, bool) {
		return "", "", false
	}, nil)

	readSitemap := func(want int) {
		t.Helper()
		request := httptest.NewRequest(http.MethodGet, "https://untrusted.example/sitemap.xml", nil)
		request.Header.Set("X-Forwarded-Host", "spoofed.example")
		w := httptest.NewRecorder()
		seo.Sitemap(w, request)
		require.Equal(t, "application/xml; charset=utf-8", w.Header().Get("Content-Type"))
		result := struct {
			Name    xml.Name          `xml:"urlset"`
			Entries []seoSitemapEntry `xml:"url"`
		}{}
		require.NoError(t, xml.Unmarshal(w.Body.Bytes(), &result))
		require.Len(t, result.Entries, want)
		require.NotContains(t, w.Body.String(), "spoofed.example")
		require.NotContains(t, w.Body.String(), "embedded")
		if want != 0 {
			require.Contains(t, w.Body.String(), "<loc>https://gateway.example/download</loc>")
			require.Contains(t, w.Body.String(), `xmlns="http://www.sitemaps.org/schemas/sitemap/0.9"`)
			require.Contains(t, w.Body.String(), `xmlns:xhtml="http://www.w3.org/1999/xhtml"`)
			if settings.CustomHome {
				require.NotContains(t, w.Body.String(), "/home?lang=")
			} else {
				require.Contains(t, w.Body.String(), `<xhtml:link hreflang="zh-Hans" href="https://gateway.example/home?lang=zh" rel="alternate"></xhtml:link>`)
			}
			require.Equal(t, "https://gateway.example/home", result.Entries[0].URL)
			require.Equal(t, "https://gateway.example/docs", result.Entries[len(result.Entries)-1].URL)
		}
	}
	readRobots := func(wantSitemap bool) {
		t.Helper()
		w := httptest.NewRecorder()
		seo.Robots(w, httptest.NewRequest(http.MethodGet, "https://untrusted.example/robots.txt", nil))
		require.Equal(t, "text/plain; charset=utf-8", w.Header().Get("Content-Type"))
		require.Contains(t, w.Body.String(), "User-agent: *\nAllow: /\n")
		require.NotContains(t, w.Body.String(), "Disallow:")
		if wantSitemap {
			require.Contains(t, w.Body.String(), "Sitemap: https://gateway.example/sitemap.xml\n")
		} else {
			require.NotContains(t, w.Body.String(), "Sitemap:")
		}
	}
	readSitemap(2*len(seoLanguages) + 1)
	readRobots(true)
	settings.MarketPublic = true
	seo.Invalidate()
	readSitemap(3*len(seoLanguages) + 1)
	settings.CustomHome = true
	seo.Invalidate()
	readSitemap(2*len(seoLanguages) + 2)
	settings.CustomHome = false
	settings.BackendMode = true
	seo.Invalidate()
	readSitemap(0)
	readRobots(false)

	settings.BackendMode = false
	settings.FrontendURL = "https://gateway.example?unsafe=x"
	seo.Invalidate()
	readSitemap(0)
	readRobots(false)
	meta, _ := seo.PageMetadata(httptest.NewRequest(http.MethodGet, "https://untrusted.example/home", nil))
	require.False(t, meta.NoIndex)
	require.Empty(t, meta.SiteURL)
	require.Empty(t, meta.Canonical)

	settingErr = errors.New("temporary database error")
	seo.Invalidate()
	readSitemap(0)
	readRobots(false)
	failed, _ := seo.PageMetadata(httptest.NewRequest(http.MethodGet, "/home?lang=zh", nil))
	require.True(t, failed.NoIndex)
}
