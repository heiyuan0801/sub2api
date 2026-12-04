CREATE TABLE blog_images (
    id UUID PRIMARY KEY,
    post_id BIGINT NOT NULL REFERENCES blog_posts(id) ON DELETE CASCADE,
    content_type TEXT NOT NULL CHECK (content_type IN ('image/png', 'image/jpeg', 'image/gif', 'image/webp')),
    data BYTEA NOT NULL CHECK (octet_length(data) BETWEEN 1 AND 5242880),
    UNIQUE (post_id, id)
);

ALTER TABLE blog_posts ADD COLUMN cover_image_id UUID,
    ADD FOREIGN KEY (id, cover_image_id) REFERENCES blog_images(post_id, id);
ALTER TABLE blog_publications ADD COLUMN cover_image_id UUID,
    ADD FOREIGN KEY (post_id, cover_image_id) REFERENCES blog_images(post_id, id);

-- This is the public allowlist. It changes atomically with the publication.
CREATE TABLE blog_publication_images (
    post_id BIGINT NOT NULL REFERENCES blog_publications(post_id) ON DELETE CASCADE,
    image_id UUID NOT NULL,
    PRIMARY KEY (post_id, image_id),
    FOREIGN KEY (post_id, image_id) REFERENCES blog_images(post_id, id) ON DELETE CASCADE
);
