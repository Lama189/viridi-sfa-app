package auth

import "github.com/Lama189/viridi-sfa-app/backend/internal/domain"

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
}

type EmployeeWithTokens struct {
	Employee *domain.Employee `json:"employee"`
	Tokens   TokenPair        `json:"tokens"`
}

type ClientWithTokens struct {
	Client *domain.Client `json:"client"`
	Tokens TokenPair      `json:"tokens"`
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

type CreateClientDTO struct {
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
