package domain

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	ID             uuid.UUID
	Phone          string
	FullName       string
	PasswordHash   *string
	Role           EmployeeRole
	TelegramChatID *int64
	IsActive       bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type Employee struct {
	ID           uuid.UUID
	Phone        string
	PasswordHash string
	FullName     string
	Role         EmployeeRole
	IsActive     bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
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
	ID             uuid.UUID
	Phone          string
	FullName       string
	PasswordHash   *string
	TelegramChatID *int64
	IsActive       bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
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
	ID       uuid.UUID
	Phone    string
	FullName string
	Role     EmployeeRole
	IsActive bool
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
	ID             uuid.UUID
	Phone          string
	FullName       string
	IsActive       bool
	TelegramChatID *int64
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
