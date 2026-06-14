package user

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// validationFields runs Register expecting a *ValidationError and returns its fields.
func validationFields(t *testing.T, in RegisterInput) map[string]string {
	t.Helper()
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	svc := NewService(&fakeRepo{}, fixedClock(now))
	_, err := svc.Register(context.Background(), in)
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected *ValidationError, got %v", err)
	}
	return ve.Fields
}

func validInput() RegisterInput {
	return RegisterInput{Username: "alice", Description: "hi", AvatarURL: "https://e.com/a.png"}
}

// fakeRepo is an in-memory Repository for fast service tests.
type fakeRepo struct {
	created  []*User
	nextID   int64
	takenErr bool // when true, Create reports the username as taken
}

func (f *fakeRepo) Create(ctx context.Context, u *User) error {
	if f.takenErr {
		return ErrUsernameTaken
	}
	f.nextID++
	u.ID = f.nextID
	f.created = append(f.created, u)
	return nil
}

func (f *fakeRepo) GetByID(ctx context.Context, id int64) (*User, error) {
	for _, u := range f.created {
		if u.ID == id && u.DeletedAt == nil {
			return u, nil
		}
	}
	return nil, ErrUserNotFound
}

// fixedClock returns a constant time for deterministic tests.
func fixedClock(t time.Time) Clock {
	return func() time.Time { return t }
}

func TestRegister_ValidInput(t *testing.T) {
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	repo := &fakeRepo{}
	svc := NewService(repo, fixedClock(now))

	got, err := svc.Register(context.Background(), RegisterInput{
		Username:    "alice",
		Description: "hello",
		AvatarURL:   "https://example.com/a.png",
	})
	if err != nil {
		t.Fatalf("Register returned error: %v", err)
	}

	if got.ID == 0 {
		t.Errorf("expected a server-assigned id, got 0")
	}
	if got.Username != "alice" {
		t.Errorf("Username = %q, want %q", got.Username, "alice")
	}
	if !got.CreatedAt.Equal(now) {
		t.Errorf("CreatedAt = %v, want %v", got.CreatedAt, now)
	}
	if !got.UpdatedAt.Equal(now) {
		t.Errorf("UpdatedAt = %v, want %v", got.UpdatedAt, now)
	}
	if !got.UsernameChangedAt.Equal(now) {
		t.Errorf("UsernameChangedAt = %v, want %v", got.UsernameChangedAt, now)
	}
}

func TestRegister_EmptyUsername(t *testing.T) {
	in := validInput()
	in.Username = "   "
	fields := validationFields(t, in)
	if _, ok := fields["username"]; !ok {
		t.Errorf("expected a validation error on username, got fields=%v", fields)
	}
}

func TestRegister_InvalidUsername(t *testing.T) {
	cases := map[string]string{
		"too short":      "ab",
		"too long":       strings.Repeat("a", 31),
		"space inside":   "al ice",
		"illegal symbol": "alice!",
	}
	for name, username := range cases {
		t.Run(name, func(t *testing.T) {
			in := validInput()
			in.Username = username
			fields := validationFields(t, in)
			if _, ok := fields["username"]; !ok {
				t.Errorf("expected a validation error on username for %q, got fields=%v", username, fields)
			}
		})
	}
}

func TestRegister_DescriptionTooLong(t *testing.T) {
	in := validInput()
	in.Description = strings.Repeat("x", 501)
	fields := validationFields(t, in)
	if _, ok := fields["description"]; !ok {
		t.Errorf("expected a validation error on description, got fields=%v", fields)
	}
}

func TestRegister_InvalidAvatarURL(t *testing.T) {
	for _, raw := range []string{"not-a-url", "ftp://e.com/a.png", "/relative/path"} {
		t.Run(raw, func(t *testing.T) {
			in := validInput()
			in.AvatarURL = raw
			fields := validationFields(t, in)
			if _, ok := fields["avatar_url"]; !ok {
				t.Errorf("expected a validation error on avatar_url for %q, got fields=%v", raw, fields)
			}
		})
	}
}

func TestRegister_OptionalFieldsMayBeEmpty(t *testing.T) {
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	svc := NewService(&fakeRepo{}, fixedClock(now))
	if _, err := svc.Register(context.Background(), RegisterInput{Username: "alice"}); err != nil {
		t.Errorf("expected empty description/avatar to be valid, got %v", err)
	}
}

func TestRegister_CollectsAllFieldErrors(t *testing.T) {
	fields := validationFields(t, RegisterInput{
		Username:    "a!",
		Description: strings.Repeat("x", 501),
		AvatarURL:   "not-a-url",
	})
	for _, key := range []string{"username", "description", "avatar_url"} {
		if _, ok := fields[key]; !ok {
			t.Errorf("expected error on %q, got fields=%v", key, fields)
		}
	}
}

func TestGetByID_Found(t *testing.T) {
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	repo := &fakeRepo{}
	svc := NewService(repo, fixedClock(now))
	created, err := svc.Register(context.Background(), validInput())
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	got, err := svc.GetByID(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.ID != created.ID || got.Username != "alice" {
		t.Errorf("got %+v, want id=%d username=alice", got, created.ID)
	}
}

func TestGetByID_NotFound(t *testing.T) {
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	svc := NewService(&fakeRepo{}, fixedClock(now))
	_, err := svc.GetByID(context.Background(), 999)
	if !errors.Is(err, ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}
}

func TestRegister_UsernameTaken(t *testing.T) {
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	svc := NewService(&fakeRepo{takenErr: true}, fixedClock(now))
	_, err := svc.Register(context.Background(), validInput())
	if !errors.Is(err, ErrUsernameTaken) {
		t.Errorf("expected ErrUsernameTaken, got %v", err)
	}
}

func TestRegister_ValidUsernameBoundaries(t *testing.T) {
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	for _, username := range []string{"abc", strings.Repeat("a", 30), "a_b-9"} {
		t.Run(username, func(t *testing.T) {
			svc := NewService(&fakeRepo{}, fixedClock(now))
			in := validInput()
			in.Username = username
			if _, err := svc.Register(context.Background(), in); err != nil {
				t.Errorf("expected %q to be valid, got %v", username, err)
			}
		})
	}
}
