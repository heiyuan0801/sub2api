package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/lib/pq"
)

func (r *blogRepository) UploadImage(ctx context.Context, postID int64, data []byte) (string, error) {
	contentType, err := service.BlogUploadContentType(data)
	if err != nil {
		return "", err
	}
	id := uuid.New()
	_, err = r.db.ExecContext(ctx, "INSERT INTO blog_images(id,post_id,content_type,data) VALUES($1,$2,$3,$4)", id, postID, contentType, data)
	var pgErr *pq.Error
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return "", service.ErrBlogNotFound
	}
	if err != nil {
		return "", err
	}
	return service.BlogImagePrefix + id.String(), nil
}

func readBlogImage(row *sql.Row) (*service.BlogImage, error) {
	var image service.BlogImage
	err := row.Scan(&image.ContentType, &image.Data)
	return &image, blogError(err)
}

func (r *blogRepository) AdminImage(ctx context.Context, postID int64, id uuid.UUID) (*service.BlogImage, error) {
	return readBlogImage(r.db.QueryRowContext(ctx, "SELECT content_type,data FROM blog_images WHERE post_id=$1 AND id=$2", postID, id))
}

func (r *blogRepository) PublishedImage(ctx context.Context, id uuid.UUID) (*service.BlogImage, error) {
	return readBlogImage(r.db.QueryRowContext(ctx, `SELECT i.content_type,i.data FROM blog_images i
		JOIN blog_publication_images p ON p.image_id=i.id AND p.post_id=i.post_id WHERE i.id=$1`, id))
}

func checkBlogImages(ctx context.Context, tx *sql.Tx, postID int64, refs []uuid.UUID) error {
	if len(refs) == 0 {
		return nil
	}
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM blog_images WHERE post_id=$1 AND id=ANY($2::uuid[])", postID, pq.Array(refs)).Scan(&count); err != nil {
		return err
	}
	if count != len(refs) {
		return service.ErrBlogInvalid
	}
	return nil
}
