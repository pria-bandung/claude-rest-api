package user

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// ValidationError reports one or more invalid fields. Fields maps a field name
// to a human-readable message.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("validation failed: %v", e.Fields)
}

// profile holds the normalized, validated editable user fields.
type profile struct {
	username    string
	description string
	avatarURL   string
}

// validateProfile validates the editable user fields, collecting all errors at
// once. It returns a *ValidationError or nil, plus the normalized (trimmed)
// values to store.
func validateProfile(username, description, avatarURL string) (profile, error) {
	fields := map[string]string{}

	username = strings.TrimSpace(username)
	switch {
	case username == "":
		fields["username"] = "username is required"
	case len(username) < 3 || len(username) > 30:
		fields["username"] = "username must be between 3 and 30 characters"
	case !usernamePattern.MatchString(username):
		fields["username"] = "username may only contain letters, digits, underscores, and hyphens"
	}

	if len(description) > 500 {
		fields["description"] = "description must be at most 500 characters"
	}

	if avatarURL != "" && !isValidHTTPURL(avatarURL) {
		fields["avatar_url"] = "avatar_url must be a valid http(s) URL"
	}

	if len(fields) > 0 {
		return profile{}, &ValidationError{Fields: fields}
	}
	return profile{username: username, description: description, avatarURL: avatarURL}, nil
}

func isValidHTTPURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return u.Host != ""
}
