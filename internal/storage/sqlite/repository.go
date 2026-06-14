package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/pria-bandung/claude-rest-api/internal/user"

	sqlitelib "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const timeFormat = time.RFC3339Nano

// Repository is a SQLite-backed user.Repository.
type Repository struct {
	db *sql.DB
}

// NewRepository constructs a Repository.
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// Create inserts a new user and assigns its server-generated id. A duplicate
// active username is translated into user.ErrUsernameTaken.
func (r *Repository) Create(ctx context.Context, u *user.User) error {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO users (username, description, avatar_url, created_at, updated_at, username_changed_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		u.Username,
		u.Description,
		u.AvatarURL,
		u.CreatedAt.UTC().Format(timeFormat),
		u.UpdatedAt.UTC().Format(timeFormat),
		u.UsernameChangedAt.UTC().Format(timeFormat),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return user.ErrUsernameTaken
		}
		return err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return err
	}
	u.ID = id
	return nil
}

// GetByID returns the active (non-deleted) user with the given id, or
// user.ErrUserNotFound.
func (r *Repository) GetByID(ctx context.Context, id int64) (*user.User, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, username, description, avatar_url, created_at, updated_at, username_changed_at, deleted_at
		 FROM users
		 WHERE id = ? AND deleted_at IS NULL`, id)
	u, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, user.ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}

// Update persists changes to an existing active user. It returns
// user.ErrUserNotFound when no active row matches, and user.ErrUsernameTaken on
// a username collision with another active user.
func (r *Repository) Update(ctx context.Context, u *user.User) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE users
		 SET username = ?, description = ?, avatar_url = ?, updated_at = ?, username_changed_at = ?
		 WHERE id = ? AND deleted_at IS NULL`,
		u.Username,
		u.Description,
		u.AvatarURL,
		u.UpdatedAt.UTC().Format(timeFormat),
		u.UsernameChangedAt.UTC().Format(timeFormat),
		u.ID,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return user.ErrUsernameTaken
		}
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return user.ErrUserNotFound
	}
	return nil
}

// Delete soft-deletes an active user by setting deleted_at. It returns
// user.ErrUserNotFound when no active row matches.
func (r *Repository) Delete(ctx context.Context, id int64, deletedAt time.Time) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE users SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL`,
		deletedAt.UTC().Format(timeFormat), id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return user.ErrUserNotFound
	}
	return nil
}

// List returns up to limit active users with id > afterID, ascending by id.
func (r *Repository) List(ctx context.Context, afterID int64, limit int) ([]*user.User, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, username, description, avatar_url, created_at, updated_at, username_changed_at, deleted_at
		 FROM users
		 WHERE deleted_at IS NULL AND id > ?
		 ORDER BY id ASC
		 LIMIT ?`, afterID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []*user.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// rowScanner is satisfied by *sql.Row and *sql.Rows.
type rowScanner interface {
	Scan(dest ...any) error
}

func scanUser(row rowScanner) (*user.User, error) {
	var (
		u         user.User
		created   string
		updated   string
		usernameC string
		deleted   sql.NullString
	)
	if err := row.Scan(&u.ID, &u.Username, &u.Description, &u.AvatarURL,
		&created, &updated, &usernameC, &deleted); err != nil {
		return nil, err
	}

	var err error
	if u.CreatedAt, err = parseTime(created); err != nil {
		return nil, err
	}
	if u.UpdatedAt, err = parseTime(updated); err != nil {
		return nil, err
	}
	if u.UsernameChangedAt, err = parseTime(usernameC); err != nil {
		return nil, err
	}
	if deleted.Valid {
		t, err := parseTime(deleted.String)
		if err != nil {
			return nil, err
		}
		u.DeletedAt = &t
	}
	return &u, nil
}

func parseTime(s string) (time.Time, error) {
	return time.Parse(timeFormat, s)
}

func isUniqueViolation(err error) bool {
	var serr *sqlitelib.Error
	if errors.As(err, &serr) {
		code := serr.Code()
		return code == sqlite3.SQLITE_CONSTRAINT_UNIQUE || code == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY
	}
	return false
}
