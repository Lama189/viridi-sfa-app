package auth

import (
	"time"

	"github.com/Lama189/viridi-sfa-app/backend/internal/domain"
	"github.com/google/uuid"
)

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
}

type EmployeeOutputDTO struct {
	ID        uuid.UUID           `json:"id"`
	Phone     string              `json:"phone"`
	FullName  string              `json:"full_name"`
	Role      domain.EmployeeRole `json:"role"`
	IsActive  bool                `json:"is_active"`
	CreatedAt time.Time           `json:"created_at"`
	UpdatedAt time.Time           `json:"updated_at"`
}

type ClientOutputDTO struct {
	ID             uuid.UUID `json:"id"`
	Phone          string    `json:"phone"`
	FullName       string    `json:"full_name"`
	TelegramChatID *int64    `json:"telegram_chat_id,omitempty"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type EmployeeDeviceOutputDTO struct {
	ID         uuid.UUID `json:"id"`
	EmployeeID uuid.UUID `json:"employee_id"`
	FCMToken   string    `json:"fcm_token"`
	DeviceType string    `json:"device_type"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

type EmployeeWithTokens struct {
	Employee *EmployeeOutputDTO `json:"employee"`
	Tokens   TokenPair          `json:"tokens"`
}

type ClientWithTokens struct {
	Client *ClientOutputDTO `json:"client"`
	Tokens TokenPair        `json:"tokens"`
}

type CreateEmployeeDTO struct {
	Phone    string              `json:"phone"`
	Password string              `json:"password"`
	FullName string              `json:"full_name"`
	Role     domain.EmployeeRole `json:"role"`
}

type UpdateEmployeeDTO struct {
	Phone    *string              `json:"phone"`
	Password *string              `json:"password"`
	FullName *string              `json:"full_name"`
	Role     *domain.EmployeeRole `json:"role"`
	IsActive *bool                `json:"is_active"`
}

type RegisterClientDTO struct {
	InviteCode     string  `json:"invite_code"`
	Phone          string  `json:"phone"`
	FullName       string  `json:"full_name"`
	Password       *string `json:"password"`
	TelegramChatID *int64  `json:"telegram_chat_id"`
}

type UpdateClientDTO struct {
	Phone          *string `json:"phone"`
	FullName       *string `json:"full_name"`
	Password       *string `json:"password"`
	TelegramChatID *int64  `json:"telegram_chat_id"`
	IsActive       *bool   `json:"is_active"`
}

func toOutputEmployeeDTO(e *domain.Employee) *EmployeeOutputDTO {
	if e == nil {
		return nil
	}
	return &EmployeeOutputDTO{
		ID:        e.ID,
		Phone:     e.Phone,
		FullName:  e.FullName,
		Role:      e.Role,
		IsActive:  e.IsActive,
		CreatedAt: e.CreatedAt,
		UpdatedAt: e.UpdatedAt,
	}
}

func toOutputEmployeeDTOs(list []*domain.Employee) []*EmployeeOutputDTO {
	out := make([]*EmployeeOutputDTO, 0, len(list))
	for _, e := range list {
		out = append(out, toOutputEmployeeDTO(e))
	}
	return out
}

func toOutputClientDTO(c *domain.Client) *ClientOutputDTO {
	if c == nil {
		return nil
	}
	return &ClientOutputDTO{
		ID:             c.ID,
		Phone:          c.Phone,
		FullName:       c.FullName,
		TelegramChatID: c.TelegramChatID,
		IsActive:       c.IsActive,
		CreatedAt:      c.CreatedAt,
		UpdatedAt:      c.UpdatedAt,
	}
}

func toOutputClientDTOs(list []*domain.Client) []*ClientOutputDTO {
	out := make([]*ClientOutputDTO, 0, len(list))
	for _, c := range list {
		out = append(out, toOutputClientDTO(c))
	}
	return out
}

func toOutputEmployeeDeviceDTO(d *domain.EmployeeDevice) *EmployeeDeviceOutputDTO {
	if d == nil {
		return nil
	}
	return &EmployeeDeviceOutputDTO{
		ID:         d.ID,
		EmployeeID: d.EmployeeID,
		FCMToken:   d.FCMToken,
		DeviceType: d.DeviceType,
		CreatedAt:  d.CreatedAt,
		UpdatedAt:  d.UpdatedAt,
	}
}
