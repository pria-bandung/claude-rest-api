## Parent PRD

`issues/prd.md`

## What to build

Soft deletion via `DELETE /users/{id}`. Deleting sets `deleted_at` rather than removing the
row; the user then disappears from all reads (`GET /users/{id}` and the list endpoint). A
successful delete returns `204 No Content`. Deleting a non-existent or already-deleted user
returns `404`.

Because the partial unique index (created in slice 1) scopes uniqueness to
`deleted_at IS NULL`, a deleted user's username becomes available again — a new active user
can register or be updated to that username. This slice verifies that reuse behavior
end-to-end.

See the PRD's *API contract* (`DELETE /users/{id}`) and *Username reuse after soft delete*
in *Implementation Decisions*.

## Acceptance criteria

- [ ] `DELETE /users/{id}` on an existing active user returns `204` and sets `deleted_at`
- [ ] A soft-deleted user no longer appears in `GET /users/{id}` (returns `404`) or in list results
- [ ] Deleting a non-existent or already-deleted user returns `404`
- [ ] After deletion, the freed username can be reused by registering (or updating) another active user without a `409`
- [ ] Service test (fake repo) covers delete + not-found; repository test (real SQLite) covers the soft-delete write, read-exclusion, and username reuse via the partial unique index; handler test covers 204/404

## Blocked by

- Blocked by `issues/001-walking-skeleton-register-user.md`

## User stories addressed

- User story 20
- User story 21
- User story 22
- User story 23
