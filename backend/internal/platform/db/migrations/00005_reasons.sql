-- +goose Up
CREATE TABLE absence_reasons (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code              text NOT NULL UNIQUE,
    name              text NOT NULL,
    requires_document boolean NOT NULL DEFAULT false,
    requires_comment  boolean NOT NULL DEFAULT false,
    counts_as_absence boolean NOT NULL DEFAULT true,
    is_active         boolean NOT NULL DEFAULT true,
    sort_order        integer NOT NULL DEFAULT 100,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);

-- Начальный набор причин отсутствия из проектного документа §4.4.
INSERT INTO absence_reasons (code, name, requires_document, requires_comment, counts_as_absence, sort_order) VALUES
    ('illness_documented',   'Болезнь (со справкой)',          true,  false, false, 10),
    ('illness_undocumented', 'Болезнь (без справки)',          false, false, true,  20),
    ('family',               'Семейные обстоятельства',        false, false, true,  30),
    ('academic_leave',       'Академический отпуск',           true,  false, false, 40),
    ('academic_trip',        'Академическая поездка / конкурс', true, false, false, 50),
    ('late',                 'Опоздание',                      false, false, false, 60),
    ('other',                'Другое',                         false, true,  true,  70);

-- +goose Down
DROP TABLE absence_reasons;
