package domain

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID             uuid.UUID    `json:"id"`
	Phone          string       `json:"phone"`
	FullName       string       `json:"full_name"`
	PasswordHash   *string      `json:"-"`
	Role           EmployeeRole `json:"role"`
	TelegramChatID *int64       `json:"telegram_chat_id,omitempty"`
	IsActive       bool         `json:"is_active"`
	CreatedAt      time.Time    `json:"created_at"`
	UpdatedAt      time.Time    `json:"updated_at"`
}

type Employee struct {
	ID           uuid.UUID    `json:"id"`
	Phone        string       `json:"phone"`
	PasswordHash string       `json:"-"`
	FullName     string       `json:"full_name"`
	Role         EmployeeRole `json:"role"`
	IsActive     bool         `json:"is_active"`
	CreatedAt    time.Time    `json:"created_at"`
	UpdatedAt    time.Time    `json:"updated_at"`
}

func NewEmployee(phone, passwordHash, fullName string, role EmployeeRole) *Employee {
	now := time.Now().UTC()
	if role == "" {
		role = EmployeeRoleAgent
	}
	return &Employee{
		ID:           uuid.New(),
		Phone:        phone,
		PasswordHash: passwordHash,
		FullName:     fullName,
		Role:         role,
		IsActive:     true,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

type Client struct {
	ID             uuid.UUID `json:"id"`
	Phone          string    `json:"phone"`
	FullName       string    `json:"full_name"`
	PasswordHash   *string   `json:"-"`
	TelegramChatID *int64    `json:"telegram_chat_id,omitempty"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func NewClient(phone, fullName string, passwordHash *string, telegramChatID *int64) *Client {
	now := time.Now().UTC()
	return &Client{
		ID:             uuid.New(),
		Phone:          phone,
		FullName:       fullName,
		PasswordHash:   passwordHash,
		TelegramChatID: telegramChatID,
		IsActive:       true,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
}

type AuthenticatedEmployee struct {
	ID       uuid.UUID    `json:"id"`
	Phone    string       `json:"phone"`
	FullName string       `json:"full_name"`
	Role     EmployeeRole `json:"role"`
	IsActive bool         `json:"is_active"`
}

func AuthenticatedEmployeeFromEntity(e *Employee) *AuthenticatedEmployee {
	return &AuthenticatedEmployee{
		ID:       e.ID,
		Phone:    e.Phone,
		FullName: e.FullName,
		Role:     e.Role,
		IsActive: e.IsActive,
	}
}

type AuthenticatedClient struct {
	ID             uuid.UUID `json:"id"`
	Phone          string    `json:"phone"`
	FullName       string    `json:"full_name"`
	IsActive       bool      `json:"is_active"`
	TelegramChatID *int64    `json:"telegram_chat_id,omitempty"`
}

func AuthenticatedClientFromEntity(c *Client) *AuthenticatedClient {
	return &AuthenticatedClient{
		ID:             c.ID,
		Phone:          c.Phone,
		FullName:       c.FullName,
		IsActive:       c.IsActive,
		TelegramChatID: c.TelegramChatID,
	}
}
