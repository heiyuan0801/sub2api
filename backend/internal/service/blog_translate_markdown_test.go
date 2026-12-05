package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBlogTranslationPreservesMarkdownStructure(t *testing.T) {
	const image = "/api/v1/blog/images/11111111-2222-4333-8444-555555555555"
	post := BlogPost{
		BlogAdminSummary: BlogAdminSummary{BlogFields: BlogFields{Slug: "api", Title: "首次调用", Description: "开始使用"}, Locale: "zh"},
		Markdown: "## 使用说明\n\n按 **顺序** 阅读[文档][guide]。\n\n[guide]: https://example.com/docs\n\n" +
			"> [!NOTE]\n> 只需一个密钥。\n\n![请求截图](" + image + ")\n\n" +
			"| 字段 | 参数 |\n| --- | --- |\n| 模型 | 文本 |\n\n" +
			"\x60\x60\x60sh\nprintf '不要翻译\\n'\n\x60\x60\x60\n\n运行 `curl /v1/models`。\n",
	}
	output, err := translateBlogPost(context.Background(), post, "fr", func(_ context.Context, prompt string) (string, error) {
		require.Contains(t, prompt, "Simplified Chinese into French")
		require.NotContains(t, prompt, image)
		require.NotContains(t, prompt, "printf")
		require.NotContains(t, prompt, "curl")
		require.NotContains(t, prompt, "[!NOTE]")
		_, data, ok := strings.Cut(prompt, "\n\n")
		require.True(t, ok)
		var batch blogTranslationBatch
		require.NoError(t, json.Unmarshal([]byte(data), &batch))
		translated := blogTranslatedBatch{Title: "Premier appel", Description: "Bien démarrer", Slug: "Premier-àppel", Segments: batch.Segments}
		for i, segment := range translated.Segments {
			switch segment {
			case "使用说明":
				translated.Segments[i] = "Prise en main"
			case "顺序":
				translated.Segments[i] = "ordre"
			case "文档":
				translated.Segments[i] = "documentation"
			case "只需一个密钥。":
				translated.Segments[i] = "Une clé suffit"
			case "请求截图":
				translated.Segments[i] = "Capture de la requête"
			case "参数":
				translated.Segments[i] = "Paramètre"
			}
		}
		payload, err := json.Marshal(translated)
		return string(payload), err
	})
	require.NoError(t, err)
	require.Equal(t, "premier-appel", output.Slug)
	require.Equal(t, "Premier appel", output.Title)
	require.Equal(t, "Bien démarrer", output.Description)
	require.Contains(t, output.Markdown, "## Prise en main")
	require.Contains(t, output.Markdown, "[documentation][guide]")
	require.Contains(t, output.Markdown, "**ordre**")
	require.Contains(t, output.Markdown, "> [!NOTE]\n> Une clé suffit")
	require.Contains(t, output.Markdown, "![Capture de la requête]("+image+")")
	require.Contains(t, output.Markdown, "| 字段 | Paramètre |")
	require.Contains(t, output.Markdown, "\x60\x60\x60sh\nprintf '不要翻译\\n'\n\x60\x60\x60")
	require.Contains(t, output.Markdown, "`curl /v1/models`")
}

func TestBlogMarkdownProtectedPreservesMultilineCodeSpan(t *testing.T) {
	markdown := "运行 `` console.log(`keep`)\nnext() ``。\n"
	require.Equal(t, []string{"code:console.log(`keep`)\nnext()"}, blogMarkdownProtected(markdown))
}

func TestBlogTranslationBatchesLongContentAndRejectsMissingSegments(t *testing.T) {
	post := BlogPost{
		BlogAdminSummary: BlogAdminSummary{BlogFields: BlogFields{Slug: "article", Title: "Título"}, Locale: "pt-BR"},
		Markdown:         strings.Repeat("超长文本", 3000),
	}
	requests := 0
	out, err := translateBlogPost(context.Background(), post, "ja", func(_ context.Context, prompt string) (string, error) {
		requests++
		_, data, _ := strings.Cut(prompt, "\n\n")
		var batch blogTranslationBatch
		require.NoError(t, json.Unmarshal([]byte(data), &batch))
		require.LessOrEqual(t, len(strings.Join(batch.Segments, "")), blogTranslationBatchBytes)
		translated := blogTranslatedBatch{Title: "長い記事", Slug: "nagai-kiji", Segments: batch.Segments}
		payload, err := json.Marshal(translated)
		return string(payload), err
	})
	require.NoError(t, err)
	require.Greater(t, requests, 1)
	require.Equal(t, post.Markdown, out.Markdown)
	require.Equal(t, "長い記事", out.Slug)

	out, err = translateBlogPost(context.Background(), post, "ja", func(context.Context, string) (string, error) {
		return `{"title":"記事","slug":"kiji","segments":[]}`, nil
	})
	require.Nil(t, out)
	require.ErrorIs(t, err, errTranslationOutput)
}
