package postgres

import (
	"context"
	"fmt"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
)

type VisitMediaRepository struct {
	db DB
}

func NewVisitMediaRepository(db DB) *VisitMediaRepository {
	return &VisitMediaRepository{db: db}
}

func (r *VisitMediaRepository) Add(ctx context.Context, vm *domain.VisitMedia) error {
	const q = `INSERT INTO visit_media (id, visit_id, media_id, created_at) VALUES ($1,$2,$3,$4)`
	_, err := r.db.Exec(ctx, q, vm.ID, vm.VisitID, vm.MediaID, vm.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert visit media: %w", err)
	}
	return nil
}

func (r *VisitMediaRepository) Get(ctx context.Context, visitID, mediaID uuid.UUID) (*domain.VisitMedia, error) {
	const q = `SELECT id, visit_id, media_id, created_at FROM visit_media WHERE visit_id = $1 AND media_id = $2`
	var vm domain.VisitMedia
	err := r.db.QueryRow(ctx, q, visitID, mediaID).Scan(&vm.ID, &vm.VisitID, &vm.MediaID, &vm.CreatedAt)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("get visit media: %w", err)
	}
	return &vm, nil
}

func (r *VisitMediaRepository) ListByVisit(ctx context.Context, visitID uuid.UUID) ([]*domain.VisitMedia, error) {
	const q = `SELECT id, visit_id, media_id, created_at FROM visit_media WHERE visit_id = $1 ORDER BY created_at ASC`
	rows, err := r.db.Query(ctx, q, visitID)
	if err != nil {
		return nil, fmt.Errorf("list visit media: %w", err)
	}
	defer rows.Close()

	var result []*domain.VisitMedia
	for rows.Next() {
		var vm domain.VisitMedia
		if err := rows.Scan(&vm.ID, &vm.VisitID, &vm.MediaID, &vm.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan visit media: %w", err)
		}
		result = append(result, &vm)
	}
	return result, rows.Err()
}

func (r *VisitMediaRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `DELETE FROM visit_media WHERE id = $1`
	_, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete visit media: %w", err)
	}
	return nil
}

func (r *VisitMediaRepository) DeleteAllForVisit(ctx context.Context, visitID uuid.UUID) error {
	const q = `DELETE FROM visit_media WHERE visit_id = $1`
	_, err := r.db.Exec(ctx, q, visitID)
	if err != nil {
		return fmt.Errorf("delete all visit media: %w", err)
	}
	return nil
}

func (r *VisitMediaRepository) Exists(ctx context.Context, visitID, mediaID uuid.UUID) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM visit_media WHERE visit_id = $1 AND media_id = $2)`
	var exists bool
	if err := r.db.QueryRow(ctx, q, visitID, mediaID).Scan(&exists); err != nil {
		return false, fmt.Errorf("exists visit media: %w", err)
	}
	return exists, nil
}
