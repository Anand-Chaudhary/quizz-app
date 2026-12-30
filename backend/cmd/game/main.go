package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Anand-Chaudhary/quizz-app/interal/auth"
	"github.com/Anand-Chaudhary/quizz-app/interal/game"
	"github.com/Anand-Chaudhary/quizz-app/interal/platform/config"
	"github.com/Anand-Chaudhary/quizz-app/interal/platform/httpx"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load config", "err", err)
		os.Exit(1)
	}

	set := game.LoadSettings()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := newPool(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to create database pool", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	store := game.NewPostgresStore(pool)

	publisher := newPublisher(set.RabbitURL, cfg.Env, logger)
	defer publisher.Close()
	board := newScoreBoard(set.RedisURL, cfg.Env, logger)

	hub := game.NewHub(game.RoomDeps{
		Store:      store,
		Publisher:  publisher,
		Scoreboard: board,
		Logger:     logger,
	})

	service := game.NewService(store, newQuizClient(set.QuizServiceURL, logger), hub)

	tokens := auth.NewTokenManager(cfg.JWTSecret, cfg.AccessTTL, cfg.RefreshTTL)
	verify := func(raw string) (string, error) {
		claims, err := tokens.ParseAccessToken(raw)
		if err != nil {
			return "", err
		}
		return claims.Subject, nil
	}

	handler := game.NewHandler(service, hub, board, verify, set.AllowedOrigins, logger)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		logger.Info("health check", "remote", r.RemoteAddr)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		pingCtx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		if err := store.Ping(pingCtx); err != nil {
			httpx.WriteError(w, http.StatusServiceUnavailable, "not_ready", "database unavailable")
			return
		}

		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	handler.Routes(mux)

	srv := &http.Server{
		Addr:              set.Addr,
		Handler:           httpx.Recover(logger, httpx.Logging(logger, mux)),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("game service listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "err", err)
			stop()
		}
	}()
	<-ctx.Done()
	logger.Info("shutting down gracefully")

	hub.Close()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown failed", "err", err)
		logger.Info("server stopped")
	}
}

func newPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}

	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

func newQuizClient(url string, logger *slog.Logger) game.QuizClient {
	if url == "sample" {
		logger.Warn("using the built-in sample quiz; set QUIZ_SERVICE_URL to use the quiz service")
		return game.SampleQuizClient{}
	}
	return game.NewHTTPQuizClient(url)
}

func newPublisher(url, env string, logger *slog.Logger) game.Publisher {
	if url == "" {
		return game.NoPublisher{}
	}
	p, err := game.NewRabbitPublisher(url)
	if err != nil {
		if env == "production" {
			logger.Error("failed to create rabbit publisher", "err", err)
			os.Exit(1)
		}
		logger.Warn("rabbitmq unavailable: game.finished events will NOT be published", "err", err)
		return game.NoPublisher{}
	}
	return p
}

func newScoreBoard(url, env string, logger *slog.Logger) game.Scoreboard {
	if url == "" {
		return game.NopScoreboard{}
	}
	sb, err := game.NewRedisScoreboard(nil, url)
	if err != nil {
		if env == "production" {
			logger.Error("failed to create redis scoreboard", "err", err)
			os.Exit(1)
		}
		logger.Warn("redis unavailable: scoreboard will NOT be available", "err", err)
		return game.NopScoreboard{}
	}
	return sb
}
