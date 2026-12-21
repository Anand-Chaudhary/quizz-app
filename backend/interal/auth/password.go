package auth

import (
	"sync"

	"golang.org/x/crypto/bcrypt"
)

var bcryptCost = 12

func HashPassword(plain string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(plain), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func CheckPassword(hash, plain string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain))
}

var dummyHash = sync.OnceValue(func () string {
	hash, _ := HashPassword("dummy")
	return hash
})