ALTER TABLE support_ticket_messages
    DROP CONSTRAINT support_ticket_messages_body_check,
    ADD CONSTRAINT support_ticket_messages_body_check CHECK (length(body) <= 6000);

CREATE TABLE support_ticket_attachments (
    id BIGSERIAL PRIMARY KEY,
    message_id BIGINT NOT NULL REFERENCES support_ticket_messages(id) ON DELETE CASCADE,
    file_name VARCHAR(180) NOT NULL CHECK (length(file_name) > 0),
    content_type TEXT NOT NULL CHECK (content_type IN ('image/png', 'image/jpeg', 'image/webp', 'image/gif')),
    width INTEGER NOT NULL CHECK (width > 0),
    height INTEGER NOT NULL CHECK (height > 0),
    data BYTEA NOT NULL CHECK (octet_length(data) BETWEEN 1 AND 5242880),
    size INTEGER GENERATED ALWAYS AS (octet_length(data)) STORED
);

CREATE INDEX support_ticket_attachments_message_id_idx ON support_ticket_attachments (message_id, id);
