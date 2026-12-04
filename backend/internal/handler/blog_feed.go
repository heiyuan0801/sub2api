package handler

import (
	"context"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// LatestPublicPosts uses the same release snapshots and ordering as the public blog.
func (h *BlogHandler) LatestPublicPosts(ctx context.Context) ([]service.BlogSummary, error) {
	posts, _, err := h.posts.PublicPosts(ctx, pagination.PaginationParams{Page: 1, PageSize: 20}, "")
	return posts, err
}
