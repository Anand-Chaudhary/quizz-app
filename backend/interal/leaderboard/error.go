package leaderboard

import "errors"

var (
	ErrNotFound = errors.New("leaderboard or question not found")
	ErrForbidden = errors.New("leaderboard does not belong to you")
	ErrConflict = errors.New("leaderboard or question already exists")
	ErrUnauthorized = errors.New("unauthorized access to leaderboard or question")
	ErrBadID = errors.New("invalid leaderboard or question ID")
	ErrInvalid = errors.New("invalid request data")
)