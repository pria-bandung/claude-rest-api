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

func (f *fakeRepo) Update(ctx context.Context, u *User) error {
	var target *User
	for _, existing := range f.created {
		if existing.ID == u.ID && existing.DeletedAt == nil {
			target = existing
			continue
		}
		// Uniqueness among other active users.
		if existing.DeletedAt == nil && existing.Username == u.Username && existing.ID != u.ID {
			return ErrUsernameTaken
		}
	}
	if target == nil {
		return ErrUserNotFound
	}
	target.Username = u.Username
	target.Description = u.Description
	target.AvatarURL = u.AvatarURL
	target.UpdatedAt = u.UpdatedAt
	target.UsernameChangedAt = u.UsernameChangedAt
	return nil
}

func (f *fakeRepo) Delete(ctx context.Context, id int64, deletedAt time.Time) error {
	for _, u := range f.created {
		if u.ID == id && u.DeletedAt == nil {
			t := deletedAt
			u.DeletedAt = &t
			return nil
		}
	}
	return ErrUserNotFound
}

func (f *fakeRepo) List(ctx context.Context, afterID int64, limit int) ([]*User, error) {
	var out []*User
	for _, u := range f.created { // created is in ascending id order
		if u.DeletedAt != nil || u.ID <= afterID {
			continue
		}
		out = append(out, u)
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

// seed registers n users and returns them.
func seed(t *testing.T, svc *Service, n int) []*User {
	t.Helper()
	var users []*User
	for i := 0; i < n; i++ {
		u, err := svc.Register(context.Background(), RegisterInput{Username: usernameN(i)})
		if err != nil {
			t.Fatalf("seed register %d: %v", i, err)
		}
		users = append(users, u)
	}
	return users
}

func usernameN(i int) string {
	return "user_" + string(rune('a'+i))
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

func TestList_ShortPageHasNoMore(t *testing.T) {
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	svc := NewService(&fakeRepo{}, fixedClock(now))
	seed(t, svc, 3)

	page, err := svc.List(context.Background(), 0, 10)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(page.Users) != 3 {
		t.Errorf("len(Users) = %d, want 3", len(page.Users))
	}
	if page.HasMore {
		t.Errorf("HasMore = true, want false")
	}
}

func TestList_FullPageReportsMore(t *testing.T) {
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	svc := NewService(&fakeRepo{}, fixedClock(now))
	seed(t, svc, 5)

	page, err := svc.List(context.Background(), 0, 2)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(page.Users) != 2 {
		t.Errorf("len(Users) = %d, want 2 (limit)", len(page.Users))
	}
	if !page.HasMore {
		t.Errorf("HasMore = false, want true")
	}
	// First page should be the two lowest ids.
	if page.Users[0].ID != 1 || page.Users[1].ID != 2 {
		t.Errorf("ids = [%d,%d], want [1,2]", page.Users[0].ID, page.Users[1].ID)
	}
}

func TestList_AfterCursorSkipsEarlier(t *testing.T) {
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	svc := NewService(&fakeRepo{}, fixedClock(now))
	seed(t, svc, 5)

	page, err := svc.List(context.Background(), 2, 2) // after id=2
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(page.Users) != 2 || page.Users[0].ID != 3 || page.Users[1].ID != 4 {
		t.Errorf("got ids %v, want [3,4]", idsOf(page.Users))
	}
	if !page.HasMore {
		t.Errorf("HasMore = false, want true (id 5 remains)")
	}
}

func TestList_LastPageNoMore(t *testing.T) {
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	svc := NewService(&fakeRepo{}, fixedClock(now))
	seed(t, svc, 4)

	page, err := svc.List(context.Background(), 2, 2) // after id=2 -> ids 3,4, none left
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if page.HasMore {
		t.Errorf("HasMore = true, want false on last page")
	}
}

func idsOf(users []*User) []int64 {
	ids := make([]int64, len(users))
	for i, u := range users {
		ids[i] = u.ID
	}
	return ids
}

func TestUpdate_ReplacesFieldsAndBumpsUpdatedAt(t *testing.T) {
	t0 := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	t1 := t0.Add(48 * time.Hour)
	repo := &fakeRepo{}
	created, err := NewService(repo, fixedClock(t0)).Register(context.Background(), validInput())
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	updated, err := NewService(repo, fixedClock(t1)).Update(context.Background(), created.ID, UpdateInput{
		Username:    "alice2",
		Description: "changed",
		AvatarURL:   "https://e.com/new.png",
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.ID != created.ID {
		t.Errorf("ID changed: got %d want %d", updated.ID, created.ID)
	}
	if updated.Username != "alice2" || updated.Description != "changed" || updated.AvatarURL != "https://e.com/new.png" {
		t.Errorf("fields not replaced: %+v", updated)
	}
	if !updated.CreatedAt.Equal(t0) {
		t.Errorf("CreatedAt = %v, want preserved %v", updated.CreatedAt, t0)
	}
	if !updated.UpdatedAt.Equal(t1) {
		t.Errorf("UpdatedAt = %v, want bumped %v", updated.UpdatedAt, t1)
	}
}

func TestUpdate_NotFound(t *testing.T) {
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	svc := NewService(&fakeRepo{}, fixedClock(now))
	_, err := svc.Update(context.Background(), 999, UpdateInput{Username: "ghost"})
	if !errors.Is(err, ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}
}

func TestUpdate_InvalidFields(t *testing.T) {
	t0 := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	repo := &fakeRepo{}
	created, _ := NewService(repo, fixedClock(t0)).Register(context.Background(), validInput())

	_, err := NewService(repo, fixedClock(t0)).Update(context.Background(), created.ID, UpdateInput{Username: "a!"})
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected *ValidationError, got %v", err)
	}
	if _, ok := ve.Fields["username"]; !ok {
		t.Errorf("expected username field error, got %v", ve.Fields)
	}
}

func TestUpdate_UsernameTakenByAnotherActiveUser(t *testing.T) {
	t0 := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	repo := &fakeRepo{}
	svc := NewService(repo, fixedClock(t0))
	if _, err := svc.Register(context.Background(), RegisterInput{Username: "alice"}); err != nil {
		t.Fatalf("register alice: %v", err)
	}
	bob, err := svc.Register(context.Background(), RegisterInput{Username: "bob"})
	if err != nil {
		t.Fatalf("register bob: %v", err)
	}

	// Change after the cooldown window so the conflict (not the cooldown) is
	// what's exercised here.
	t1 := t0.Add(25 * time.Hour)
	_, err = NewService(repo, fixedClock(t1)).Update(context.Background(), bob.ID, UpdateInput{Username: "alice"})
	if !errors.Is(err, ErrUsernameTaken) {
		t.Errorf("expected ErrUsernameTaken, got %v", err)
	}
}

func TestUpdate_UsernameChangeBlockedWithinCooldown(t *testing.T) {
	t0 := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	repo := &fakeRepo{}
	created, err := NewService(repo, fixedClock(t0)).Register(context.Background(), RegisterInput{
		Username:    "alice",
		Description: "orig",
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	t1 := t0.Add(23 * time.Hour) // still within the 24h window
	_, err = NewService(repo, fixedClock(t1)).Update(context.Background(), created.ID, UpdateInput{
		Username:    "alice2",
		Description: "changed",
	})

	var tooSoon *UsernameChangeTooSoonError
	if !errors.As(err, &tooSoon) {
		t.Fatalf("expected *UsernameChangeTooSoonError, got %v", err)
	}
	if !tooSoon.RetryAt.Equal(t0.Add(24 * time.Hour)) {
		t.Errorf("RetryAt = %v, want %v", tooSoon.RetryAt, t0.Add(24*time.Hour))
	}

	// Atomic: nothing was applied — neither username nor description changed.
	after, err := NewService(repo, fixedClock(t1)).GetByID(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if after.Username != "alice" || after.Description != "orig" {
		t.Errorf("blocked update leaked changes: %+v", after)
	}
}

func TestUpdate_UsernameChangeAllowedAfterCooldown(t *testing.T) {
	t0 := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	repo := &fakeRepo{}
	created, _ := NewService(repo, fixedClock(t0)).Register(context.Background(), RegisterInput{Username: "alice"})

	t1 := t0.Add(25 * time.Hour)
	updated, err := NewService(repo, fixedClock(t1)).Update(context.Background(), created.ID, UpdateInput{Username: "alice2"})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Username != "alice2" {
		t.Errorf("Username = %q, want alice2", updated.Username)
	}
	if !updated.UsernameChangedAt.Equal(t1) {
		t.Errorf("UsernameChangedAt = %v, want reset to %v", updated.UsernameChangedAt, t1)
	}
}

func TestUpdate_SameUsernameNotSubjectToCooldown(t *testing.T) {
	t0 := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	repo := &fakeRepo{}
	created, _ := NewService(repo, fixedClock(t0)).Register(context.Background(), RegisterInput{
		Username:    "alice",
		Description: "orig",
	})

	t1 := t0.Add(1 * time.Hour) // well within cooldown
	updated, err := NewService(repo, fixedClock(t1)).Update(context.Background(), created.ID, UpdateInput{
		Username:    "alice", // unchanged
		Description: "changed",
	})
	if err != nil {
		t.Fatalf("expected same-username update to succeed, got %v", err)
	}
	if updated.Description != "changed" {
		t.Errorf("Description = %q, want changed", updated.Description)
	}
	// username_changed_at must NOT move when the username did not change.
	if !updated.UsernameChangedAt.Equal(t0) {
		t.Errorf("UsernameChangedAt = %v, want unchanged %v", updated.UsernameChangedAt, t0)
	}
}

func TestUpdate_UsernameChangeAllowedExactlyAtBoundary(t *testing.T) {
	t0 := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	repo := &fakeRepo{}
	created, _ := NewService(repo, fixedClock(t0)).Register(context.Background(), RegisterInput{Username: "alice"})

	t1 := t0.Add(usernameChangeCooldown) // exactly 24h later
	if _, err := NewService(repo, fixedClock(t1)).Update(context.Background(), created.ID, UpdateInput{Username: "alice2"}); err != nil {
		t.Errorf("expected change at exactly the boundary to be allowed, got %v", err)
	}
}

func TestDelete_ThenNotFound(t *testing.T) {
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	repo := &fakeRepo{}
	svc := NewService(repo, fixedClock(now))
	created, _ := svc.Register(context.Background(), validInput())

	if err := svc.Delete(context.Background(), created.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := svc.GetByID(context.Background(), created.ID); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("expected deleted user to be gone, got %v", err)
	}
}

func TestDelete_NotFound(t *testing.T) {
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	svc := NewService(&fakeRepo{}, fixedClock(now))
	if err := svc.Delete(context.Background(), 999); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}
}

func TestDelete_AlreadyDeleted(t *testing.T) {
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	repo := &fakeRepo{}
	svc := NewService(repo, fixedClock(now))
	created, _ := svc.Register(context.Background(), validInput())

	if err := svc.Delete(context.Background(), created.ID); err != nil {
		t.Fatalf("first Delete: %v", err)
	}
	if err := svc.Delete(context.Background(), created.ID); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound on second delete, got %v", err)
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
