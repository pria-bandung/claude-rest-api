package api

import (
	"time"

	"github.com/pria-bandung/claude-rest-api/internal/user"
)

// profileRequest is the editable-fields body shared by POST and PUT /users.
type profileRequest struct {
	Username    string `json:"username"`
	Description string `json:"description"`
	AvatarURL   string `json:"avatar_url"`
}

// userResponse is the public representation of a user. Internal fields
// (username_changed_at, deleted_at) are intentionally omitted.
type userResponse struct {
	ID          int64     `json:"id"`
	Username    string    `json:"username"`
	Description string    `json:"description"`
	AvatarURL   string    `json:"avatar_url"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// listUsersResponse is the GET /users envelope.
type listUsersResponse struct {
	Data       []userResponse `json:"data"`
	NextCursor *string        `json:"next_cursor"`
	HasMore    bool           `json:"has_more"`
}

func toUserResponse(u *user.User) userResponse {
	return userResponse{
		ID:          u.ID,
		Username:    u.Username,
		Description: u.Description,
		AvatarURL:   u.AvatarURL,
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
}
