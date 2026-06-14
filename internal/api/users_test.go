package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pria-bandung/claude-rest-api/internal/user"
)

// fakeRepo implements user.Repository for handler tests.
type fakeRepo struct {
	nextID int64
	taken  bool
	users  []*user.User
}

func (f *fakeRepo) Create(ctx context.Context, u *user.User) error {
	if f.taken {
		return user.ErrUsernameTaken
	}
	f.nextID++
	u.ID = f.nextID
	f.users = append(f.users, cloneUser(u))
	return nil
}

func (f *fakeRepo) GetByID(ctx context.Context, id int64) (*user.User, error) {
	for _, u := range f.users {
		if u.ID == id && u.DeletedAt == nil {
			return cloneUser(u), nil
		}
	}
	return nil, user.ErrUserNotFound
}

func cloneUser(u *user.User) *user.User {
	c := *u
	return &c
}

func newTestServer(repo user.Repository) http.Handler {
	clock := func() time.Time { return time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC) }
	svc := user.NewService(repo, clock)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(svc, logger)
}

func TestPostUsers_Created(t *testing.T) {
	srv := newTestServer(&fakeRepo{})
	body := `{"username":"alice","description":"hi","avatar_url":"https://e.com/a.png"}`
	req := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(body))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}
	if loc := rec.Header().Get("Location"); loc != "/users/1" {
		t.Errorf("Location = %q, want /users/1", loc)
	}
	var got struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if got.ID != 1 || got.Username != "alice" {
		t.Errorf("body = %+v, want id=1 username=alice", got)
	}
}

func TestPostUsers_MalformedJSON(t *testing.T) {
	srv := newTestServer(&fakeRepo{})
	req := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader("{not json"))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestPostUsers_ValidationError(t *testing.T) {
	srv := newTestServer(&fakeRepo{})
	body := `{"username":"a!"}`
	req := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(body))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		Error struct {
			Code   string            `json:"code"`
			Fields map[string]string `json:"fields"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if env.Error.Code != "validation_failed" {
		t.Errorf("code = %q, want validation_failed", env.Error.Code)
	}
	if _, ok := env.Error.Fields["username"]; !ok {
		t.Errorf("expected username in fields, got %v", env.Error.Fields)
	}
}

func TestGetUser_Found(t *testing.T) {
	repo := &fakeRepo{}
	srv := newTestServer(repo)
	// Register a user via the API so it exists in the repo.
	post := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(`{"username":"alice"}`))
	srv.ServeHTTP(httptest.NewRecorder(), post)

	req := httptest.NewRequest(http.MethodGet, "/users/1", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var got struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.ID != 1 || got.Username != "alice" {
		t.Errorf("got %+v, want id=1 username=alice", got)
	}
}

func TestGetUser_NotFound(t *testing.T) {
	srv := newTestServer(&fakeRepo{})
	req := httptest.NewRequest(http.MethodGet, "/users/999", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
}

func TestPostUsers_Conflict(t *testing.T) {
	srv := newTestServer(&fakeRepo{taken: true})
	body := `{"username":"alice"}`
	req := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(body))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409; body=%s", rec.Code, rec.Body.String())
	}
}
