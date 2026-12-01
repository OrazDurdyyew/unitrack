-- +goose Up
CREATE TABLE faculties (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code       text NOT NULL UNIQUE,
    name       text NOT NULL,
    is_active  boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE users
    ADD CONSTRAINT fk_users_faculty_id
    FOREIGN KEY (faculty_id) REFERENCES faculties (id);

CREATE TABLE dormitories (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL UNIQUE,
    is_active  boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE academic_years (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text NOT NULL UNIQUE,
    start_year integer NOT NULL CHECK (start_year BETWEEN 2000 AND 2100),
    starts_at  date NOT NULL,
    ends_at    date NOT NULL,
    is_current boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at)
);

-- Только один учебный год может быть текущим одновременно.
CREATE UNIQUE INDEX idx_academic_years_single_current
    ON academic_years (is_current)
    WHERE is_current = true;

CREATE TABLE study_groups (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    faculty_id     uuid NOT NULL REFERENCES faculties (id),
    name           text NOT NULL,
    admission_year integer NOT NULL CHECK (admission_year BETWEEN 2000 AND 2100),
    shift          text NOT NULL CHECK (shift IN ('morning', 'afternoon')),
    curator_id     uuid REFERENCES users (id),
    status         text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'graduated', 'archived')),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (faculty_id, name)
);

CREATE INDEX idx_study_groups_faculty_id ON study_groups (faculty_id);
CREATE INDEX idx_study_groups_curator_id ON study_groups (curator_id) WHERE curator_id IS NOT NULL;
CREATE INDEX idx_study_groups_status ON study_groups (status);

CREATE TABLE group_name_history (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    group_id   uuid NOT NULL REFERENCES study_groups (id),
    name       text NOT NULL,
    from_date  date NOT NULL,
    to_date    date,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (to_date IS NULL OR to_date >= from_date)
);

CREATE INDEX idx_group_name_history_group_id ON group_name_history (group_id);

-- +goose Down
DROP TABLE group_name_history;
DROP TABLE study_groups;
DROP TABLE academic_years;
DROP TABLE dormitories;
ALTER TABLE users DROP CONSTRAINT fk_users_faculty_id;
DROP TABLE faculties;
