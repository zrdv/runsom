-- +goose Up

ALTER TABLE activities
    DROP CONSTRAINT activities_status_check;

ALTER TABLE activities
    ADD CONSTRAINT activities_status_check
    CHECK (
        status IN (
            'processing',
            'rejected',
            'simulated',
            'accepted'
        )
    );

CREATE TABLE payouts (
    activity_id UUID PRIMARY KEY REFERENCES activities(id),

    status TEXT NOT NULL,
    amount_kopecks BIGINT NOT NULL,

    contract_amount_kopecks BIGINT,
    credited_amount_kopecks BIGINT,

    request_id TEXT UNIQUE,
    payment_id TEXT UNIQUE,

    failure_reason TEXT,
    provider_error_code TEXT,

    process_attempts INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT payouts_status_check
        CHECK (
            status IN (
                'pending',
                'prepared',
                'processing',
                'succeeded',
                'not_paid'
            )
        ),
    
    CONSTRAINT payouts_amount_positive_check
        CHECK (amount_kopecks > 0),

    CONSTRAINT payouts_contract_amount_non_negative_check
        CHECK (
            contract_amount_kopecks IS NULL
            OR contract_amount_kopecks >= 0
        ),

    CONSTRAINT payouts_credited_amount_non_negative_check
        CHECK (
            credited_amount_kopecks IS NULL
            OR credited_amount_kopecks >= 0
        ),

    CONSTRAINT payouts_process_attempts_non_negative_check
        CHECK (process_attempts >= 0)
);

CREATE INDEX payouts_processing_queue_idx
    ON payouts (next_attempt_at, created_at)
    WHERE status IN ('pending', 'prepared', 'processing');

-- +goose Down

DROP TABLE payouts;

ALTER TABLE activities
    DROP CONSTRAINT activities_status_check;

ALTER TABLE activities
    ADD CONSTRAINT activities_status_check
    CHECK (
        status IN (
            'processing',
            'rejected',
            'simulated'
        )
    );