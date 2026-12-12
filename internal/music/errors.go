package music

import "errors"

var (
	ErrNotFound       = errors.New("music provider: resource not found")
	ErrRateLimited    = errors.New("music provider: rate limited")
	ErrUnavailable    = errors.New("music provider: service unavailable")
	ErrInvalidRequest = errors.New("music provider: invalid request")
)
