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

func TestRepository_List_KeysetAndExclusion(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	for _, name := range []string{"u1", "u2", "u3", "u4", "u5"} {
		if err := repo.Create(ctx, sampleUser(name)); err != nil {
			t.Fatalf("Create %s: %v", name, err)
		}
	}
	// Soft-delete id=2 so it must be skipped.
	if _, err := repo.db.ExecContext(ctx,
		`UPDATE users SET deleted_at = ? WHERE id = ?`,
		time.Now().UTC().Format(timeFormat), int64(2)); err != nil {
		t.Fatalf("mark deleted: %v", err)
	}

	first, err := repo.List(ctx, 0, 3)
	if err != nil {
		t.Fatalf("List page1: %v", err)
	}
	if got := repoIDs(first); !equalIDs(got, []int64{1, 3, 4}) {
		t.Errorf("page1 ids = %v, want [1 3 4] (id 2 soft-deleted, ascending)", got)
	}

	second, err := repo.List(ctx, 4, 3)
	if err != nil {
		t.Fatalf("List page2: %v", err)
	}
	if got := repoIDs(second); !equalIDs(got, []int64{5}) {
		t.Errorf("page2 ids = %v, want [5]", got)
	}
}

func repoIDs(users []*user.User) []int64 {
	ids := make([]int64, len(users))
	for i, u := range users {
		ids[i] = u.ID
	}
	return ids
}

func equalIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestRepository_Update_Persists(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	u := sampleUser("alice")
	if err := repo.Create(ctx, u); err != nil {
		t.Fatalf("Create: %v", err)
	}

	u.Username = "alice2"
	u.Description = "changed"
	u.UpdatedAt = u.UpdatedAt.Add(time.Hour)
	if err := repo.Update(ctx, u); err != nil {
		t.Fatalf("Update: %v", err)
	}

	got, err := repo.GetByID(ctx, u.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.Username != "alice2" || got.Description != "changed" {
		t.Errorf("not persisted: %+v", got)
	}
	if !got.UpdatedAt.Equal(u.UpdatedAt) {
		t.Errorf("UpdatedAt = %v, want %v", got.UpdatedAt, u.UpdatedAt)
	}
}

func TestRepository_Update_NotFound(t *testing.T) {
	repo := newTestRepo(t)
	ghost := sampleUser("ghost")
	ghost.ID = 999
	if err := repo.Update(context.Background(), ghost); !errors.Is(err, user.ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound, got %v", err)
	}
}

func TestRepository_Update_SoftDeletedIsNotFound(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	u := sampleUser("alice")
	if err := repo.Create(ctx, u); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := repo.db.ExecContext(ctx,
		`UPDATE users SET deleted_at = ? WHERE id = ?`,
		time.Now().UTC().Format(timeFormat), u.ID); err != nil {
		t.Fatalf("mark deleted: %v", err)
	}
	u.Description = "should not apply"
	if err := repo.Update(ctx, u); !errors.Is(err, user.ErrUserNotFound) {
		t.Errorf("expected ErrUserNotFound for soft-deleted, got %v", err)
	}
}

func TestRepository_Update_UsernameTaken(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	if err := repo.Create(ctx, sampleUser("alice")); err != nil {
		t.Fatalf("create alice: %v", err)
	}
	bob := sampleUser("bob")
	if err := repo.Create(ctx, bob); err != nil {
		t.Fatalf("create bob: %v", err)
	}

	bob.Username = "alice"
	if err := repo.Update(ctx, bob); !errors.Is(err, user.ErrUsernameTaken) {
		t.Errorf("expected ErrUsernameTaken, got %v", err)
	}
}

func TestRepository_Delete_SoftDeletesAndExcludes(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	u := sampleUser("alice")
	if err := repo.Create(ctx, u); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := repo.Delete(ctx, u.ID, time.Now().UTC()); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// Excluded from reads.
	if _, err := repo.GetByID(ctx, u.ID); !errors.Is(err, user.ErrUserNotFound) {
		t.Errorf("GetByID after delete = %v, want ErrUserNotFound", err)
	}
	// Row physically remains with deleted_at set.
	var count int
	if err := repo.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM users WHERE id = ? AND deleted_at IS NOT NULL`, u.ID).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Errorf("expected the soft-deleted row to remain, count = %d", count)
	}
}

func TestRepository_Delete_NotFoundAndAlreadyDeleted(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	if err := repo.Delete(ctx, 999, time.Now().UTC()); !errors.Is(err, user.ErrUserNotFound) {
		t.Errorf("delete missing = %v, want ErrUserNotFound", err)
	}

	u := sampleUser("alice")
	if err := repo.Create(ctx, u); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := repo.Delete(ctx, u.ID, time.Now().UTC()); err != nil {
		t.Fatalf("first Delete: %v", err)
	}
	if err := repo.Delete(ctx, u.ID, time.Now().UTC()); !errors.Is(err, user.ErrUserNotFound) {
		t.Errorf("second Delete = %v, want ErrUserNotFound", err)
	}
}

func TestRepository_Delete_FreesUsernameForReuse(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	first := sampleUser("alice")
	if err := repo.Create(ctx, first); err != nil {
		t.Fatalf("create first: %v", err)
	}
	if err := repo.Delete(ctx, first.ID, time.Now().UTC()); err != nil {
		t.Fatalf("delete first: %v", err)
	}

	// Reusing the freed username must succeed (partial unique index on active rows).
	second := sampleUser("alice")
	if err := repo.Create(ctx, second); err != nil {
		t.Errorf("expected to reuse freed username, got %v", err)
	}
	if second.ID == first.ID {
		t.Errorf("expected a new id for the reused username")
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
