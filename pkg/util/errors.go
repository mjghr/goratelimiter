package util

import "errors"

var ErrRateLimited = errors.New("rate limit exceeded")
