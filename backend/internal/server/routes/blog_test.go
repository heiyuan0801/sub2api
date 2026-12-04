package routes

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// Use a temporary schema so fixtures neither read nor write existing posts.
func newBlogHTTPTest(t *testing.T) (*gin.Engine, *handler.BlogHandler, service.BlogRepository) {
	t.Helper()
	dsn := os.Getenv("SUB2API_BLOG_TEST_DSN")
	if dsn == "" {
		t.Skip("set SUB2API_BLOG_TEST_DSN for PostgreSQL integration")
	}
	base, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = base.Close() })
	schema := "blog_test_" + uuid.NewString()[:8]
	_, err = base.Exec("CREATE SCHEMA " + schema)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = base.Exec("DROP SCHEMA " + schema + " CASCADE") })
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		require.NoError(t, err)
		q := u.Query()
		q.Set("search_path", schema)
		u.RawQuery = q.Encode()
		dsn = u.String()
	} else {
		dsn += " search_path=" + schema
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	for _, name := range []string{"264_blog_posts.sql", "265_blog_images.sql", "266_blog_translations.sql"} {
		migration, err := migrations.FS.ReadFile(name)
		require.NoError(t, err)
		_, err = db.Exec(string(migration))
		require.NoError(t, err)
	}
	repo := repository.NewBlogRepository(db)
	h := handler.NewBlogHandler(repo)

	router := gin.New()
	v1 := router.Group("/api/v1")
	RegisterBlogRoutes(v1, h, func(c *gin.Context) { c.Next() }, nil, nil)
	admin := v1.Group("/admin", func(c *gin.Context) {
		if c.GetHeader("Authorization") != "test-editor" {
			c.AbortWithStatus(http.StatusUnauthorized)
		}
	})
	registerAdminBlogRoutes(admin, h)
	return router, h, repo
}

func TestBlogPublicationHTTPPostgres(t *testing.T) {
	router, h, repo := newBlogHTTPTest(t)
	call := func(method, path, input string, auth bool, want int) json.RawMessage {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(input))
		req.Header.Set("Content-Type", "application/json")
		if auth {
			req.Header.Set("Authorization", "test-editor")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, want, w.Code, w.Body.String())
		var result struct{ Data json.RawMessage }
		if w.Code != http.StatusUnauthorized {
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
		}
		return result.Data
	}
	public := "/blog/posts"
	adminURL := "/admin" + public
	call("GET", adminURL, "", false, 401)
	data := call("GET", public, "", false, 200)
	require.JSONEq(t, `{"items":[],"total":0,"page":1,"page_size":12,"pages":1}`, string(data))
	call("POST", adminURL, `{"slug":"bad/url","title":"x"}`, true, 400)
	post := func(s json.RawMessage) service.BlogPost {
		t.Helper()
		var p service.BlogPost
		require.NoError(t, json.Unmarshal(s, &p))
		return p
	}
	draft := post(call("POST", adminURL, `{"slug":"first-blog","title":" First post ","description":"Summary","markdown":"Live body"}`, true, 200))
	require.Equal(t, "draft", draft.Status)
	require.Equal(t, int64(1), draft.Revision)
	call("GET", public+"/first-blog", "", false, 404)
	metadata, err := h.PublicMetadata(context.Background(), "first-blog")
	require.NoError(t, err)
	require.Nil(t, metadata)

	firstURL := adminURL + "/1"
	live := post(call("PUT", firstURL+"/publication", `{"published":true,"revision":1}`, true, 200))
	require.Equal(t, live.Revision, live.PublishedRevision)
	call("PUT", firstURL+"/publication", `{"published":false,"revision":1}`, true, 409)
	published := call("GET", public+"/first-blog", "", false, 200)
	require.Contains(t, string(published), "Live body")
	var initial service.BlogPublication
	require.NoError(t, json.Unmarshal(published, &initial))
	draft = post(call("PUT", firstURL, `{"slug":"new-url","title":"Draft title","description":"Draft summary","markdown":"Unpublished words","revision":2}`, true, 200))
	require.Greater(t, draft.Revision, draft.PublishedRevision)
	require.Equal(t, "first-blog", draft.PublishedSlug)
	call("POST", adminURL, `{"slug":"first-blog","title":"Another"}`, true, 409)
	call("POST", adminURL, `{"slug":"new-url","title":"Another"}`, true, 409)
	call("GET", public+"/new-url", "", false, 404)
	require.JSONEq(t, string(published), string(call("GET", public+"/first-blog", "", false, 200)))
	list := call("GET", public+"?page=1&page_size=1", "", false, 200)
	require.False(t, bytes.Contains(list, []byte("markdown")))
	require.NotContains(t, string(list), "Draft")
	require.Contains(t, string(list), "First post")
	metadata, err = h.PublicMetadata(context.Background(), "first-blog")
	require.NoError(t, err)
	require.NotNil(t, metadata)
	require.Equal(t, "First post", metadata.Title)
	require.Equal(t, "Summary", metadata.Description)
	require.Empty(t, metadata.CoverImage)
	slugs, err := h.PublicSlugs(context.Background())
	require.NoError(t, err)
	require.Equal(t, []string{"first-blog"}, slugs)
	publicPage2 := call("GET", public+"?page=2&page_size=1", "", false, 200)
	require.JSONEq(t, `{"items":[],"total":1,"page":2,"page_size":1,"pages":1}`, string(publicPage2))

	call("PUT", firstURL+"/publication", `{"published":true,"revision":3}`, true, 200)
	call("GET", public+"/first-blog", "", false, 404)
	republished := call("GET", public+"/new-url", "", false, 200)
	var updated service.BlogPublication
	require.NoError(t, json.Unmarshal(republished, &updated))
	require.Equal(t, initial.PublishedAt, updated.PublishedAt)
	require.Equal(t, "Unpublished words", updated.Markdown)
	offline := post(call("PUT", firstURL+"/publication", `{"published":false,"revision":4}`, true, 200))
	require.Equal(t, "offline", offline.Status)
	call("GET", public+"/new-url", "", false, 404)
	slugs, err = h.PublicSlugs(context.Background())
	require.NoError(t, err)
	require.Empty(t, slugs)

	start := make(chan struct{})
	writes := make(chan error, 2)
	save := service.BlogInput{BlogFields: service.BlogFields{Slug: "new-url", Title: "Updated"}, Markdown: "next", Revision: offline.Revision}
	for range 2 {
		go func() {
			<-start
			_, err := repo.SavePost(context.Background(), offline.ID, save)
			writes <- err
		}()
	}
	close(start)
	results := []error{<-writes, <-writes}
	if results[0] != nil {
		results[0], results[1] = results[1], results[0]
	}
	require.NoError(t, results[0])
	require.ErrorIs(t, results[1], service.ErrBlogConflict)
	call("DELETE", firstURL+"?revision=5", "", true, 409)
	call("DELETE", firstURL+"?revision=6", "", true, 200)
	call("GET", firstURL, "", true, 404)
}
