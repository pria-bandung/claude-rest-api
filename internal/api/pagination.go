package api

import (
	"encoding/base64"
	"errors"
	"strconv"
)

const (
	defaultLimit = 20
	maxLimit     = 100
)

var (
	errBadCursor = errors.New("invalid cursor")
	errBadLimit  = errors.New("invalid limit")
)

// encodeCursor produces an opaque token from a user id.
func encodeCursor(id int64) string {
	return base64.StdEncoding.EncodeToString([]byte(strconv.FormatInt(id, 10)))
}

// decodeCursor reverses encodeCursor. An empty cursor means "from the start"
// (afterID = 0). A malformed cursor returns errBadCursor.
func decodeCursor(raw string) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	b, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return 0, errBadCursor
	}
	id, err := strconv.ParseInt(string(b), 10, 64)
	if err != nil || id < 0 {
		return 0, errBadCursor
	}
	return id, nil
}

// parseLimit reads and validates the limit query parameter. Empty defaults to
// defaultLimit; out-of-range or non-numeric values return errBadLimit.
func parseLimit(raw string) (int, error) {
	if raw == "" {
		return defaultLimit, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0, errBadLimit
	}
	if n < 1 || n > maxLimit {
		return 0, errBadLimit
	}
	return n, nil
}
