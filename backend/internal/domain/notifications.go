package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

type MediaFile struct {
	ID                  uuid.UUID `json:"id"`
	Bucket              string    `json:"bucket"`
	OriginalObjectName  string    `json:"original_object_name"`
	ThumbnailObjectName *string   `json:"thumbnail_object_name,omitempty"`
	ContentType         string    `json:"content_type"`
	Size                int64     `json:"size"`
	OriginalFilename    *string   `json:"original_filename,omitempty"`
	UploadedBy          uuid.UUID `json:"uploaded_by"`
	CreatedAt           time.Time `json:"created_at"`
}

func NewMediaFile(
	bucket, originalObjectName, contentType string,
	size int64,
	uploadedBy uuid.UUID,
	thumbnailObjectName, originalFilename *string,
) *MediaFile {
	return &MediaFile{
		ID:                  uuid.New(),
		Bucket:              bucket,
		OriginalObjectName:  originalObjectName,
		ThumbnailObjectName: thumbnailObjectName,
		ContentType:         contentType,
		Size:                size,
		OriginalFilename:    originalFilename,
		UploadedBy:          uploadedBy,
		CreatedAt:           time.Now().UTC(),
	}
}

type Notification struct {
	ID               uuid.UUID      `json:"id"`
	EmployeeID       uuid.UUID      `json:"employee_id"`
	Title            string         `json:"title"`
	Body             string         `json:"body"`
	NotificationType string         `json:"notification_type"`
	Payload          map[string]any `json:"payload"`
	IsRead           bool           `json:"is_read"`
	CreatedAt        time.Time      `json:"created_at"`
	ReadAt           *time.Time     `json:"read_at,omitempty"`
}

func NewNotification(
	employeeID uuid.UUID,
	title, body, notificationType string,
	payload map[string]any,
) *Notification {
	if notificationType == "" {
		notificationType = "general"
	}
	if payload == nil {
		payload = make(map[string]any)
	}
	return &Notification{
		ID:               uuid.New(),
		EmployeeID:       employeeID,
		Title:            title,
		Body:             body,
		NotificationType: notificationType,
		Payload:          payload,
		IsRead:           false,
		CreatedAt:        time.Now().UTC(),
	}
}

func (n *Notification) MarkAsRead() {
	now := time.Now().UTC()
	n.IsRead = true
	n.ReadAt = &now
}

type EmployeeDevice struct {
	ID         uuid.UUID `json:"id"`
	EmployeeID uuid.UUID `json:"employee_id"`
	FCMToken   string    `json:"fcm_token"`
	DeviceType string    `json:"device_type"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

func NewEmployeeDevice(employeeID uuid.UUID, fcmToken, deviceType string) *EmployeeDevice {
	if deviceType == "" {
		deviceType = "android"
	}
	now := time.Now().UTC()
	return &EmployeeDevice{
		ID:         uuid.New(),
		EmployeeID: employeeID,
		FCMToken:   fcmToken,
		DeviceType: deviceType,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
}

func (d *EmployeeDevice) Touch() {
	d.UpdatedAt = time.Now().UTC()
}

type OutboxMessage struct {
	ID            uuid.UUID
	EventType     string
	AggregateType AggregateType
	AggregateID   uuid.UUID
	Payload       map[string]any
	CreatedAt     time.Time
	ProcessedAt   *time.Time
}

func NewOutboxMessage(
	eventType string,
	aggregateType AggregateType,
	aggregateID uuid.UUID,
	payload map[string]any,
	now time.Time,
) *OutboxMessage {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if payload == nil {
		payload = make(map[string]any)
	}
	return &OutboxMessage{
		ID:            uuid.New(),
		EventType:     eventType,
		AggregateType: aggregateType,
		AggregateID:   aggregateID,
		Payload:       payload,
		CreatedAt:     now,
	}
}

func (m *OutboxMessage) MarkProcessed(now time.Time) error {
	if m.ProcessedAt != nil {
		return fmt.Errorf("%w: outbox message is already processed", ErrValidation)
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	m.ProcessedAt = &now
	return nil
}

func (m *OutboxMessage) IsProcessed() bool {
	return m.ProcessedAt != nil
}
