package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
)

type OutboxRepository struct {
	db DB
}

func NewOutboxRepository(db DB) *OutboxRepository {
	return &OutboxRepository{db: db}
}

func (r *OutboxRepository) Add(ctx context.Context, msg *domain.OutboxMessage) error {
	payloadJSON, err := json.Marshal(msg.Payload)
	if err != nil {
		return fmt.Errorf("marshal outbox payload: %w", err)
	}
	const q = `
		INSERT INTO outbox_messages (id, event_type, aggregate_type, aggregate_id, payload, created_at, processed_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)`
	_, err = r.db.Exec(ctx, q, msg.ID, msg.EventType, string(msg.AggregateType), msg.AggregateID, payloadJSON, msg.CreatedAt, msg.ProcessedAt)
	if err != nil {
		return fmt.Errorf("insert outbox message: %w", err)
	}
	return nil
}

func (r *OutboxRepository) ListUnprocessed(ctx context.Context, limit int) ([]*domain.OutboxMessage, error) {
	const q = `
		SELECT id, event_type, aggregate_type, aggregate_id, payload, created_at, processed_at
		FROM outbox_messages
		WHERE processed_at IS NULL
		ORDER BY created_at ASC
		LIMIT $1
		FOR UPDATE SKIP LOCKED`
	rows, err := r.db.Query(ctx, q, limit)
	if err != nil {
		return nil, fmt.Errorf("list unprocessed outbox messages: %w", err)
	}
	defer rows.Close()

	var result []*domain.OutboxMessage
	for rows.Next() {
		var msg domain.OutboxMessage
		var aggTypeStr string
		var payloadBytes []byte
		if err := rows.Scan(&msg.ID, &msg.EventType, &aggTypeStr, &msg.AggregateID, &payloadBytes, &msg.CreatedAt, &msg.ProcessedAt); err != nil {
			return nil, fmt.Errorf("scan outbox message: %w", err)
		}
		msg.AggregateType = domain.AggregateType(aggTypeStr)
		if len(payloadBytes) > 0 {
			_ = json.Unmarshal(payloadBytes, &msg.Payload)
		}
		result = append(result, &msg)
	}
	return result, rows.Err()
}

func (r *OutboxRepository) MarkProcessed(ctx context.Context, id uuid.UUID) error {
	const q = `UPDATE outbox_messages SET processed_at = now() WHERE id = $1`
	_, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("mark outbox message processed: %w", err)
	}
	return nil
}
