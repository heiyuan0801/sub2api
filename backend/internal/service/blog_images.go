package service

import (
	"bytes"
	"image"
	"slices"
	"strings"

	"github.com/google/uuid"
)

const BlogImagePrefix = "/api/v1/blog/images/"

type BlogImage struct {
	ContentType string
	Data        []byte
}

func BlogUploadContentType(data []byte) (string, error) {
	contentType, ok := docImageType(data)
	if !ok {
		return "", ErrBlogInvalid
	}
	// Once dimensions and byte length are bounded, decode the pixels to reject
	// uploads that contain a plausible image header but no usable picture.
	if _, _, err := image.Decode(bytes.NewReader(data)); err != nil {
		return "", ErrBlogInvalid
	}
	return contentType, nil
}

func BlogImageReferences(markdown, cover string) (refs []uuid.UUID, coverID *uuid.UUID, err error) {
	refs, err = markdownImageIDs(markdown, BlogImagePrefix, ErrBlogInvalid)
	if err != nil || cover == "" {
		return refs, nil, err
	}
	rawID, ok := strings.CutPrefix(cover, BlogImagePrefix)
	id, err := uuid.Parse(rawID)
	if !ok || err != nil || rawID != id.String() {
		return nil, nil, ErrBlogInvalid
	}
	if !slices.Contains(refs, id) {
		refs = append(refs, id)
	}
	return refs, &id, nil
}
