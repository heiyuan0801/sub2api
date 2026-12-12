package web

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

const (
	seoHomePath     = "/home"
	seoMarketPath   = "/model-plaza"
	seoDownloadPath = "/download"
	seoDocsPath     = "/docs"
	seoBlogPath     = "/blog"
	seoSettingsTTL  = 15 * time.Second
)

type PublicSEOSettings struct {
	SiteName     string
	SiteLogo     string
	FrontendURL  string
	BackendMode  bool
	MarketPublic bool
	CustomHome   bool
	SiteSubtitle string
}

// BlogIndex reads only publicly released article snapshots.
type BlogIndex interface {
	PublicMetadata(context.Context, string) (*service.BlogPublication, error)
	PublicSlugs(context.Context) ([]string, error)
}

type PublicSEO struct {
	load           func(context.Context) (PublicSEOSettings, error)
	docs           func(context.Context, string) (string, string, bool)
	blog           BlogIndex
	fallbackURL    string
	mu             sync.Mutex
	settings       PublicSEOSettings
	settingsLoaded bool
	settingsExpiry time.Time
}

func NewPublicSEO(load func(context.Context) (PublicSEOSettings, error), fallbackURL string, docs func(context.Context, string) (string, string, bool), blog BlogIndex) *PublicSEO {
	return &PublicSEO{load: load, fallbackURL: seoSiteURL(fallbackURL), docs: docs, blog: blog}
}

func (s *PublicSEO) Invalidate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settingsExpiry = time.Time{}
}

func (s *PublicSEO) snapshot(ctx context.Context) (PublicSEOSettings, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Only site settings are shared. Locales, route metadata and distinction
	// between public and authenticated documents are resolved per request.
	if time.Now().Before(s.settingsExpiry) {
		return s.settings, s.settingsLoaded
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	settings, err := s.load(ctx)
	if err != nil {
		// A temporary settings failure is noindex and retried quickly without
		// making every request wait on the same unavailable database.
		s.settings = PublicSEOSettings{FrontendURL: s.fallbackURL}
		s.settingsLoaded, s.settingsExpiry = false, time.Now().Add(time.Second)
		return s.settings, false
	}
	settings.FrontendURL = seoSiteURL(settings.FrontendURL)
	if settings.FrontendURL == "" {
		settings.FrontendURL = s.fallbackURL
	}
	if settings.SiteName = strings.TrimSpace(settings.SiteName); settings.SiteName == "" {
		settings.SiteName = "Sub2API"
	}
	s.settings, s.settingsExpiry = settings, time.Now().Add(seoSettingsTTL)
	s.settingsLoaded = true
	return settings, true
}

func (s *PublicSEO) PageMetadata(request *http.Request) (PageMetadata, bool) {
	settings, loaded := s.snapshot(request.Context())
	meta := PageMetadata{SiteURL: settings.FrontendURL, NoIndex: true}
	if !loaded || settings.BackendMode {
		return meta, true
	}
	language, validQuery := seoRequestLanguage(request.URL.RawQuery)
	meta.Language = language.tag
	path := strings.TrimSuffix(request.URL.Path, "/")
	socialImage := settings.SiteLogo
	blogDetail := s.blog != nil && strings.HasPrefix(path, seoBlogPath+"/")
	var blogPost *service.BlogPublication
	if !validQuery && !blogDetail {
		return meta, true
	}

	switch path {
	case "", seoHomePath:
		path = seoHomePath
		meta.Title, meta.Description = language.home.title, language.home.description
		if settings.CustomHome {
			meta.Title, meta.Description = "", strings.TrimSpace(settings.SiteSubtitle)
			meta.Language = ""
		}
	case "/model-market", seoMarketPath:
		if !settings.MarketPublic {
			return meta, true
		}
		path = seoMarketPath
		meta.Title, meta.Description = language.market.title, language.market.description
	case seoDownloadPath:
		meta.Title, meta.Description = language.download.title, language.download.description
	case seoDocsPath:
		if s.docs == nil {
			return meta, true
		}
		meta.Title, meta.Description = language.docs.title, language.docs.description
	case seoBlogPath:
		if s.blog == nil {
			return meta, true
		}
		meta.Title, meta.Description = language.blog.title, language.blog.description
		socialImage = "/blog-assets/default-cover.webp"
	default:
		docsDetail := strings.HasPrefix(path, seoDocsPath+"/") && s.docs != nil
		if !blogDetail && !docsDetail {
			return meta, true
		}
		ctx, cancel := context.WithTimeout(request.Context(), time.Second)
		defer cancel()
		var title, description string
		var public bool
		if blogDetail {
			slug := strings.TrimPrefix(path, seoBlogPath+"/")
			if !strings.Contains(slug, "/") {
				var err error
				blogPost, err = s.blog.PublicMetadata(ctx, slug)
				if err != nil {
					meta.Status = http.StatusServiceUnavailable
					return meta, true
				}
			}
			if blogPost != nil {
				title, description, socialImage, public = blogPost.Title, blogPost.Description, blogPost.CoverImage, true
				path = seoBlogPath + "/" + url.PathEscape(blogPost.Slug)
			}
			if !public {
				meta.Status = http.StatusNotFound
			}
			if socialImage == "" {
				socialImage = "/blog-assets/default-cover.webp"
			}
		} else if slug := strings.TrimPrefix(path, seoDocsPath+"/"); slug != "batch-image" && !strings.Contains(slug, "/") {
			title, description, public = s.docs(ctx, slug)
		}
		if !public || !validQuery {
			return meta, true
		}
		meta.Title, meta.Description = title, description
	}

	meta.NoIndex = false
	meta.Title = seoTitledPage(meta.Title, settings.SiteName)
	meta.OpenGraph = &seoOpenGraph{SiteName: settings.SiteName, Locale: language.openGraph, Type: "website"}
	if meta.Language == "" {
		meta.OpenGraph.Locale = ""
	}
	if strings.HasPrefix(path, seoDocsPath+"/") || blogDetail {
		meta.OpenGraph.Locale = ""
		meta.OpenGraph.Type = "article"
	}
	if blogPost != nil {
		if lang, ok := seoLanguageForCode(blogPost.Locale); ok {
			meta.Language, meta.OpenGraph.Locale = lang.tag, lang.openGraph
		}
	}
	meta.OpenGraph.Image = seoImageURL(settings.FrontendURL, socialImage)
	meta.OpenGraph.LargeImage = (blogDetail || path == seoBlogPath) && meta.OpenGraph.Image != ""
	if settings.FrontendURL == "" {
		return meta, true
	}
	variant := "en"
	if (path == seoHomePath && !settings.CustomHome) || path == seoMarketPath || path == seoDownloadPath {
		variant = language.code
		meta.Alternates = seoAlternates(settings.FrontendURL, path)
	}
	if blogPost != nil && len(blogPost.Translations) > 0 {
		meta.Alternates = seoBlogAlternates(settings.FrontendURL, blogPost)
	}
	meta.Canonical = seoPageURL(settings.FrontendURL, path, variant)
	meta.Structured = seoJSONLD(settings.SiteName, settings.FrontendURL, path, meta)
	return meta, true
}

func seoTitledPage(title, siteName string) string {
	if title == "" {
		return siteName
	}
	return title + " · " + siteName
}

type seoOpenGraph struct {
	LargeImage bool
	SiteName   string
	Locale     string
	Type       string
	Image      string
}

type seoAlternate struct {
	Lang string `xml:"hreflang,attr"`
	URL  string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
}

func seoAlternates(base, path string) []seoAlternate {
	result := make([]seoAlternate, 0, len(seoLanguages)+1)
	for _, lang := range seoLanguages {
		result = append(result, seoAlternate{Lang: lang.tag, URL: seoPageURL(base, path, lang.code), Rel: "alternate"})
	}
	return append(result, seoAlternate{Lang: "x-default", URL: seoPageURL(base, path, "en"), Rel: "alternate"})
}

func seoRequestLanguage(rawQuery string) (seoLanguage, bool) {
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		return seoLanguages[0], false
	}
	if len(query) == 0 {
		return seoLanguages[0], true
	}
	variants := query["lang"]
	if len(query) != 1 || len(variants) != 1 {
		return seoLanguages[0], false
	}
	return seoLanguageForCode(variants[0])
}

func seoLanguageForCode(code string) (seoLanguage, bool) {
	for _, lang := range seoLanguages {
		if code == lang.code {
			return lang, true
		}
	}
	return seoLanguages[0], false
}

func seoBlogAlternates(base string, post *service.BlogPublication) []seoAlternate {
	original := base + seoBlogPath + "/" + url.PathEscape(post.OriginalSlug)
	alternates := []seoAlternate{{Lang: "x-default", URL: original, Rel: "alternate"}}
	if lang, ok := seoLanguageForCode(post.OriginalLocale); ok {
		alternates = append(alternates, seoAlternate{Lang: lang.tag, URL: original, Rel: "alternate"})
	}
	for _, translation := range post.Translations {
		if lang, ok := seoLanguageForCode(translation.Locale); ok {
			alternates = append(alternates, seoAlternate{
				Lang: lang.tag, URL: base + seoBlogPath + "/" + url.PathEscape(translation.Slug), Rel: "alternate",
			})
		}
	}
	return alternates
}

func seoSiteURL(value string) string {
	value = strings.TrimSpace(value)
	if strings.ContainsRune(value, '\\') || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return ""
	}
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return ""
	}
	return strings.TrimRight(u.String(), "/")
}

func seoImageURL(base, value string) string {
	value = strings.TrimSpace(value)
	if strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") && base != "" {
		origin, err := url.Parse(base)
		if err != nil {
			return ""
		}
		origin.Path, origin.RawPath = "", ""
		return seoSiteURL(origin.String() + value)
	}
	return seoSiteURL(value)
}

func seoPageURL(base, path, language string) string {
	value := base + path
	if language != "en" {
		value += "?lang=" + url.QueryEscape(language)
	}
	return value
}

func seoJSONLD(siteName, siteURL, path string, meta PageMetadata) []byte {
	siteID := siteURL + "/#website"
	website := map[string]any{
		"@type": "WebSite", "@id": siteID, "url": siteURL + "/home", "name": siteName,
	}
	pageType := "CollectionPage"
	switch {
	case path == seoHomePath || path == seoDownloadPath:
		pageType = "WebPage"
	case path == seoBlogPath:
		pageType = "Blog"
	case strings.HasPrefix(path, seoDocsPath+"/"):
		pageType = "TechArticle"
	case strings.HasPrefix(path, seoBlogPath+"/"):
		pageType = "BlogPosting"
	}
	page := map[string]any{
		"@type": pageType, "@id": meta.Canonical + "#webpage", "url": meta.Canonical, "name": meta.Title,
		"description": meta.Description, "isPartOf": map[string]string{"@id": siteID},
	}
	if pageType == "BlogPosting" && meta.OpenGraph.Image != "" {
		page["image"] = meta.OpenGraph.Image
	}
	if meta.Language != "" && (meta.OpenGraph.Type != "article" || pageType == "BlogPosting" && meta.OpenGraph.Locale != "") {
		page["inLanguage"] = meta.Language
	}
	value, _ := json.Marshal(map[string]any{"@context": "https://schema.org", "@graph": []any{website, page}})
	return value
}

type seoSitemapEntry struct {
	URL        string         `xml:"loc"`
	Alternates []seoAlternate `xml:"xhtml:link"`
}

func (s *PublicSEO) Sitemap(w http.ResponseWriter, request *http.Request) {
	settings, loaded := s.snapshot(request.Context())
	sitemap := struct {
		XMLName xml.Name          `xml:"urlset"`
		XMLNS   string            `xml:"xmlns,attr"`
		XHTML   string            `xml:"xmlns:xhtml,attr"`
		Entries []seoSitemapEntry `xml:"url"`
	}{
		XMLNS: "http://www.sitemaps.org/schemas/sitemap/0.9",
		XHTML: "http://www.w3.org/1999/xhtml",
	}
	if loaded && !settings.BackendMode && settings.FrontendURL != "" {
		paths := []string{seoHomePath, seoDownloadPath}
		if settings.MarketPublic {
			paths = append(paths, seoMarketPath)
		}
		for _, path := range paths {
			if path == seoHomePath && settings.CustomHome {
				sitemap.Entries = append(sitemap.Entries, seoSitemapEntry{URL: settings.FrontendURL + path})
				continue
			}
			alternates := seoAlternates(settings.FrontendURL, path)
			for _, lang := range seoLanguages {
				sitemap.Entries = append(sitemap.Entries, seoSitemapEntry{
					URL: seoPageURL(settings.FrontendURL, path, lang.code), Alternates: alternates,
				})
			}
		}
		if s.docs != nil {
			sitemap.Entries = append(sitemap.Entries, seoSitemapEntry{URL: settings.FrontendURL + seoDocsPath})
		}
		if s.blog != nil {
			ctx, cancel := context.WithTimeout(request.Context(), 2*time.Second)
			defer cancel()
			slugs, err := s.blog.PublicSlugs(ctx)
			if err != nil {
				http.Error(w, "Sitemap temporarily unavailable", http.StatusServiceUnavailable)
				return
			}
			base := settings.FrontendURL + seoBlogPath
			sitemap.Entries = append(sitemap.Entries, seoSitemapEntry{URL: base})
			for _, slug := range slugs {
				sitemap.Entries = append(sitemap.Entries, seoSitemapEntry{URL: base + "/" + url.PathEscape(slug)})
			}
		}
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if request.Method == http.MethodHead {
		return
	}
	_, _ = fmt.Fprint(w, xml.Header)
	_ = xml.NewEncoder(w).Encode(sitemap)
}

func (s *PublicSEO) Robots(w http.ResponseWriter, request *http.Request) {
	settings, loaded := s.snapshot(request.Context())
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if request.Method == http.MethodHead {
		return
	}
	// Crawl HTML marked noindex so search engines can observe the directive.
	// Vite assets and the public docs catalog remain accessible for rendering.
	_, _ = fmt.Fprint(w, "User-agent: *\nAllow: /\n")
	if loaded && !settings.BackendMode && settings.FrontendURL != "" {
		_, _ = fmt.Fprintf(w, "Sitemap: %s/sitemap.xml\n", settings.FrontendURL)
	}
}
