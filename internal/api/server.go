package api

import (
	"log/slog"
	"net/http"

	"github.com/pria-bandung/claude-rest-api/internal/user"
)

// New builds the HTTP handler for the API, wiring routes and middleware.
// net/http is confined to this package, so swapping the router later touches
// only the transport layer.
func New(svc *user.Service, logger *slog.Logger) http.Handler {
	h := &handlers{svc: svc}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /users", h.register)
	mux.HandleFunc("GET /users", h.list)
	mux.HandleFunc("GET /users/{id}", h.getByID)
	mux.HandleFunc("PUT /users/{id}", h.update)
	mux.HandleFunc("DELETE /users/{id}", h.delete)

	return chain(mux,
		recoverMiddleware(logger),
		requestIDMiddleware,
		loggingMiddleware(logger),
	)
}
