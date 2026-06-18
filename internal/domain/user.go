package domain

import "time"

// UserFromAccess - данные пользователя, извлечённые из access-токена
type UserFromAccess struct {
	ID int64
}

type User struct {
	ID           int64
	Email        string
	PasswordHash string
	Name         string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// AuthTokens - результат успешной аутентификации
type AuthTokens struct {
	AccessToken string
	TokenType   string
	ExpiresIn   int
	User        User
}

// RegisterInput  входные данные регистрации
type RegisterInput struct {
	Email    string
	Password string
	Name     string
}

// LoginInput входные данные входа
type LoginInput struct {
	Email    string
	Password string
}
