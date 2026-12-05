package domain

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

type MediaFile struct {
	ID                  uuid.UUID
	Bucket              string
	OriginalObjectName  string
	ThumbnailObjectName *string
	ContentType         string
	Size                int64
	OriginalFilename    *string
	UploadedBy          uuid.UUID
	CreatedAt           time.Time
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
	ID               uuid.UUID
	EmployeeID       uuid.UUID
	Title            string
	Body             string
	NotificationType string
	Payload          map[string]any
	IsRead           bool
	CreatedAt        time.Time
	ReadAt           *time.Time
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
	ID         uuid.UUID
	EmployeeID uuid.UUID
	FCMToken   string
	DeviceType string
	CreatedAt  time.Time
	UpdatedAt  time.Time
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
