-- +goose Up
CREATE INDEX activities_history_idx
    ON activities (started_at DESC, id DESC);

-- +goose Down
DROP INDEX activities_history_idx;
