package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/zrdv/runsom/internal/application"
	"github.com/zrdv/runsom/internal/domain"
)

func (s *ActivityStore) FindNextProcessingActivityID(ctx context.Context) (uuid.UUID, error) {
	const query = `SELECT id FROM activities WHERE status = $1 ORDER BY received_at, id LIMIT 1`

	var activityID uuid.UUID
	err := s.pool.QueryRow(ctx, query, domain.ActivityStatusProcessing).Scan(&activityID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, application.ErrNoActivitiesToProcess
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("find next processing activity: %w", err)
	}

	return activityID, nil
}
