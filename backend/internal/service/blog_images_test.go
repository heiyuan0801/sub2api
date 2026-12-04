package service

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestBlogImageFormats(t *testing.T) {
	picture := image.NewRGBA(image.Rect(0, 0, 2, 2))
	var jpg, g, p bytes.Buffer
	require.NoError(t, jpeg.Encode(&jpg, picture, nil))
	require.NoError(t, gif.Encode(&g, picture, nil))
	require.NoError(t, png.Encode(&p, picture))
	// One green pixel in lossless WebP.
	webp, err := base64.StdEncoding.DecodeString("UklGRhwAAABXRUJQVlA4TA8AAAAvAAAAAAdQwIj+ByKi/wEA")
	require.NoError(t, err)
	for contentType, data := range map[string][]byte{
		"image/png": p.Bytes(), "image/gif": g.Bytes(), "image/jpeg": jpg.Bytes(), "image/webp": webp,
	} {
		t.Run(contentType, func(t *testing.T) {
			got, err := BlogUploadContentType(data)
			require.NoError(t, err)
			require.Equal(t, contentType, got)
			_, err = BlogUploadContentType(data[:len(data)/2])
			require.ErrorIs(t, err, ErrBlogInvalid)
		})
	}
}

func TestBlogImageReferences(t *testing.T) {
	id := uuid.New()
	path := BlogImagePrefix + id.String()
	other := BlogImagePrefix + uuid.NewString()
	body := "![first](" + path + ")\n\n![second][same]\n\n[same]: " + path + "\n\n[ordinary link](" + other + ")\n\n`![](" + other + ")`"
	refs, cover, err := BlogImageReferences(body, path)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{id}, refs)
	require.Equal(t, &id, cover)
	for _, invalid := range []string{"https://example.com/test.png", "/api/v1/docs/images/" + id.String(), path + "?size=small", "broken"} {
		_, _, err := BlogImageReferences("", invalid)
		require.ErrorIs(t, err, ErrBlogInvalid)
	}
	_, _, err = BlogImageReferences("![]("+BlogImagePrefix+"invalid)", "")
	require.ErrorIs(t, err, ErrBlogInvalid)
}
