-- +goose Up
CREATE TABLE students (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    full_name           text NOT NULL,
    student_card_number text NOT NULL UNIQUE,
    group_id            uuid NOT NULL REFERENCES study_groups (id),
    is_group_leader     boolean NOT NULL DEFAULT false,
    dormitory_id        uuid REFERENCES dormitories (id),
    dormitory_room      text,
    phone               text,
    status              text NOT NULL DEFAULT 'studying' CHECK (status IN (
                            'studying',
                            'academic_leave',
                            'expelled',
                            'graduated'
                        )),
    is_active           boolean NOT NULL DEFAULT true,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_students_group_id ON students (group_id);
CREATE INDEX idx_students_status ON students (status);
CREATE INDEX idx_students_dormitory_id ON students (dormitory_id) WHERE dormitory_id IS NOT NULL;

CREATE TABLE student_group_history (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    student_id uuid NOT NULL REFERENCES students (id),
    group_id   uuid NOT NULL REFERENCES study_groups (id),
    from_date  date NOT NULL,
    to_date    date,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (to_date IS NULL OR to_date >= from_date)
);

CREATE INDEX idx_student_group_history_student_id ON student_group_history (student_id);
CREATE INDEX idx_student_group_history_group_id ON student_group_history (group_id);

-- +goose Down
DROP TABLE student_group_history;
DROP TABLE students;
