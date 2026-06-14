package api

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/pria-bandung/claude-rest-api/internal/user"
)

// handlers holds dependencies for the user endpoints.
type handlers struct {
	svc *user.Service
}

func (h *handlers) register(w http.ResponseWriter, r *http.Request) {
	var req profileRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON", nil)
		return
	}

	u, err := h.svc.Register(r.Context(), user.RegisterInput{
		Username:    req.Username,
		Description: req.Description,
		AvatarURL:   req.AvatarURL,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}

	w.Header().Set("Location", "/users/"+strconv.FormatInt(u.ID, 10))
	writeJSON(w, http.StatusCreated, toUserResponse(u))
}

func (h *handlers) list(w http.ResponseWriter, r *http.Request) {
	limit, err := parseLimit(r.URL.Query().Get("limit"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_limit", "limit must be an integer between 1 and 100", nil)
		return
	}
	afterID, err := decodeCursor(r.URL.Query().Get("cursor"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_cursor", "cursor is not a valid pagination token", nil)
		return
	}

	page, err := h.svc.List(r.Context(), afterID, limit)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	data := make([]userResponse, len(page.Users))
	for i, u := range page.Users {
		data[i] = toUserResponse(u)
	}
	resp := listUsersResponse{Data: data, HasMore: page.HasMore}
	if page.HasMore && len(page.Users) > 0 {
		cursor := encodeCursor(page.Users[len(page.Users)-1].ID)
		resp.NextCursor = &cursor
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *handlers) update(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeDomainError(w, user.ErrUserNotFound)
		return
	}

	var req profileRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON", nil)
		return
	}

	u, err := h.svc.Update(r.Context(), id, user.UpdateInput{
		Username:    req.Username,
		Description: req.Description,
		AvatarURL:   req.AvatarURL,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserResponse(u))
}

func (h *handlers) delete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeDomainError(w, user.ErrUserNotFound)
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		writeDomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) getByID(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		// A non-numeric id can never match a user.
		writeDomainError(w, user.ErrUserNotFound)
		return
	}

	u, err := h.svc.GetByID(r.Context(), id)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserResponse(u))
}
