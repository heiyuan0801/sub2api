package migrations

import (
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOverseasBlogSeedsAreOptionalAndIdempotent(t *testing.T) {
	const filename = "272_overseas_blog_seeds.sql"
	// Startup migrations must never publish sample articles on a live site.
	_, err := FS.ReadFile(filename)
	require.ErrorIs(t, err, fs.ErrNotExist)
	_, err = FS.ReadFile("optional/" + filename)
	require.ErrorIs(t, err, fs.ErrNotExist)

	content, err := os.ReadFile("optional/" + filename)
	require.NoError(t, err)

	sql := string(content)
	require.NotEmpty(t, strings.TrimSpace(sql))
	require.NotContains(t, strings.ToUpper(sql), "CONCURRENTLY")
	require.NotContains(t, strings.ToUpper(sql), "DO UPDATE")

	for _, required := range []string{
		"INSERT INTO blog_posts",
		"INSERT INTO blog_publications",
		"INSERT INTO blog_translations",
		"INSERT INTO blog_translation_publications",
		"ON CONFLICT (slug) DO NOTHING",
		"ON CONFLICT DO NOTHING",
		"reduce-claude-code-api-cost-guide",
		"cursor-cline-codex-cli-unified-api-setup",
		"ai-model-api-pricing-comparison-claude-gpt-gemini",
		"zero-data-retention-privacy-architecture-for-developers",
		"team-ai-api-billing-budget-caps-and-receipts",
	} {
		require.Contains(t, sql, required)
	}
}
