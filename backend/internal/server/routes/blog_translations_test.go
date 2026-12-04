package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestBlogTranslationsHTTPPostgres(t *testing.T) {
	router, h, repo := newBlogHTTPTest(t)
	ctx := context.Background()
	source := "zh"
	input := service.BlogInput{
		BlogFields: service.BlogFields{Slug: "first-request", Title: "发出首个请求"},
		Locale:     &source, Markdown: "开始。",
	}
	post, err := repo.SavePost(ctx, 0, input)
	require.NoError(t, err)

	var picture bytes.Buffer
	require.NoError(t, png.Encode(&picture, image.NewNRGBA(image.Rect(0, 0, 2, 2))))
	inline, err := repo.UploadImage(ctx, post.ID, picture.Bytes())
	require.NoError(t, err)
	input.Revision, input.Markdown = post.Revision, "## 请求\n\n![原图]("+inline+")"
	post, err = repo.SavePost(ctx, post.ID, input)
	require.NoError(t, err)
	input = service.BlogInput{BlogFields: service.BlogFields{Slug: "premier-appel-fr", Title: "Reserved slug"}}
	_, err = repo.SavePost(ctx, 0, input)
	require.NoError(t, err)

	queue := fmt.Sprintf("/api/v1/admin/blog/posts/%d/translations", post.ID)
	call := func(method, path, body string, auth bool, status int) json.RawMessage {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if auth {
			req.Header.Set("Authorization", "test-editor")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, status, w.Code, w.Body.String())
		var response struct{ Data json.RawMessage }
		if status == http.StatusOK || status == http.StatusAccepted {
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &response))
		}
		return response.Data
	}

	call("GET", queue, "", false, http.StatusUnauthorized)
	call("POST", queue, `{"revision":1,"locales":["fr"]}`, true, http.StatusConflict)
	call("POST", queue, `{"revision":2,"locales":["zh"]}`, true, http.StatusBadRequest)
	request := `{"revision":2,"locales":["fr","ja","ja"]}`
	data := call("POST", queue, request, true, http.StatusAccepted)
	require.Contains(t, string(data), `"state":"queued"`)

	// Claiming on different workers and submitting the same request leave one job per language.
	first, err := repo.ClaimBlogTranslation(ctx)
	require.NoError(t, err)
	require.Equal(t, "fr", first.Locale)
	call("POST", queue, request, true, http.StatusAccepted)
	second, err := repo.ClaimBlogTranslation(ctx)
	require.NoError(t, err)
	require.Equal(t, "ja", second.Locale)
	none, err := repo.ClaimBlogTranslation(ctx)
	require.NoError(t, err)
	require.Nil(t, none)

	translated := &service.BlogTranslationOutput{
		BlogFields: service.BlogFields{Slug: "premier-appel", Title: "Premier appel"},
		Markdown:   "## Premier appel\n\n![Capture](" + inline + ")",
	}
	require.NoError(t, repo.FinishBlogTranslation(ctx, *first, translated, ""))
	statuses, err := repo.BlogTranslations(ctx, post.ID)
	require.NoError(t, err)
	require.Equal(t, "ready", statuses[0].State)
	frenchSlug := statuses[0].Slug
	require.Equal(t, fmt.Sprintf("premier-appel-fr-%d", post.ID), frenchSlug)

	public := "/api/v1/blog/posts"
	call("GET", public+"/"+frenchSlug, "", false, http.StatusNotFound)
	post, err = repo.SetPublished(ctx, post.ID, post.Revision, true)
	require.NoError(t, err)
	data = call("GET", public+"/"+frenchSlug, "", false, http.StatusOK)
	var french service.BlogPublication
	require.NoError(t, json.Unmarshal(data, &french))
	require.Equal(t, translated.Markdown, french.Markdown)
	require.Equal(t, "fr", french.Locale)
	require.Equal(t, "zh", french.OriginalLocale)
	require.Equal(t, post.Slug, french.OriginalSlug)

	japanese := &service.BlogTranslationOutput{
		BlogFields: service.BlogFields{Slug: "最初のリクエスト", Title: "最初のリクエスト"},
		Markdown:   "## リクエスト\n\n![画像](" + inline + ")",
	}
	require.NoError(t, repo.FinishBlogTranslation(ctx, *second, japanese, ""))
	metadata, err := h.PublicMetadata(ctx, frenchSlug)
	require.NoError(t, err)
	require.Len(t, metadata.Translations, 2)
	pg := pagination.PaginationParams{Page: 1, PageSize: 12}
	list, count, err := repo.PublicPosts(ctx, pg, "ja")
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	require.Equal(t, "最初のリクエスト-ja", list[0].Slug)
	require.Equal(t, "最初のリクエスト", list[0].Title)
	japaneseArticle := call("GET", public+"/"+url.PathEscape(list[0].Slug), "", false, http.StatusOK)
	require.Contains(t, string(japaneseArticle), japanese.Title)
	list, _, err = repo.PublicPosts(ctx, pg, "ko")
	require.NoError(t, err)
	require.Equal(t, post.Slug, list[0].Slug)
	statuses, err = repo.BlogTranslations(ctx, post.ID)
	require.NoError(t, err)
	require.True(t, statuses[0].CurrentIsLive)

	// After a new original is released, the live translations still have their original images.
	post, err = repo.SavePost(ctx, post.ID, service.BlogInput{BlogFields: post.BlogFields, Markdown: "新版原文。", Revision: post.Revision})
	require.NoError(t, err)
	require.Equal(t, source, post.Locale)
	post, err = repo.SetPublished(ctx, post.ID, post.Revision, true)
	require.NoError(t, err)
	data = call("GET", queue, "", true, http.StatusOK)
	require.Contains(t, string(data), `"state":"stale"`)
	call("GET", public+"/"+frenchSlug, "", false, http.StatusOK)
	img := httptest.NewRecorder()
	router.ServeHTTP(img, httptest.NewRequest("GET", inline, nil))
	require.Equal(t, http.StatusOK, img.Code)
	require.Equal(t, picture.Bytes(), img.Body.Bytes())

	_, err = repo.EnqueueBlogTranslations(ctx, post.ID, post.Revision, []string{"fr"})
	require.NoError(t, err)
	replacement, err := repo.ClaimBlogTranslation(ctx)
	require.NoError(t, err)
	require.NotEqual(t, first.Token, replacement.Token)
	require.NoError(t, repo.FinishBlogTranslation(ctx, *first, translated, "")) // an abandoned claim cannot overwrite another worker
	updated := &service.BlogTranslationOutput{
		BlogFields: service.BlogFields{Slug: "appel-mis-a-jour", Title: "Premier appel mis à jour"},
		Markdown:   "Texte mis à jour.",
	}
	require.NoError(t, repo.FinishBlogTranslation(ctx, *replacement, updated, ""))
	data = call("GET", public+"/"+frenchSlug, "", false, http.StatusOK)
	require.Contains(t, string(data), updated.Markdown)
	require.Contains(t, string(data), frenchSlug)

	_, err = repo.SetPublished(ctx, post.ID, post.Revision, false)
	require.NoError(t, err)
	call("GET", public+"/"+frenchSlug, "", false, http.StatusNotFound)
	img = httptest.NewRecorder()
	router.ServeHTTP(img, httptest.NewRequest("GET", inline, nil))
	require.Equal(t, http.StatusNotFound, img.Code)
	slugs, err := h.PublicSlugs(ctx)
	require.NoError(t, err)
	require.Empty(t, slugs)
}
