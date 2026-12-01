-- +goose Up
CREATE TABLE change_requests (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    report_id        uuid NOT NULL REFERENCES reports (id),
    author_id        uuid NOT NULL REFERENCES users (id),
    target_stage     text NOT NULL CHECK (target_stage IN ('dean', 'rectorate')),
    status           text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    reason           text NOT NULL,
    changes_json     jsonb NOT NULL,
    resolved_by      uuid REFERENCES users (id),
    decision_comment text,
    resolved_at      timestamptz,
    reminded_3d_at   timestamptz,
    reminded_7d_at   timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_change_requests_report_id ON change_requests (report_id);
CREATE INDEX idx_change_requests_status ON change_requests (status, created_at);

CREATE TABLE notifications (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users (id),
    event_type  text NOT NULL,
    title       text NOT NULL,
    body        text NOT NULL,
    entity_type text,
    entity_id   uuid,
    is_read     boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX idx_notifications_user_unread ON notifications (user_id, is_read, created_at DESC);

-- +goose Down
DROP TABLE notifications;
DROP TABLE change_requests;
