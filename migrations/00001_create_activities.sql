-- +goose Up
CREATE TABLE activities (
    id UUID PRIMARY KEY,

    started_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ NOT NULL,
    steps BIGINT NOT NULL,
    pauses JSONB NOT NULL DEFAULT '[]'::jsonb,
    device_time_zone TEXT NOT NULL,
    schema_version INTEGER NOT NULL,

    status TEXT NOT NULL,
    server_active_duration_seconds BIGINT,
    decision TEXT,
    reward_amount_kopecks BIGINT,

    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT activities_status_check
        CHECK (status IN ('processing', 'rejected', 'simulated')),

    CONSTRAINT activities_decision_check
        CHECK (
            decision IS NULL
            OR decision IN (
                'accepted',
                'insufficient_duration',
                'no_steps'
            )
        )
);

CREATE INDEX activities_processing_queue_idx
    ON activities (received_at)
    WHERE status = 'processing';

-- +goose Down
DROP TABLE activities;