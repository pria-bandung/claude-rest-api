## Parent PRD

`issues/prd.md`

## What to build

The list endpoint with keyset (cursor) pagination: `GET /users?limit=&cursor=` returns
`{ data, next_cursor, has_more }`. Pagination is forward-only over an opaque base64 cursor
that encodes the last seen `id`; the repository query is `WHERE id > ? ORDER BY id ASC
LIMIT ?` and fetches `limit + 1` rows to compute `has_more` without a separate count. No
total is reported. `limit` defaults to 20 and is capped at 100. Soft-deleted users are
excluded.

An invalid or undecodable cursor, or an out-of-range/invalid limit, returns `400` with the
structured error shape.

See the PRD's *API contract* (`GET /users`) and the keyset details in *Implementation
Decisions*.

## Acceptance criteria

- [ ] `GET /users` with no params returns the first page (default limit 20), oldest-first by id, with `has_more` and `next_cursor`
- [ ] Passing `next_cursor` back fetches the subsequent page with no gaps or overlaps
- [ ] The last page returns `has_more: false` and `next_cursor: null`
- [ ] `limit` is honored up to the max of 100; values above the cap are rejected or clamped per the PRD
- [ ] An invalid/undecodable cursor or invalid limit returns `400` with the structured error shape
- [ ] The cursor is opaque (base64) — clients do not see raw ids in the cursor token
- [ ] Soft-deleted users do not appear in any page
- [ ] Repository test (real SQLite) covers the keyset query, `limit+1`/`has_more` computation, and deleted-exclusion; handler test covers the envelope shape and 400 on bad cursor/limit

## Blocked by

- Blocked by `issues/001-walking-skeleton-register-user.md`

## User stories addressed

- User story 9
- User story 10
- User story 11
- User story 12
