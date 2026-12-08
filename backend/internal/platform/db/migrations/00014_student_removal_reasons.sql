-- +goose Up
CREATE TABLE student_removal_reasons (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code             text NOT NULL UNIQUE,
    name             text NOT NULL,
    requires_comment boolean NOT NULL DEFAULT false,
    sort_order       integer NOT NULL DEFAULT 100,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);

INSERT INTO student_removal_reasons (code, name, requires_comment, sort_order) VALUES
    ('added_by_mistake', 'Ошибочно добавлен', false, 10),
    ('own_request', 'По собственному желанию', false, 20),
    ('academic_failure', 'Академическая неуспеваемость', true, 30),
    ('transfer_other_university', 'Перевод в другой вуз', true, 40),
    ('discipline_violation', 'Нарушение правил внутреннего распорядка', true, 50);

-- +goose Down
DROP TABLE student_removal_reasons;
