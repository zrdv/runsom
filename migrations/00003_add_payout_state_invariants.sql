-- +goose Up

ALTER TABLE payouts
    ADD CONSTRAINT payouts_contract_covers_reward_check
    CHECK (
        contract_amount_kopecks IS NULL
        OR contract_amount_kopecks >= amount_kopecks
    ),
    ADD CONSTRAINT payouts_failure_reason_check
    CHECK (
        failure_reason IS NULL
        OR failure_reason IN (
            'insufficient_funds',
            'provider_refused'
        )
    ),
    ADD CONSTRAINT payouts_state_fields_check
    CHECK (
        (
            status = 'pending'
            AND request_id IS NULL
            AND payment_id IS NULL
            AND contract_amount_kopecks IS NULL
            AND credited_amount_kopecks IS NULL
            AND failure_reason IS NULL
            AND provider_error_code IS NULL
        )
        OR (
            status IN ('prepared', 'processing')
            AND request_id IS NOT NULL
            AND request_id <> ''
            AND payment_id IS NULL
            AND contract_amount_kopecks IS NOT NULL
            AND credited_amount_kopecks IS NULL
            AND failure_reason IS NULL
            AND provider_error_code IS NULL
        )
        OR (
            status = 'succeeded'
            AND request_id IS NOT NULL
            AND request_id <> ''
            AND payment_id IS NOT NULL
            AND payment_id <> ''
            AND contract_amount_kopecks IS NOT NULL
            AND credited_amount_kopecks = amount_kopecks
            AND failure_reason IS NULL
            AND provider_error_code IS NULL
        )
        OR (
            status = 'not_paid'
            AND payment_id IS NULL
            AND credited_amount_kopecks IS NULL
            AND failure_reason IS NOT NULL
            AND failure_reason <> ''
            AND provider_error_code IS NOT NULL
            AND provider_error_code <> ''
        )
    );

-- +goose Down

ALTER TABLE payouts
    DROP CONSTRAINT payouts_state_fields_check,
    DROP CONSTRAINT payouts_failure_reason_check,
    DROP CONSTRAINT payouts_contract_covers_reward_check;
