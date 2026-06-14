package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pria-bandung/claude-rest-api/internal/user"
)

// errorBody is the structured error envelope returned for all failures.
type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string, fields map[string]string) {
	writeJSON(w, status, errorBody{Error: errorDetail{Code: code, Message: message, Fields: fields}})
}

// writeDomainError maps a domain error to the appropriate HTTP status and
// structured error body. This is the single place handlers funnel errors
// through, keeping them thin.
func writeDomainError(w http.ResponseWriter, err error) {
	var ve *user.ValidationError
	var tooSoon *user.UsernameChangeTooSoonError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusUnprocessableEntity, "validation_failed", "request validation failed", ve.Fields)
	case errors.As(err, &tooSoon):
		w.Header().Set("Retry-After", tooSoon.RetryAt.UTC().Format(http.TimeFormat))
		writeError(w, http.StatusTooManyRequests, "username_change_rate_limited",
			"username can only be changed once every 24 hours", nil)
	case errors.Is(err, user.ErrUsernameTaken):
		writeError(w, http.StatusConflict, "username_taken", "username already taken", nil)
	case errors.Is(err, user.ErrUserNotFound):
		writeError(w, http.StatusNotFound, "user_not_found", "user not found", nil)
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "an unexpected error occurred", nil)
	}
}
