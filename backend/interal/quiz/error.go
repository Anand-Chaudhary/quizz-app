package quiz

import "errors"

var (
	ErrNotFound = errors.New("quiz or question not found")
	ErrForbidden = errors.New("quiz does not belong to you")
	ErrConflict = errors.New("quiz or question already exists")
	ErrUnauthorized = errors.New("unauthorized access to quiz or question")
	ErrBadID = errors.New("invalid quiz or question ID")
	ErrInvalidRequest = errors.New("invalid request data")
)