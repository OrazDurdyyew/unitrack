-- +goose Up
CREATE TABLE academic_calendar (
    date           date PRIMARY KEY,
    day_type       text NOT NULL CHECK (day_type IN ('working', 'holiday', 'vacation', 'session')),
    is_working_day boolean NOT NULL,
    title          text,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE academic_calendar;
