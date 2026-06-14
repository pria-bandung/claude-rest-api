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
	// Uniqueness applies only among active users (mirrors the partial index).
	for _, existing := range f.users {
		if existing.DeletedAt == nil && existing.Username == u.Username {
			return user.ErrUsernameTaken
		}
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

func (f *fakeRepo) Update(ctx context.Context, u *user.User) error {
	var target *user.User
	for _, existing := range f.users {
		if existing.ID == u.ID && existing.DeletedAt == nil {
			target = existing
			continue
		}
		if existing.DeletedAt == nil && existing.Username == u.Username && existing.ID != u.ID {
			return user.ErrUsernameTaken
		}
	}
	if target == nil {
		return user.ErrUserNotFound
	}
	target.Username = u.Username
	target.Description = u.Description
	target.AvatarURL = u.AvatarURL
	target.UpdatedAt = u.UpdatedAt
	target.UsernameChangedAt = u.UsernameChangedAt
	return nil
}

func (f *fakeRepo) Delete(ctx context.Context, id int64, deletedAt time.Time) error {
	for _, u := range f.users {
		if u.ID == id && u.DeletedAt == nil {
			t := deletedAt
			u.DeletedAt = &t
			return nil
		}
	}
	return user.ErrUserNotFound
}

func (f *fakeRepo) List(ctx context.Context, afterID int64, limit int) ([]*user.User, error) {
	var out []*user.User
	for _, u := range f.users { // insertion order == ascending id
		if u.DeletedAt != nil || u.ID <= afterID {
			continue
		}
		out = append(out, cloneUser(u))
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

func cloneUser(u *user.User) *user.User {
	c := *u
	return &c
}

// seedUsers registers n users through the API.
func seedUsers(t *testing.T, srv http.Handler, n int) {
	t.Helper()
	for i := 0; i < n; i++ {
		body := `{"username":"user_` + string(rune('a'+i)) + `"}`
		req := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(body))
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("seed %d: status %d body %s", i, rec.Code, rec.Body.String())
		}
	}
}

var baseTime = time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)

func newTestServer(repo user.Repository) http.Handler {
	return newTestServerClocked(repo, func() time.Time { return baseTime })
}

// testClock is an advanceable clock for time-dependent handler tests.
type testClock struct{ t time.Time }

func (c *testClock) now() time.Time { return c.t }
func (c *testClock) advance(d time.Duration) {
	c.t = c.t.Add(d)
}

func newTestServerClocked(repo user.Repository, clock func() time.Time) http.Handler {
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

// listResponse mirrors the GET /users envelope for decoding in tests.
type listResponse struct {
	Data []struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
	} `json:"data"`
	NextCursor *string `json:"next_cursor"`
	HasMore    bool    `json:"has_more"`
}

func doList(t *testing.T, srv http.Handler, query string) listResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/users"+query, nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list %q: status %d body %s", query, rec.Code, rec.Body.String())
	}
	var got listResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	return got
}

func TestListUsers_FirstPageEnvelope(t *testing.T) {
	srv := newTestServer(&fakeRepo{})
	seedUsers(t, srv, 3)

	got := doList(t, srv, "")
	if len(got.Data) != 3 {
		t.Errorf("len(data) = %d, want 3", len(got.Data))
	}
	if got.HasMore {
		t.Errorf("has_more = true, want false")
	}
	if got.NextCursor != nil {
		t.Errorf("next_cursor = %v, want null", *got.NextCursor)
	}
}

func TestListUsers_PagesViaCursor(t *testing.T) {
	srv := newTestServer(&fakeRepo{})
	seedUsers(t, srv, 5)

	page1 := doList(t, srv, "?limit=2")
	if len(page1.Data) != 2 || page1.Data[0].ID != 1 || page1.Data[1].ID != 2 {
		t.Fatalf("page1 ids unexpected: %+v", page1.Data)
	}
	if !page1.HasMore || page1.NextCursor == nil {
		t.Fatalf("page1 should have more with a cursor; got has_more=%v cursor=%v", page1.HasMore, page1.NextCursor)
	}

	page2 := doList(t, srv, "?limit=2&cursor="+*page1.NextCursor)
	if len(page2.Data) != 2 || page2.Data[0].ID != 3 || page2.Data[1].ID != 4 {
		t.Fatalf("page2 ids unexpected: %+v", page2.Data)
	}

	page3 := doList(t, srv, "?limit=2&cursor="+*page2.NextCursor)
	if len(page3.Data) != 1 || page3.Data[0].ID != 5 {
		t.Fatalf("page3 ids unexpected: %+v", page3.Data)
	}
	if page3.HasMore || page3.NextCursor != nil {
		t.Errorf("page3 should be last: has_more=%v cursor=%v", page3.HasMore, page3.NextCursor)
	}
}

func TestListUsers_BadCursor(t *testing.T) {
	srv := newTestServer(&fakeRepo{})
	// "!!!" is valid in a query string but not valid base64.
	req := httptest.NewRequest(http.MethodGet, "/users?cursor=!!!", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestListUsers_BadLimit(t *testing.T) {
	srv := newTestServer(&fakeRepo{})
	for _, q := range []string{"?limit=0", "?limit=abc", "?limit=101", "?limit=-1"} {
		req := httptest.NewRequest(http.MethodGet, "/users"+q, nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("limit %q: status = %d, want 400", q, rec.Code)
		}
	}
}

func doPut(t *testing.T, srv http.Handler, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, "/users/"+id, strings.NewReader(body))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func TestPutUser_Updated(t *testing.T) {
	clk := &testClock{t: baseTime}
	srv := newTestServerClocked(&fakeRepo{}, clk.now)
	seedUsers(t, srv, 1)        // user_a, id 1
	clk.advance(25 * time.Hour) // past the username cooldown

	rec := doPut(t, srv, "1", `{"username":"renamed","description":"new","avatar_url":"https://e.com/x.png"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var got struct {
		ID          int64  `json:"id"`
		Username    string `json:"username"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.ID != 1 || got.Username != "renamed" || got.Description != "new" {
		t.Errorf("got %+v, want id=1 username=renamed description=new", got)
	}
}

func TestPutUser_NotFound(t *testing.T) {
	srv := newTestServer(&fakeRepo{})
	rec := doPut(t, srv, "999", `{"username":"ghost"}`)
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404; body=%s", rec.Code, rec.Body.String())
	}
}

func TestPutUser_ValidationError(t *testing.T) {
	srv := newTestServer(&fakeRepo{})
	seedUsers(t, srv, 1)
	rec := doPut(t, srv, "1", `{"username":"a!"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422; body=%s", rec.Code, rec.Body.String())
	}
}

func TestPutUser_MalformedJSON(t *testing.T) {
	srv := newTestServer(&fakeRepo{})
	seedUsers(t, srv, 1)
	rec := doPut(t, srv, "1", `{bad`)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestPutUser_Conflict(t *testing.T) {
	clk := &testClock{t: baseTime}
	srv := newTestServerClocked(&fakeRepo{}, clk.now)
	seedUsers(t, srv, 2)        // user_a (id1), user_b (id2)
	clk.advance(25 * time.Hour) // past the cooldown so the conflict is what's tested
	rec := doPut(t, srv, "2", `{"username":"user_a"}`)
	if rec.Code != http.StatusConflict {
		t.Errorf("status = %d, want 409; body=%s", rec.Code, rec.Body.String())
	}
}

func TestPutUser_UsernameChangeRateLimited(t *testing.T) {
	srv := newTestServer(&fakeRepo{})
	seedUsers(t, srv, 1) // user_a created at the server's fixed clock time

	// Changing the username immediately (same instant) is within the 24h window.
	rec := doPut(t, srv, "1", `{"username":"renamed"}`)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429; body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Errorf("expected a Retry-After header on 429")
	}
	var env struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if env.Error.Code != "username_change_rate_limited" {
		t.Errorf("code = %q, want username_change_rate_limited", env.Error.Code)
	}
}

func TestPutUser_NonUsernameChangeNotRateLimited(t *testing.T) {
	srv := newTestServer(&fakeRepo{})
	seedUsers(t, srv, 1)
	// Keeping the same username while editing description must succeed.
	rec := doPut(t, srv, "1", `{"username":"user_a","description":"changed"}`)
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
}

func TestDeleteUser_NoContent(t *testing.T) {
	srv := newTestServer(&fakeRepo{})
	seedUsers(t, srv, 1)

	req := httptest.NewRequest(http.MethodDelete, "/users/1", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204; body=%s", rec.Code, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Errorf("expected empty body, got %q", rec.Body.String())
	}
	// Now gone from reads.
	get := httptest.NewRequest(http.MethodGet, "/users/1", nil)
	grec := httptest.NewRecorder()
	srv.ServeHTTP(grec, get)
	if grec.Code != http.StatusNotFound {
		t.Errorf("GET after delete = %d, want 404", grec.Code)
	}
}

func TestDeleteUser_NotFoundAndAlreadyDeleted(t *testing.T) {
	srv := newTestServer(&fakeRepo{})
	seedUsers(t, srv, 1)

	del := func() int {
		req := httptest.NewRequest(http.MethodDelete, "/users/1", nil)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := del(); code != http.StatusNoContent {
		t.Fatalf("first delete = %d, want 204", code)
	}
	if code := del(); code != http.StatusNotFound {
		t.Errorf("second delete = %d, want 404", code)
	}

	missing := httptest.NewRequest(http.MethodDelete, "/users/999", nil)
	mrec := httptest.NewRecorder()
	srv.ServeHTTP(mrec, missing)
	if mrec.Code != http.StatusNotFound {
		t.Errorf("delete missing = %d, want 404", mrec.Code)
	}
}

func TestDeleteUser_FreesUsernameAndExcludesFromList(t *testing.T) {
	srv := newTestServer(&fakeRepo{})
	seedUsers(t, srv, 1) // user_a, id 1

	// Re-registering before delete must conflict.
	pre := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(`{"username":"user_a"}`))
	prerec := httptest.NewRecorder()
	srv.ServeHTTP(prerec, pre)
	if prerec.Code != http.StatusConflict {
		t.Fatalf("pre-delete re-register = %d, want 409", prerec.Code)
	}

	// Delete, then the username is free again.
	del := httptest.NewRequest(http.MethodDelete, "/users/1", nil)
	srv.ServeHTTP(httptest.NewRecorder(), del)

	post := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(`{"username":"user_a"}`))
	postrec := httptest.NewRecorder()
	srv.ServeHTTP(postrec, post)
	if postrec.Code != http.StatusCreated {
		t.Fatalf("post-delete re-register = %d, want 201; body=%s", postrec.Code, postrec.Body.String())
	}

	// The deleted user must not appear in the list (only the new one).
	list := doList(t, srv, "")
	for _, u := range list.Data {
		if u.ID == 1 {
			t.Errorf("soft-deleted user id=1 still appears in list")
		}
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
