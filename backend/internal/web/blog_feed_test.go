package web

import (
	"context"
	"encoding/xml"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

type feedSettingsFixture struct {
	conf   service.PublicSettings
	origin string
	err    error
}

func (s *feedSettingsFixture) GetPublicSettings(context.Context) (*service.PublicSettings, error) {
	return &s.conf, s.err
}
func (s *feedSettingsFixture) GetFrontendURL(context.Context) string { return s.origin }

func TestBlogRSSUsesPublishedSummariesAndStableIdentifiers(t *testing.T) {
	settings := &feedSettingsFixture{origin: "https://journal.example/portal/", conf: service.PublicSettings{SiteName: "A & B"}}
	post := service.BlogSummary{
		ID: 2, BlogFields: service.BlogFields{Slug: "getting-started", Title: "<Welcome>", Description: "Q & A"},
		PublishedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.FixedZone("CST", 8*60*60)),
	}
	feed := BlogRSS(settings, func(context.Context) ([]service.BlogSummary, error) {
		return []service.BlogSummary{post}, nil
	})
	read := func(method string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, "https://untrusted.example/blog/rss.xml", nil)
		req.Header.Set("X-Forwarded-Host", "spoofed.example")
		feed.ServeHTTP(w, req)
		return w
	}
	parse := func() rssItem {
		w := read(http.MethodGet)
		require.Equal(t, http.StatusOK, w.Code)
		require.Equal(t, "application/rss+xml; charset=utf-8", w.Header().Get("Content-Type"))
		require.NotContains(t, w.Body.String(), "untrusted.example")
		require.NotContains(t, w.Body.String(), "spoofed.example")
		var doc struct {
			XMLName xml.Name   `xml:"rss"`
			Version string     `xml:"version,attr"`
			Channel rssChannel `xml:"channel"`
		}
		require.NoError(t, xml.Unmarshal(w.Body.Bytes(), &doc))
		require.Equal(t, "2.0", doc.Version)
		require.Equal(t, "A & B Blog", doc.Channel.Title)
		require.Equal(t, "https://journal.example/portal/blog", doc.Channel.Link)
		require.Len(t, doc.Channel.Items, 1)
		require.Contains(t, w.Body.String(), `isPermaLink="false"`)
		return doc.Channel.Items[0]
	}
	initial := parse()
	require.Equal(t, "https://journal.example/portal/blog/getting-started", initial.Link)
	require.Equal(t, post.Title, initial.Title)
	require.Equal(t, post.Description, initial.Description)
	require.Equal(t, "Thu, 01 Jan 2026 19:04:05 +0000", initial.Date)
	post.Slug = "renamed"
	renamed := parse()
	require.Equal(t, initial.GUID, renamed.GUID)
	require.NotEqual(t, initial.Link, renamed.Link)
	head := read(http.MethodHead)
	require.Equal(t, http.StatusOK, head.Code)
	require.Empty(t, head.Body.String())
}

func TestBlogRSSWithholdsItemsWhenUnavailable(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings feedSettingsFixture
		want     int
	}{
		{"backend-only", feedSettingsFixture{conf: service.PublicSettings{BackendModeEnabled: true}}, http.StatusNotFound},
		{"unset-origin", feedSettingsFixture{}, http.StatusServiceUnavailable},
		{"invalid-origin", feedSettingsFixture{origin: "https://site.example#bad"}, http.StatusServiceUnavailable},
		{"unavailable-settings", feedSettingsFixture{err: errors.New("unavailable")}, http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			feed := BlogRSS(&tc.settings, func(context.Context) ([]service.BlogSummary, error) {
				t.Fatal("publication repository called")
				return nil, nil
			})
			w := httptest.NewRecorder()
			feed.ServeHTTP(w, httptest.NewRequest(http.MethodGet, BlogRSSPath, nil))
			require.Equal(t, tc.want, w.Code)
			require.NotContains(t, w.Body.String(), "<item>")
		})
	}
}
