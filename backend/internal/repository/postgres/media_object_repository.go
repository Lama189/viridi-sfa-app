package postgres

import (
	"context"
	"fmt"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
)

type MediaObjectRepository struct {
	db DB
}

func NewMediaObjectRepository(db DB) *MediaObjectRepository {
	return &MediaObjectRepository{db: db}
}

func (r *MediaObjectRepository) Add(ctx context.Context, m *domain.MediaFile) error {
	const q = `
		INSERT INTO media_objects (id, bucket, original_object_name, thumbnail_object_name, content_type, size, original_filename, uploaded_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`
	origName := ""
	if m.OriginalFilename != nil {
		origName = *m.OriginalFilename
	}
	_, err := r.db.Exec(ctx, q, m.ID, m.Bucket, m.OriginalObjectName, m.ThumbnailObjectName, m.ContentType, m.Size, origName, m.UploadedBy, m.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert media object: %w", err)
	}
	return nil
}

func (r *MediaObjectRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.MediaFile, error) {
	const q = `
		SELECT id, bucket, original_object_name, thumbnail_object_name, content_type, size, original_filename, uploaded_by, created_at
		FROM media_objects WHERE id = $1`
	var m domain.MediaFile
	var origName string
	err := r.db.QueryRow(ctx, q, id).Scan(&m.ID, &m.Bucket, &m.OriginalObjectName, &m.ThumbnailObjectName, &m.ContentType, &m.Size, &origName, &m.UploadedBy, &m.CreatedAt)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("get media object: %w", err)
	}
	if origName != "" {
		m.OriginalFilename = &origName
	}
	return &m, nil
}

func (r *MediaObjectRepository) Exists(ctx context.Context, id uuid.UUID) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM media_objects WHERE id = $1)`
	var exists bool
	if err := r.db.QueryRow(ctx, q, id).Scan(&exists); err != nil {
		return false, fmt.Errorf("exists media object: %w", err)
	}
	return exists, nil
}

func (r *MediaObjectRepository) Update(ctx context.Context, m *domain.MediaFile) error {
	const q = `
		UPDATE media_objects
		SET bucket = $2, original_object_name = $3, thumbnail_object_name = $4, content_type = $5, size = $6, original_filename = $7
		WHERE id = $1`
	origName := ""
	if m.OriginalFilename != nil {
		origName = *m.OriginalFilename
	}
	_, err := r.db.Exec(ctx, q, m.ID, m.Bucket, m.OriginalObjectName, m.ThumbnailObjectName, m.ContentType, m.Size, origName)
	if err != nil {
		return fmt.Errorf("update media object: %w", err)
	}
	return nil
}

func (r *MediaObjectRepository) Delete(ctx context.Context, id uuid.UUID) error {
	const q = `DELETE FROM media_objects WHERE id = $1`
	_, err := r.db.Exec(ctx, q, id)
	if err != nil {
		return fmt.Errorf("delete media object: %w", err)
	}
	return nil
}
