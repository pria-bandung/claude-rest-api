package user

import (
	"context"
	"errors"
	"time"
)

// User is the domain entity. Timestamps are server-controlled.
type User struct {
	ID                int64
	Username          string
	Description       string
	AvatarURL         string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	UsernameChangedAt time.Time
	DeletedAt         *time.Time
}

// Clock returns the current time. Injected so time-dependent logic is testable.
type Clock func() time.Time

// ErrUsernameTaken is returned when a username is already held by an active user.
var ErrUsernameTaken = errors.New("username already taken")

// ErrUserNotFound is returned when no active user matches the lookup.
var ErrUserNotFound = errors.New("user not found")

// usernameChangeCooldown is the minimum interval between username changes.
const usernameChangeCooldown = 24 * time.Hour

// UsernameChangeTooSoonError is returned when a username change is attempted
// before the cooldown has elapsed. RetryAt is when the next change is allowed.
type UsernameChangeTooSoonError struct {
	RetryAt time.Time
}

func (e *UsernameChangeTooSoonError) Error() string {
	return "username can next be changed at " + e.RetryAt.Format(time.RFC3339)
}

// Repository persists users. It grows across slices.
type Repository interface {
	Create(ctx context.Context, u *User) error
	GetByID(ctx context.Context, id int64) (*User, error)
	// List returns up to limit active users with id > afterID, ascending by id.
	List(ctx context.Context, afterID int64, limit int) ([]*User, error)
	// Update persists changes to an existing active user. It returns
	// ErrUserNotFound if no active user matches, or ErrUsernameTaken on a
	// username collision with another active user.
	Update(ctx context.Context, u *User) error
	// Delete soft-deletes an active user by setting its deletion timestamp. It
	// returns ErrUserNotFound if no active user matches.
	Delete(ctx context.Context, id int64, deletedAt time.Time) error
}

// ListPage is a single keyset page of users.
type ListPage struct {
	Users   []*User
	HasMore bool
}

// RegisterInput is the input for registering a new user.
type RegisterInput struct {
	Username    string
	Description string
	AvatarURL   string
}

// UpdateInput is the full-replace input for updating a user.
type UpdateInput struct {
	Username    string
	Description string
	AvatarURL   string
}

// Service holds the business rules for users.
type Service struct {
	repo  Repository
	clock Clock
}

// NewService constructs a Service.
func NewService(repo Repository, clock Clock) *Service {
	return &Service{repo: repo, clock: clock}
}

// Register creates a new user with server-controlled timestamps.
func (s *Service) Register(ctx context.Context, in RegisterInput) (*User, error) {
	p, err := validateProfile(in.Username, in.Description, in.AvatarURL)
	if err != nil {
		return nil, err
	}
	now := s.clock().UTC()
	u := &User{
		Username:          p.username,
		Description:       p.description,
		AvatarURL:         p.avatarURL,
		CreatedAt:         now,
		UpdatedAt:         now,
		UsernameChangedAt: now,
	}
	if err := s.repo.Create(ctx, u); err != nil {
		return nil, err
	}
	return u, nil
}

// GetByID returns the active user with the given id, or ErrUserNotFound.
func (s *Service) GetByID(ctx context.Context, id int64) (*User, error) {
	return s.repo.GetByID(ctx, id)
}

// Update applies a full-replace update to an existing active user. id,
// created_at and username_changed_at are preserved; updated_at is bumped.
func (s *Service) Update(ctx context.Context, id int64, in UpdateInput) (*User, error) {
	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	p, err := validateProfile(in.Username, in.Description, in.AvatarURL)
	if err != nil {
		return nil, err
	}

	now := s.clock().UTC()

	// The cooldown applies only when the username actually changes. A blocked
	// change fails the whole update — no other field is applied.
	if p.username != existing.Username {
		if retryAt := existing.UsernameChangedAt.Add(usernameChangeCooldown); now.Before(retryAt) {
			return nil, &UsernameChangeTooSoonError{RetryAt: retryAt}
		}
		existing.UsernameChangedAt = now
	}

	existing.Username = p.username
	existing.Description = p.description
	existing.AvatarURL = p.avatarURL
	existing.UpdatedAt = now

	if err := s.repo.Update(ctx, existing); err != nil {
		return nil, err
	}
	return existing, nil
}

// Delete soft-deletes an active user. It returns ErrUserNotFound if the user
// does not exist or was already deleted.
func (s *Service) Delete(ctx context.Context, id int64) error {
	return s.repo.Delete(ctx, id, s.clock().UTC())
}

// List returns a keyset page of active users with id > afterID. It fetches one
// extra row to determine whether further pages exist, then trims to limit.
func (s *Service) List(ctx context.Context, afterID int64, limit int) (*ListPage, error) {
	rows, err := s.repo.List(ctx, afterID, limit+1)
	if err != nil {
		return nil, err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return &ListPage{Users: rows, HasMore: hasMore}, nil
}
