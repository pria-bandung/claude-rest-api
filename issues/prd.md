# PRD: User Management REST API

## Problem Statement

I'm learning how to build production-shaped REST APIs in Go and need a realistic but
self-contained project to practice on. I want a user management service that lets a
client register users, update them, list them, fetch one, and delete them — built with
patterns I'd actually use in real work (clean layering, real persistence, migrations,
keyset pagination, soft delete, structured errors) without the operational burden of
running a database server. I also want the design to stay flexible: I'm starting with
the Go standard library for HTTP but want to be able to swap in another router/framework
later without rewriting the business logic.

## Solution

A small Go HTTP service exposing CRUD endpoints for a `User` resource backed by SQLite.
The codebase is layered so that business rules live in a framework-agnostic service
layer, persistence sits behind a repository interface, and all HTTP concerns are confined
to a thin transport layer. This means the HTTP library can be replaced later by touching
only the transport layer and the wiring in `main`.

Users have a minimal set of attributes (id, username, description, avatar_url, timestamps).
The API enforces realistic business rules: unique usernames among active users, a 24-hour
cooldown on username changes, soft deletion that frees the username for reuse, keyset
(cursor) pagination on the list endpoint, and a consistent structured error format. The
service is unauthenticated for v1, with the layering designed so authentication can be
added at the transport layer later.

## User Stories

1. As an API client, I want to register a new user with a username, so that the user
   exists in the system and can be referenced by id.
2. As an API client, I want to optionally include a description and avatar URL when
   registering, so that the user's profile can carry extra information.
3. As an API client, I want the server to reject a registration with a missing or
   invalid username, so that I get clear feedback before bad data is stored.
4. As an API client, I want the server to reject a username that is already taken by an
   active user, so that usernames remain unique.
5. As an API client, I want a successful registration to return the created user with its
   server-assigned id and timestamps, plus a `Location` header, so that I can immediately
   reference the new resource.
6. As an API client, I want validation failures to report all invalid fields at once,
   so that I can fix everything in a single round trip.
7. As an API client, I want to fetch a single user by id, so that I can display or verify
   that user's current information.
8. As an API client, I want a request for a non-existent (or soft-deleted) user to return
   a not-found response, so that I can distinguish missing resources from other errors.
9. As an API client, I want to list users with a bounded page size, so that responses stay
   small and predictable as the dataset grows.
10. As an API client, I want to page through the full list using an opaque cursor, so that
    pagination stays stable even as users are inserted or deleted between page fetches.
11. As an API client, I want the list response to tell me whether more pages exist and give
    me the next cursor, so that I know when to stop paging.
12. As an API client, I want an invalid cursor or limit to return a clear bad-request error,
    so that I can correct my pagination parameters.
13. As an API client, I want to update a user's username, description, and avatar URL with a
    full-replace (PUT) request, so that the stored representation matches what I send.
14. As an API client, I want server-controlled fields (id, created_at) to be immutable and
    updated_at to be bumped automatically, so that I cannot corrupt system metadata.
15. As an API client, I want an update that only changes description/avatar (keeping the same
    username) to succeed freely, so that the username cooldown does not block ordinary edits.
16. As an API client, I want a username change to be rejected if the username was changed
    within the last 24 hours, so that the once-per-day policy is enforced.
17. As an API client, I want a rate-limited username change to return a too-many-requests
    response with a Retry-After indication, so that I know when I can retry.
18. As an API client, I want a blocked username change to fail the entire update atomically,
    so that I never end up with a partially applied request.
19. As an API client, I want an update that sets a username already taken by another active
    user to be rejected as a conflict, so that uniqueness is preserved on update too.
20. As an API client, I want to delete a user, so that the user no longer appears in reads.
21. As an API client, I want deletion to be soft (the record is retained but hidden), so that
    data can be audited later even though it is removed from active use.
22. As an API client, I want a deleted user's username to become available again, so that the
    same username can be reused by a new active user.
23. As an API client, I want deleting a non-existent or already-deleted user to return
    not-found, so that I get accurate feedback about the operation.
24. As an API client, I want every error to use a consistent structured shape with a
    machine-readable code, so that I can branch on error types programmatically.
25. As an operator, I want the service to read its configuration (port, database path, log
    level) from environment variables, so that I can run it in different environments without
    code changes.
26. As an operator, I want the server to shut down gracefully on SIGINT/SIGTERM, so that
    in-flight requests drain and the database closes cleanly.
27. As an operator, I want structured request logs with a request id, so that I can trace and
    correlate individual requests.
28. As an operator, I want a panic in any handler to be recovered into a 500 response, so that
    a single bad request cannot crash the server.
29. As a developer, I want the schema managed by versioned migrations, so that database
    structure changes are explicit and repeatable.
30. As a developer, I want the HTTP framework to be replaceable without touching business
    logic, so that I can adopt a different router later at low cost.

## Implementation Decisions

**Stack & tooling**
- Go 1.26, standard library `net/http` (Go 1.22+ method/path routing in `ServeMux`).
- SQLite via `modernc.org/sqlite` (pure Go, no cgo).
- Schema managed with `goose` migrations, embedded into the binary.
- Structured logging via stdlib `log/slog`.
- Configuration via environment variables read through `os.Getenv` (`PORT` default 8080,
  `DB_PATH` default `./data/users.db`, `LOG_LEVEL` default info).

**Architecture (dependencies point inward)**
- Domain/service module: the `User` type and a `Service` holding all business rules
  (validation, username cooldown, conflict handling). Knows nothing about HTTP or SQL.
  This is a deep module — substantial logic behind a simple interface.
- Repository: an interface defined alongside the service (`Create`, `GetByID`, `List`,
  `Update`, `Delete`), implemented by a SQLite-backed type. A deep module hiding all SQL,
  the partial unique index, and the keyset query.
- Transport: HTTP handlers, middleware, and error mapping — the only place `net/http` is
  imported. Swapping HTTP libraries later touches only this layer and the wiring in main.
- Wiring/runtime: opens the DB, runs migrations, constructs repository/service/handlers,
  configures `http.Server` timeouts, and handles graceful shutdown.
- A `Clock` abstraction (e.g. `func() time.Time`) is injected into the service so
  time-dependent logic (the 24h cooldown) is deterministic and testable.

**Entity & schema**
- `id`: auto-increment INTEGER PRIMARY KEY.
- `username`: required, unique among active users, trimmed, length 3–30, charset
  `[a-zA-Z0-9_-]`. Uniqueness enforced by a partial unique index scoped to
  `deleted_at IS NULL`.
- `description`: optional, max 500 chars, empty string allowed.
- `avatar_url`: optional; if present must be a syntactically valid http(s) URL; stored as a
  string only (no file upload or image fetching).
- `created_at` / `updated_at`: server-controlled, UTC, RFC3339 in JSON; never accepted from
  the client.
- `username_changed_at`: tracks the start of the 24h username-change cooldown; set on
  register and on each successful username change.
- `deleted_at`: nullable timestamp implementing soft delete; non-null rows are excluded from
  all reads.

**API contract**
- `POST /users` → 201 Created with the created user and a `Location: /users/{id}` header;
  errors: 400 malformed JSON, 422 validation, 409 username taken.
- `GET /users?limit=&cursor=` → 200 with `{ data, next_cursor, has_more }`. Keyset
  pagination: opaque base64 cursor encoding the last seen id, forward-only, query
  `WHERE id > ? ORDER BY id ASC LIMIT ?`, fetch `limit+1` rows to compute `has_more`, no
  total count. `limit` default 20, max 100. Invalid cursor/limit → 400.
- `GET /users/{id}` → 200 with the user; 404 if not found or soft-deleted.
- `PUT /users/{id}` → 200 with the updated user. Full replace of username, description,
  avatar_url. Username cooldown enforced from `username_changed_at`; a blocked change fails
  the entire request atomically with 429 Too Many Requests plus a `Retry-After` header.
  Errors: 400, 422 validation, 404 not found, 409 username taken, 429 cooldown.
- `DELETE /users/{id}` → 204 No Content on success (soft delete, username freed for reuse);
  404 if not found or already deleted.
- All request/response bodies are JSON; responses use `Content-Type: application/json`.

**Username cooldown rule**
- Applies only when the incoming username differs from the stored one (identical username =
  no-op, not subject to the limit).
- The 24h window is measured from `username_changed_at` (the last actual change), not the
  last update of any field.
- Enforced in the service layer.

**Error format**
- Structured shape: `{ "error": { "code", "message", "fields" } }` where `code` is a
  machine-readable string (e.g. `validation_failed`, `username_taken`,
  `username_change_rate_limited`, `user_not_found`) and `fields` carries per-field validation
  messages.
- Validation collects all field errors at once rather than failing on the first.
- A single helper in the transport layer maps domain errors to status code + this JSON shape,
  keeping handlers thin.

**Cross-cutting / runtime**
- Middleware chain applied at the transport layer: panic recovery → request id → request
  logging → router.
- `http.Server` configured with explicit ReadTimeout, WriteTimeout, and IdleTimeout.
- Graceful shutdown on SIGINT/SIGTERM via `server.Shutdown` with a timeout.
- Request-scoped `context.Context` threaded handler → service → repository so cancellation and
  timeouts propagate to SQLite queries.

## Testing Decisions

Good tests verify external, observable behavior — the contract a caller depends on — not
internal implementation details, so that refactors that preserve behavior don't break tests.

- **Service tests** (primary focus): exercise business rules against a fake in-memory
  implementation of the `Repository` interface. Cover validation (all field rules and the
  all-errors-at-once behavior), username uniqueness/conflict handling, and the 24h username
  cooldown using the injected `Clock` to simulate "23 hours later" vs "25 hours later"
  deterministically. The cooldown's "only on actual change" and atomic-failure behaviors are
  explicitly tested.
- **Repository tests** (primary focus): run against a real SQLite database (temp file or
  in-memory) with goose migrations applied first. Verify the partial unique index behavior
  (including username reuse after soft delete), the keyset pagination query and `has_more`
  computation, soft-delete exclusion from reads, and not-found semantics.
- **Handler tests** (selective): a handful using `httptest` to confirm the key contract
  paths — status codes and JSON shapes for success, validation (422), conflict (409),
  not-found (404), and the cooldown (429) — and that domain errors map to the structured
  error format.
- Full end-to-end tests are out of scope for v1.
- Prior art: none yet — this is a greenfield repository, so these tests establish the
  conventions.

## Out of Scope

- Authentication and authorization (the API is open for v1; layering is designed so auth can
  be added at the transport layer later).
- Avatar file upload or image fetching/validation beyond URL string format.
- Username change history beyond the single `username_changed_at` timestamp.
- A restore/undelete endpoint (the `deleted_at` column exists for audit only).
- Total-count reporting on the list endpoint, and backward/previous-page pagination.
- Filtering and sorting on the list endpoint (may be added later atop the repository's List
  method).
- PATCH/partial updates (only PUT full-replace is supported).
- CORS handling (no cross-origin browser frontend assumed for v1).
- Any non-SQLite database backend, though the repository interface keeps this swappable.

## Further Notes

- The repository interface and injected `Clock` are the key seams that make the service
  testable in isolation and keep the design flexible.
- The "swap HTTP framework later" requirement is satisfied structurally (by confining
  `net/http` to the transport layer) rather than by building a custom abstraction over the
  standard library.
- Default list order is oldest-first by id, which is deterministic and aligns naturally with
  the keyset cursor.
- Future directions explicitly anticipated by the design: adding auth, filtering/sorting on
  list, and additional database backends.
