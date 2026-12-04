package service

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBlogPostInput(t *testing.T) {
	in := BlogInput{BlogFields: BlogFields{Slug: "  FiRsT-Post  ", Title: " 第一篇 ", Description: " 摘要 "}, Markdown: "    code\n"}
	got, err := in.Normalize(0)
	require.NoError(t, err)
	require.Equal(t, BlogFields{Slug: "first-post", Title: "第一篇", Description: "摘要"}, got.BlogFields)
	require.Equal(t, in.Markdown, got.Markdown)
	_, err = in.Normalize(1)
	require.ErrorIs(t, err, ErrBlogInvalid)
	in.Revision = 1
	_, err = in.Normalize(0)
	require.ErrorIs(t, err, ErrBlogInvalid)
	_, err = in.Normalize(1)
	require.NoError(t, err)
	for _, invalid := range []string{"../private", "about/", "blog?k=v", "", strings.Repeat("a", 97)} {
		t.Run("invalid slug "+invalid, func(t *testing.T) {
			test := in
			test.Slug = invalid
			_, err := test.Normalize(1)
			require.ErrorIs(t, err, ErrBlogInvalid)
		})
	}
	for _, bad := range []func(*BlogInput){
		func(s *BlogInput) { s.Title = strings.Repeat("文", 161) },
		func(s *BlogInput) { s.Title = " " },
		func(s *BlogInput) { s.Description = strings.Repeat("文", 321) },
		func(s *BlogInput) { s.Markdown = "ok\x00bad" },
		func(s *BlogInput) { s.Markdown = strings.Repeat("x", MaxDocMarkdownBytes+1) },
	} {
		test := in
		bad(&test)
		_, err := test.Normalize(1)
		require.ErrorIs(t, err, ErrBlogInvalid)
	}
}
