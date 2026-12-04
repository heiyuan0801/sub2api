package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestBlogImageHTTPPostgres(t *testing.T) {
	ctx := context.Background()
	router, h, repo := newBlogHTTPTest(t)
	create := func(slug string) *service.BlogPost {
		t.Helper()
		post, err := repo.SavePost(ctx, 0, service.BlogInput{BlogFields: service.BlogFields{Slug: slug, Title: slug}, Markdown: "Draft"})
		require.NoError(t, err)
		return post
	}
	a, b := create("first"), create("second")
	adminURL := func(p *service.BlogPost) string {
		return "/api/v1/admin/blog/posts/" + strconv.FormatInt(p.ID, 10) + "/images"
	}
	request := func(method, path string, body []byte, auth bool, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		if auth {
			req.Header.Set("Authorization", "test-editor")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, want, w.Code)
		return w
	}
	// Upload content type is derived from decoded image bytes.
	var pngData bytes.Buffer
	require.NoError(t, png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	upload := func(p *service.BlogPost) string {
		t.Helper()
		w := request(http.MethodPost, adminURL(p), pngData.Bytes(), true, 200)
		var res struct{ Data struct{ Path string } }
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		require.True(t, strings.HasPrefix(res.Data.Path, service.BlogImagePrefix))
		return res.Data.Path
	}
	request(http.MethodPost, adminURL(a), pngData.Bytes(), false, 401)
	request(http.MethodPost, adminURL(a), []byte("<svg/>"), true, 400)
	request(http.MethodPost, adminURL(a), pngData.Bytes()[:36], true, 400)
	request(http.MethodPost, adminURL(a), make([]byte, service.MaxDocImageBytes+1), true, 413)

	cover, inline, unused := upload(a), upload(a), upload(a)
	foreign := upload(b)
	privatePath := func(p *service.BlogPost, path string) string {
		return adminURL(p) + "/" + strings.TrimPrefix(path, service.BlogImagePrefix)
	}
	request("GET", privatePath(a, cover), nil, false, 401)
	request("GET", privatePath(a, foreign), nil, true, 404)
	require.Equal(t, pngData.Bytes(), request("GET", privatePath(a, cover), nil, true, 200).Body.Bytes())
	request("GET", cover, nil, false, 404)
	bad := service.BlogInput{BlogFields: a.BlogFields, Revision: a.Revision, CoverImage: &foreign, Markdown: "Body"}
	_, err := repo.SavePost(ctx, a.ID, bad)
	require.ErrorIs(t, err, service.ErrBlogInvalid)
	bad.CoverImage = &cover
	bad.Markdown = "![not mine](" + foreign + ")"
	_, err = repo.SavePost(ctx, a.ID, bad)
	require.ErrorIs(t, err, service.ErrBlogInvalid)

	// A link, fenced code and raw HTML are not Markdown image references.
	body := "![first][img]\n\n[img]: " + inline + "\n\n[link](" + foreign + ")\n\n```\n![](" + unused + ")\n```\n\n<img src=\"" + foreign + "\">"
	in := service.BlogInput{BlogFields: a.BlogFields, Revision: a.Revision, Markdown: body, CoverImage: &cover}
	a, err = repo.SavePost(ctx, a.ID, in)
	require.NoError(t, err)
	require.Equal(t, cover, a.CoverImage)
	in.CoverImage, in.Revision = nil, a.Revision
	a, err = repo.SavePost(ctx, a.ID, in)
	require.NoError(t, err)
	require.Equal(t, cover, a.CoverImage, "old editors omit cover_image on save")
	a, err = repo.SetPublished(ctx, a.ID, a.Revision, true)
	require.NoError(t, err)
	for _, path := range []string{cover, inline} {
		w := request("GET", path, nil, false, 200)
		require.Equal(t, "image/png", w.Header().Get("Content-Type"))
		require.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
		require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
		require.Equal(t, pngData.Bytes(), w.Body.Bytes())
	}
	request("GET", foreign, nil, false, 404)
	request("GET", unused, nil, false, 404)
	metadata, err := h.PublicMetadata(ctx, a.Slug)
	require.NoError(t, err)
	require.NotNil(t, metadata)
	require.Equal(t, cover, metadata.CoverImage)
	require.Contains(t, request("GET", "/api/v1/blog/posts", nil, false, 200).Body.String(), cover)

	clear := ""
	in.Markdown, in.CoverImage, in.Revision = "![]("+unused+")", &clear, a.Revision
	a, err = repo.SavePost(ctx, a.ID, in)
	require.NoError(t, err)
	require.Empty(t, a.CoverImage)
	live, err := repo.Publication(ctx, a.Slug)
	require.NoError(t, err)
	require.Equal(t, cover, live.CoverImage)
	request("GET", cover, nil, false, 200)
	request("GET", unused, nil, false, 404)
	a, err = repo.SetPublished(ctx, a.ID, a.Revision, true)
	require.NoError(t, err)
	request("GET", cover, nil, false, 404)
	request("GET", inline, nil, false, 404)
	request("GET", unused, nil, false, 200)
	a, err = repo.SetPublished(ctx, a.ID, a.Revision, false)
	require.NoError(t, err)
	request("GET", unused, nil, false, 404)
	// Deletion must also work while both draft and publication reference a cover.
	in.Revision, in.CoverImage = a.Revision, &cover
	a, err = repo.SavePost(ctx, a.ID, in)
	require.NoError(t, err)
	a, err = repo.SetPublished(ctx, a.ID, a.Revision, true)
	require.NoError(t, err)
	require.NoError(t, repo.DeletePost(ctx, a.ID, a.Revision))
	request("GET", cover, nil, false, 404)
	request("GET", privatePath(a, cover), nil, true, 404)
}
