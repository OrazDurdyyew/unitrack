-- +goose Up
CREATE TABLE IF NOT EXISTS app_releases (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    platform text NOT NULL DEFAULT 'android' CHECK (platform IN ('android', 'ios')),
    version_code integer NOT NULL CHECK (version_code >= 1),
    version_name text NOT NULL,
    min_version_code integer NOT NULL DEFAULT 1 CHECK (min_version_code >= 1),
    download_url text NOT NULL DEFAULT '',
    sha256 text NOT NULL DEFAULT '',
    release_notes text NOT NULL DEFAULT '',
    file_name text,
    file_data bytea,
    file_size_bytes integer NOT NULL DEFAULT 0,
    is_active boolean NOT NULL DEFAULT true,
    published_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (platform, version_code)
);

CREATE INDEX IF NOT EXISTS idx_app_releases_platform_active
    ON app_releases (platform, is_active, version_code DESC);

-- +goose Down
DROP TABLE IF EXISTS app_releases;
