package auth

import "github.com/Lama189/viridi-sfa-app/backend/internal/domain"

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
}

type EmployeeWithTokens struct {
	Employee *domain.Employee
	Tokens   TokenPair
}

type ClientWithTokens struct {
	Client *domain.Client
	Tokens TokenPair
}

type CreateEmployeeDTO struct {
	Phone    string
	Password string
	FullName string
	Role     domain.EmployeeRole
}

type UpdateEmployeeDTO struct {
	Phone    *string
	Password *string
	FullName *string
	Role     *domain.EmployeeRole
	IsActive *bool
}

type CreateClientDTO struct {
	Phone          string
	FullName       string
	Password       *string
	TelegramChatID *int64
}

type UpdateClientDTO struct {
	Phone          *string
	FullName       *string
	Password       *string
	TelegramChatID *int64
	IsActive       *bool
}
