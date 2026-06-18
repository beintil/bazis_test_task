package validator

import (
	"fmt"
	"strings"
	"unicode"

	govalidator "github.com/go-playground/validator/v10"
)

var emailValidator = govalidator.New()

// ValidateEmail проверяет формат email. Возвращает нормализованный email или ошибку
func ValidateEmail(email string) (string, error) {
	s := strings.TrimSpace(strings.ToLower(email))
	if s == "" {
		return "", fmt.Errorf("ValidateEmail: email is empty")
	}
	if err := emailValidator.Var(s, "required,email,max=255"); err != nil {
		return "", fmt.Errorf("ValidateEmail/Var: %w", err)
	}
	return s, nil
}

// ValidatePassword проверяет пароль-  не менее 6 символов, минимум одна заглавная буква и один спецсимвол
// Хотел сделать через регексп, но руки быстрее это написали (
func ValidatePassword(password string) error {
	if len(password) < 6 {
		return fmt.Errorf("ValidatePassword: password must be at least 6 characters")
	}
	var hasUpper, hasSpecial bool
	for _, r := range password {
		if unicode.IsUpper(r) {
			hasUpper = true
		}
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsSpace(r) {
			hasSpecial = true
		}
		if hasUpper && hasSpecial {
			return nil
		}
	}
	if !hasUpper {
		return fmt.Errorf("ValidatePassword: password must contain at least one uppercase letter")
	}
	return fmt.Errorf("ValidatePassword: password must contain at least one special character")
}
