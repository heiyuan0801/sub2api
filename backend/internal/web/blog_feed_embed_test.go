//go:build embed

package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestBlogRSSBypassesFrontend(t *testing.T) {
	server, err := NewFrontendServer(&mockSettingsProvider{})
	require.NoError(t, err)
	for name, serve := range map[string]gin.HandlerFunc{
		"frontend": server.Middleware(),
		"legacy":   ServeEmbeddedFrontend(),
	} {
		t.Run(name, func(t *testing.T) {
			router := gin.New()
			router.Use(serve)
			feed := BlogRSS(&feedSettingsFixture{origin: "https://example.org"}, func(context.Context) ([]service.BlogSummary, error) {
				return nil, nil
			})
			router.GET(BlogRSSPath, gin.WrapF(feed))
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, BlogRSSPath, nil))
			require.Equal(t, http.StatusOK, w.Code)
			require.Equal(t, "application/rss+xml; charset=utf-8", w.Header().Get("Content-Type"))
			require.Contains(t, w.Body.String(), `<rss version="2.0">`)
			require.NotContains(t, w.Body.String(), "<item>")
		})
	}
}
