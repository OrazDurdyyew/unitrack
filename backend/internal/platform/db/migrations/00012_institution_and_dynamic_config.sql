-- +goose Up
CREATE TABLE institution_settings (
    id                      smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    institution_name        text NOT NULL DEFAULT 'UniTrack',
    institution_short_name  text NOT NULL DEFAULT 'UniTrack',
    default_locale          text NOT NULL DEFAULT 'tk' CHECK (default_locale IN ('tk', 'ru')),
    timezone                text NOT NULL DEFAULT 'Asia/Ashgabat',
    max_backdate_days       integer NOT NULL DEFAULT 7 CHECK (max_backdate_days BETWEEN 0 AND 365),
    risk_absences_threshold integer NOT NULL DEFAULT 5 CHECK (risk_absences_threshold BETWEEN 1 AND 100),
    allow_adhoc_reports     boolean NOT NULL DEFAULT true,
    updated_at              timestamptz NOT NULL DEFAULT now()
);

INSERT INTO institution_settings (id) VALUES (1) ON CONFLICT DO NOTHING;

CREATE TABLE custom_field_definitions (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_type text NOT NULL CHECK (entity_type IN ('student', 'study_group')),
    code        text NOT NULL,
    label       text NOT NULL,
    field_type  text NOT NULL CHECK (field_type IN ('text', 'number', 'date', 'boolean', 'select')),
    options     jsonb NOT NULL DEFAULT '[]'::jsonb,
    is_required boolean NOT NULL DEFAULT false,
    sort_order  integer NOT NULL DEFAULT 100,
    is_active   boolean NOT NULL DEFAULT true,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (entity_type, code)
);

CREATE INDEX idx_custom_field_definitions_entity ON custom_field_definitions (entity_type, sort_order);

ALTER TABLE students
    ADD COLUMN IF NOT EXISTS custom_fields jsonb NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE study_groups
    ADD COLUMN IF NOT EXISTS custom_fields jsonb NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE report_types
    ADD COLUMN IF NOT EXISTS faculty_id uuid REFERENCES faculties (id),
    ADD COLUMN IF NOT EXISTS weekdays smallint[] NOT NULL DEFAULT '{1,2,3,4,5,6}',
    ADD COLUMN IF NOT EXISTS sort_order integer NOT NULL DEFAULT 100,
    ADD COLUMN IF NOT EXISTS allow_multiple_per_day boolean NOT NULL DEFAULT false;

CREATE INDEX idx_report_types_faculty ON report_types (faculty_id, sort_order);

ALTER TABLE study_groups DROP CONSTRAINT IF EXISTS study_groups_shift_check;
ALTER TABLE study_groups
    ADD CONSTRAINT study_groups_shift_check CHECK (length(trim(shift)) > 0);

ALTER TABLE reports DROP CONSTRAINT IF EXISTS reports_shift_check;
ALTER TABLE reports
    ADD CONSTRAINT reports_shift_check CHECK (length(trim(shift)) > 0);

CREATE TABLE role_permissions_override (
    role        text PRIMARY KEY CHECK (role IN (
                    'admin',
                    'rector',
                    'prorector',
                    'rectorate_staff',
                    'dean',
                    'vice_dean',
                    'teacher'
                )),
    permissions text[] NOT NULL DEFAULT '{}',
    updated_at  timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE IF EXISTS role_permissions_override;
ALTER TABLE reports DROP CONSTRAINT IF EXISTS reports_shift_check;
ALTER TABLE reports ADD CONSTRAINT reports_shift_check CHECK (shift IN ('morning', 'afternoon'));
ALTER TABLE study_groups DROP CONSTRAINT IF EXISTS study_groups_shift_check;
ALTER TABLE study_groups ADD CONSTRAINT study_groups_shift_check CHECK (shift IN ('morning', 'afternoon'));
DROP INDEX IF EXISTS idx_report_types_faculty;
ALTER TABLE report_types
    DROP COLUMN IF EXISTS allow_multiple_per_day,
    DROP COLUMN IF EXISTS sort_order,
    DROP COLUMN IF EXISTS weekdays,
    DROP COLUMN IF EXISTS faculty_id;
ALTER TABLE study_groups DROP COLUMN IF EXISTS custom_fields;
ALTER TABLE students DROP COLUMN IF EXISTS custom_fields;
DROP TABLE IF EXISTS custom_field_definitions;
DROP TABLE IF EXISTS institution_settings;
