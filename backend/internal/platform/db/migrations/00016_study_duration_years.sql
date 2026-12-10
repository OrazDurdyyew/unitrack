-- +goose Up
ALTER TABLE institution_settings
    ADD COLUMN IF NOT EXISTS default_duration_years smallint NOT NULL DEFAULT 5
    CHECK (default_duration_years BETWEEN 1 AND 8);

ALTER TABLE faculties
    ADD COLUMN IF NOT EXISTS default_duration_years smallint
    CHECK (default_duration_years IS NULL OR default_duration_years BETWEEN 1 AND 8);

ALTER TABLE study_groups
    ADD COLUMN IF NOT EXISTS duration_years smallint
    CHECK (duration_years IS NULL OR duration_years BETWEEN 1 AND 8);

-- +goose Down
ALTER TABLE study_groups DROP COLUMN IF EXISTS duration_years;
ALTER TABLE faculties DROP COLUMN IF EXISTS default_duration_years;
ALTER TABLE institution_settings DROP COLUMN IF EXISTS default_duration_years;
