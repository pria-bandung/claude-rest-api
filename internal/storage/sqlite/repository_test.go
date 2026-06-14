package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/pria-bandung/claude-rest-api/internal/user"
)

// newTestRepo opens a fresh migrated SQLite database in a temp file.
func newTestRepo(t *testing.T) *Repository {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := Migrate(db); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return NewRepository(db)
}

func sampleUser(username string) *user.User {
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	return &user.User{
		Username:          username,
		Description:       "hi",
		AvatarURL:         "https://example.com/a.png",
		CreatedAt:         now,
		UpdatedAt:         now,
		UsernameChangedAt: now,
	}
}

func TestRepository_CreateAssignsID(t *testing.T) {
	repo := newTestRepo(t)
	u := sampleUser("alice")
	if err := repo.Create(context.Background(), u); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if u.ID == 0 {
		t.Errorf("expected a server-assigned id, got 0")
	}
}

func TestRepository_GetByID_RoundTrip(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	u := sampleUser("alice")
	if err := repo.Create(ctx, u); err != nil {
		t.Fatalf("Create: %v", err)
	}

	got, err := repo.GetByID(ctx, u.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.ID != u.ID || got.Username != "alice" || got.Description != "hi" ||
		got.AvatarURL != "https://example.com/a.png" {
		t.Errorf("got %+v, mismatch with stored user", got)
	}
	if !got.CreatedAt.Equal(u.CreatedAt) || !got.UpdatedAt.Equal(u.UpdatedAt) ||
		!got.UsernameChangedAt.Equal(u.UsernameChangedAt) {
		t.Errorf("timestamps not round-tripped: got %+v", got)
	}
	if got.DeletedAt != nil {
		t.Errorf("DeletedAt = %v, want nil", got.DeletedAt)
	}
}

func TestRepository_GetByID_NotFound(t *testing.T) {
	repo := newTestRepo(t)
	_, err := repo.GetByID(context.Background(), 999)
	if !errors.Is(err, user.ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}
}

func TestRepository_GetByID_ExcludesSoftDeleted(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	u := sampleUser("alice")
	if err := repo.Create(ctx, u); err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Soft-delete the row directly (the Delete path arrives in a later slice).
	if _, err := repo.db.ExecContext(ctx,
		`UPDATE users SET deleted_at = ? WHERE id = ?`,
		time.Now().UTC().Format(timeFormat), u.ID); err != nil {
		t.Fatalf("mark deleted: %v", err)
	}

	_, err := repo.GetByID(ctx, u.ID)
	if !errors.Is(err, user.ErrUserNotFound) {
		t.Errorf("expected soft-deleted user to be excluded (ErrUserNotFound), got %v", err)
	}
}

func TestRepository_DuplicateActiveUsername(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	if err := repo.Create(ctx, sampleUser("alice")); err != nil {
		t.Fatalf("first Create: %v", err)
	}
	err := repo.Create(ctx, sampleUser("alice"))
	if !errors.Is(err, user.ErrUsernameTaken) {
		t.Errorf("expected ErrUsernameTaken on duplicate, got %v", err)
	}
}
