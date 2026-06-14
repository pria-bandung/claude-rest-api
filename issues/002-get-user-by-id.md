## Parent PRD

`issues/prd.md`

## What to build

A single-user fetch endpoint: `GET /users/{id}` returns the user as JSON with `200`, or
`404` if no matching active user exists. The repository query filters out soft-deleted rows
(`deleted_at IS NULL`) from the start, so a soft-deleted user is indistinguishable from a
missing one (returns `404`).

This adds a `GetByID` path through the existing transport → service → repository layers and
reuses the structured error format and central error mapping established in slice 1.

See the PRD's *API contract* (`GET /users/{id}`) in *Implementation Decisions*.

## Acceptance criteria

- [ ] `GET /users/{id}` returns `200` and the full user representation for an existing active user
- [ ] `GET /users/{id}` returns `404` with the structured error shape when the user does not exist
- [ ] The repository read excludes rows where `deleted_at` is not null
- [ ] Service test (fake repo) covers found / not-found; repository test (real SQLite) covers the deleted-exclusion behavior; handler test covers 200/404

## Blocked by

- Blocked by `issues/001-walking-skeleton-register-user.md`

## User stories addressed

- User story 7
- User story 8
