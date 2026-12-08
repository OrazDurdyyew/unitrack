-- +goose Up
ALTER TABLE institution_settings
    ADD COLUMN IF NOT EXISTS logo_bytes bytea,
    ADD COLUMN IF NOT EXISTS logo_content_type text,
    ADD COLUMN IF NOT EXISTS logo_updated_at timestamptz;

-- +goose Down
ALTER TABLE institution_settings
    DROP COLUMN IF EXISTS logo_updated_at,
    DROP COLUMN IF EXISTS logo_content_type,
    DROP COLUMN IF EXISTS logo_bytes;
