package handler

import (
	"context"
	"errors"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

type blogMetadataRepo struct {
	service.BlogRepository
	err error
}

func (r blogMetadataRepo) PublicMetadata(context.Context, string) (*service.BlogPublication, error) {
	return nil, r.err
}

func TestBlogMetadataDistinguishesOfflineFromDatabaseFailure(t *testing.T) {
	ctx := context.Background()
	dbError := errors.New("database offline")
	h := NewBlogHandler(blogMetadataRepo{err: dbError})
	post, err := h.PublicMetadata(ctx, "valid-post")
	require.Nil(t, post)
	require.ErrorIs(t, err, dbError)
	post, err = h.PublicMetadata(ctx, "bad/url")
	require.Nil(t, post)
	require.NoError(t, err)
	h = NewBlogHandler(blogMetadataRepo{err: service.ErrBlogNotFound})
	post, err = h.PublicMetadata(ctx, "draft-post")
	require.Nil(t, post)
	require.NoError(t, err)
}
