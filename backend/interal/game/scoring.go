package game

import (
	"crypto/rand"
	"time"
)

const (
	basePoints = 500
	speedBonus = 500
)

func Score(correct bool, elapsed, limit time.Duration) int {
	if !correct || limit <= 0 {
		return 0
	}

	if elapsed < 0 {
		elapsed = 0
	}

	if elapsed > limit {
		elapsed = limit
	}

	remaining := limit - elapsed
	return basePoints + int(int64(speedBonus)*int64(remaining)/int64(limit))
}

const codeAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
const codeLength = 6

func NewJoinCode() (string, error) {
	b := make([]byte, codeLength)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}

	for i := range b {
		b[i] = codeAlphabet[int(b[i])%len(codeAlphabet)]
	}
	return string(b), nil
}
