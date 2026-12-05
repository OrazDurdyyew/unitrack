-- +goose Up
ALTER TABLE institution_settings
    ADD COLUMN IF NOT EXISTS dormitory_check_mode text NOT NULL DEFAULT 'by_group'
    CHECK (dormitory_check_mode IN ('by_group', 'by_room'));

ALTER TABLE faculties
    ADD COLUMN IF NOT EXISTS dormitory_check_mode text
    CHECK (dormitory_check_mode IS NULL OR dormitory_check_mode IN ('by_group', 'by_room'));

-- +goose Down
ALTER TABLE faculties DROP COLUMN IF EXISTS dormitory_check_mode;
ALTER TABLE institution_settings DROP COLUMN IF EXISTS dormitory_check_mode;
