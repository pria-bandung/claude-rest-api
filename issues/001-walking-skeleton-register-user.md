## Parent PRD

`issues/prd.md`

## What to build

The foundational tracer bullet: a running HTTP service that can register a new user
end-to-end, establishing every architectural seam the later slices ride on.

This slice stands up the inward-pointing layering described in the PRD's *Implementation
Decisions* (transport → service → repository), the SQLite connection via
`modernc.org/sqlite`, and the goose migration that creates the **complete** `users` table —
all columns including `username_changed_at` and `deleted_at`, plus the partial unique index
on `username` scoped to `deleted_at IS NULL`. Even though soft delete and the cooldown are
implemented in later slices, the schema is created in full here so migrations stay clean.

Behaviorally, the deliverable is `POST /users` (register). The request flows through the
transport handler, into `Service.Register` (full field validation per the PRD entity rules,
uniqueness check among active users, `username_changed_at` set on creation, all timestamps
server-controlled), into the SQLite `Repository.Create`. A successful call returns `201`
with the created user and a `Location` header; failures return the structured error shape.

This slice also establishes the cross-cutting wiring: `os.Getenv` config (`PORT`, `DB_PATH`,
`LOG_LEVEL`), `http.Server` with explicit timeouts and graceful shutdown on SIGINT/SIGTERM,
the middleware chain (panic recovery → request id → request logging via `slog`), the
injected `Clock` seam, and the central domain-error-to-HTTP mapping helper.

See the PRD's *Implementation Decisions* (stack, architecture, entity & schema, error
format, cross-cutting/runtime) and *Testing Decisions* for the details.

## Acceptance criteria

- [ ] Project compiles and the server boots, reading `PORT`, `DB_PATH`, and `LOG_LEVEL` from environment variables with the documented defaults
- [ ] A goose migration creates the full `users` table (id, username, description, avatar_url, created_at, updated_at, username_changed_at, deleted_at) and the partial unique index on `username WHERE deleted_at IS NULL`; migrations run on startup
- [ ] `POST /users` with a valid body returns `201`, the created user (server-assigned id and timestamps), and a `Location: /users/{id}` header
- [ ] `username_changed_at` is set at registration time
- [ ] Malformed JSON returns `400`; field validation failures return `422` with all invalid fields reported at once in the structured error shape
- [ ] Registering a username already held by an active user returns `409` with the structured error shape
- [ ] The `Repository` interface is defined alongside the service and implemented by the SQLite type; a `Clock` is injected into the service
- [ ] `net/http` is imported only in the transport layer
- [ ] Middleware chain (recovery → request id → logging) is applied; a handler panic is recovered into a `500`
- [ ] Server shuts down gracefully on SIGINT/SIGTERM, draining in-flight requests and closing the DB
- [ ] Service tests (fake repo) cover validation and uniqueness; repository tests (real SQLite + migrations) cover Create; handler tests cover the 201/400/422/409 paths

## Blocked by

None - can start immediately.

## User stories addressed

- User story 1
- User story 2
- User story 3
- User story 4
- User story 5
- User story 6
- User story 24
- User story 25
- User story 26
- User story 27
- User story 28
- User story 29
- User story 30
