package game

import (
	"os"
	"strings"
)

type Settings struct {
	Addr           string
	QuizServiceURL string
	RabbitURL      string
	RedisURL       string
	AllowedOrigins []string
}

func LoadSettings() Settings {
	return Settings{
		Addr:           getenv("GAME_ADDR", ":5002"),
		QuizServiceURL: getenv("QUIZ_SERVICE_URL", "http://localhost:5001"),
		RabbitURL:      getenv("RABBITMQ_URL", "amqp://quizzapp:quizzapp@localhost:5672/"),
		RedisURL:       getenv("REDIS_URL", "redis://localhost:6379/0"),
		AllowedOrigins: splitList(getenv("ALLOWED_ORIGINS", "http://localhost:3000,http://localhost:5173")),
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
