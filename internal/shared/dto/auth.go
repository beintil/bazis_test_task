package dto

import (
	"bazis_test_task/internal/domain"
	"bazis_test_task/models"

	"github.com/go-openapi/strfmt"
)

func ToUserModel(u *domain.User) *models.User {
	return &models.User{
		ID:        u.ID,
		Email:     u.Email,
		Name:      u.Name,
		CreatedAt: strfmt.DateTime(u.CreatedAt),
	}
}

func ToAuthResponse(t *domain.AuthTokens) *models.AuthResponse {
	return &models.AuthResponse{
		AccessToken: t.AccessToken,
		TokenType:   t.TokenType,
		ExpiresIn:   int64(t.ExpiresIn),
		User:        ToUserModel(&t.User),
	}
}
