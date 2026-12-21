package auth

import (
	"context"
	"errors"
	"time"
)

type Service struct {
	store  Store
	tokens *TokenManager
}

func NewService(store Store, tokens *TokenManager) *Service {
	return &Service{
		store:  store,
		tokens: tokens,
	}
}

func (s *Service) Register(ctx context.Context, req RegisterRequest) (AuthResult, error) {
	email, err := normalizeEmail(req.Email)
	if err != nil {
		return AuthResult{}, err
	}
	name, err := validateDisplayName(req.DisplayName)
	if err != nil {
		return AuthResult{}, err
	}

	if err := validatePassword(req.Password); err != nil {
		return AuthResult{}, err
	}

	hash, err := HashPassword(req.Password)
	if err != nil {
		return AuthResult{}, err
	}
	user, err := s.store.CreateUser(ctx, email, name, hash)
	if err != nil {
		return AuthResult{}, err
	}
	return s.issue(ctx, user)
}

func (s *Service) Login(ctx context.Context, req LoginRequest) (AuthResult, error) {
	email, err := normalizeEmail(req.Email)

	user, err := s.store.GetUserByEmail(ctx, email)
	if errors.Is(err, ErrNotFound) {
		CheckPassword(dummyHash(), req.Password)
		return AuthResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return AuthResult{}, err
	}
	if err := CheckPassword(user.PasswordHash, req.Password); err != nil {
		return AuthResult{}, ErrInvalidCredentials
	}
	return s.issue(ctx, user)
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (AuthResult, error) {
	if refreshToken == "" {
		return AuthResult{}, ErrInvalidCredentials
	}

	userID, err := s.store.ConsumeRefreshToken(ctx, HashRefreshToken(refreshToken))
	if err != nil {
		return AuthResult{}, ErrInvalidCredentials
	}

	user, err := s.store.GetUserByID(ctx, userID)
	if errors.Is(err, ErrNotFound){
		return AuthResult{}, ErrInvalidToken
	}
	if err != nil {
		return AuthResult{}, err
	}
	return s.issue(ctx, user)
}

func (s *Service) LogOut(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}
	return s.store.RevokeRefreshTokens(ctx, HashRefreshToken(refreshToken))
}

func (s *Service) Me(ctx context.Context, userID string) (User, error) {
	return s.store.GetUserByID(ctx, userID)
}

func (s *Service) issue(ctx context.Context, user User) (AuthResult, error) {
	access, err := s.tokens.NewAccessToken(user)
	if err != nil {
		return AuthResult{}, err
	}

	plain, hash, err := NewRefreshToken()
	if err != nil {
		return AuthResult{}, err
	}
	expiresAt := time.Now().Add(s.tokens.refreshTTL)
	if err := s.store.SaveRefreshToken(ctx, user.ID, hash, expiresAt.Unix()); err != nil {
		return AuthResult{}, err
	}

	return AuthResult{
		User: user,
		Tokens: TokenPair{
			AccessToken:  access,
			RefreshToken: plain,
			ExpiresIn:    int64(s.tokens.accessTTL.Seconds()),
		},
	}, nil
}
