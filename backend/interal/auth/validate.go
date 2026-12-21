package auth

import (
	"net/mail"
	"strings"
	"unicode/utf8"
)

const (
	MinPasswordLength = 8
	MaxPasswordLength = 64
)

// normalizeEmail trims whitespace and converts the email to lowercase
func normalizeEmail(raw string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(raw))
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 {
		return "", &ValidationError{
			Field:   "email",
			Message: "invalid email format",
		}
	}
	return email, nil
}

func validateDisplayName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(name); n < 2 || n > 50 {
		return "", &ValidationError{
			Field:   "display_name",
			Message: "display name must be between 2 and 50 characters",
		}
	}
	return name, nil
}

func validatePassword(password string) error {
	if len(password) < MinPasswordLength || len(password) > MaxPasswordLength {
		return &ValidationError{
			Field:   "password",
			Message: "password must be between 8 and 64 characters",
		}
	}
	return nil
}