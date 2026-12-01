-- +goose Up
CREATE TABLE report_types (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code           text NOT NULL UNIQUE,
    name           text NOT NULL,
    by_shift       boolean NOT NULL DEFAULT false,
    dormitory_only boolean NOT NULL DEFAULT false,
    requires_title boolean NOT NULL DEFAULT false,
    expected_daily boolean NOT NULL DEFAULT false,
    due_time       text,
    is_active      boolean NOT NULL DEFAULT true,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);

-- Начальные типы отчётов из проектного документа §4.3 и §4.7.
INSERT INTO report_types (code, name, by_shift, dormitory_only, requires_title, expected_daily, due_time) VALUES
    ('morning_lineup', 'Утреннее построение',            true,  false, false, true,  '10:00'),
    ('dormitory_check', 'Вечерняя проверка в общежитии', false, true,  false, true,  '23:00'),
    ('event',          'Мероприятие',                    false, false, true,  false, NULL);

CREATE TABLE reports (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    report_type_id uuid NOT NULL REFERENCES report_types (id),
    group_id       uuid NOT NULL REFERENCES study_groups (id),
    faculty_id     uuid NOT NULL REFERENCES faculties (id),
    report_date    date NOT NULL,
    shift          text NOT NULL CHECK (shift IN ('morning', 'afternoon')),
    title          text NOT NULL DEFAULT '',
    author_id      uuid NOT NULL REFERENCES users (id),
    status         text NOT NULL DEFAULT 'draft' CHECK (status IN (
                       'draft',
                       'at_dean',
                       'at_rectorate',
                       'approved',
                       'returned'
                   )),
    return_comment text,
    submitted_at   timestamptz,
    approved_at    timestamptz,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (group_id, report_type_id, report_date, title)
);

CREATE INDEX idx_reports_faculty_date ON reports (faculty_id, report_date DESC);
CREATE INDEX idx_reports_status ON reports (status);
CREATE INDEX idx_reports_author_id ON reports (author_id);

CREATE TABLE report_items (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    report_id         uuid NOT NULL REFERENCES reports (id),
    student_id        uuid NOT NULL REFERENCES students (id),
    state             text NOT NULL DEFAULT 'present' CHECK (state IN ('present', 'absent', 'unmarked')),
    reason_id         uuid REFERENCES absence_reasons (id),
    comment           text,
    document_provided boolean NOT NULL DEFAULT false,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    UNIQUE (report_id, student_id)
);

CREATE INDEX idx_report_items_report_id ON report_items (report_id);
CREATE INDEX idx_report_items_student_id ON report_items (student_id);

CREATE TABLE report_history (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    report_id  uuid NOT NULL REFERENCES reports (id),
    actor_id   uuid NOT NULL REFERENCES users (id),
    action     text NOT NULL,
    diff_json  jsonb,
    comment    text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_report_history_report_id ON report_history (report_id, created_at DESC);

-- Журнал аудита: только добавление, без изменения и удаления (проектный документ §4.9).
CREATE TABLE audit_log (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_id    uuid NOT NULL REFERENCES users (id),
    device_info text,
    action      text NOT NULL,
    entity_type text NOT NULL,
    entity_id   uuid,
    old_value   jsonb,
    new_value   jsonb,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_audit_log_created_at ON audit_log (created_at DESC);
CREATE INDEX idx_audit_log_entity ON audit_log (entity_type, entity_id);

-- +goose Down
DROP TABLE audit_log;
DROP TABLE report_history;
DROP TABLE report_items;
DROP TABLE reports;
DROP TABLE report_types;
