## Parent PRD

`issues/prd.md`

## What to build

Full-replace update of a user via `PUT /users/{id}`. The client sends the complete
representation; `username`, `description`, and `avatar_url` are overwritten with the same
validation rules as registration. `id` and `created_at` are immutable, and `updated_at` is
bumped server-side. Updating to a username already held by another **active** user returns
`409`; updating a non-existent (or soft-deleted) user returns `404`.

This slice deliberately **excludes** the 24-hour username-change cooldown, which is added in
slice 5. Here a username change that passes uniqueness simply succeeds.

This adds an `Update` path through transport → service → repository, reusing validation and
the structured error mapping.

See the PRD's *API contract* (`PUT /users/{id}`) and *Update semantics* in *Implementation
Decisions*.

## Acceptance criteria

- [ ] `PUT /users/{id}` with a valid full body returns `200` and the updated user
- [ ] All updatable fields (username, description, avatar_url) are fully replaced; omitted optional fields are cleared per full-replace semantics
- [ ] `id` and `created_at` are immutable; `updated_at` is bumped on every successful update
- [ ] Validation failures return `422` with all invalid fields reported at once; malformed JSON returns `400`
- [ ] Updating to a username held by another active user returns `409`
- [ ] Updating a non-existent or soft-deleted user returns `404`
- [ ] Service test (fake repo) covers validation, conflict, and not-found; repository test (real SQLite) covers the update + active-scoped uniqueness; handler test covers 200/400/422/404/409

## Blocked by

- Blocked by `issues/001-walking-skeleton-register-user.md`

## User stories addressed

- User story 13
- User story 14
- User story 19
