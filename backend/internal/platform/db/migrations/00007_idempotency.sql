-- +goose Up
CREATE TABLE idempotency_keys (
    key           uuid PRIMARY KEY,
    method        text NOT NULL,
    path          text NOT NULL,
    request_hash  text NOT NULL,
    status_code   integer NOT NULL,
    response_body bytea NOT NULL,
    content_type  text NOT NULL DEFAULT 'application/json',
    created_at    timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL
);

CREATE INDEX idx_idempotency_keys_expires_at ON idempotency_keys (expires_at);

-- +goose Down
DROP TABLE idempotency_keys;
