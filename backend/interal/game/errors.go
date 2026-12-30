package game

import "errors"

var (
	ErrGameNotFound = errors.New("game not found")
	ErrCodeTaken = errors.New("code already taken")
	ErrQuizNotFound = errors.New("quiz not found")
	ErrQuizForbidden = errors.New("quiz is forbidden")
	ErrQuizUnavailable = errors.New("quiz is unavailable")
	ErrQuizInvalid = errors.New("quiz is invalid")
	ErrNotJoinable = errors.New("game is not joinable")
	ErrGameFull = errors.New("game is full")
	ErrRoomClosed = errors.New("room is closed")
)