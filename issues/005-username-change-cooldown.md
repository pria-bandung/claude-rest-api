## Parent PRD

`issues/prd.md`

## What to build

The 24-hour username-change cooldown layered onto the existing `PUT /users/{id}` flow. The
rule lives in the service layer and triggers **only when the incoming username differs from
the stored one** — an update that keeps the same username (changing only description/avatar)
is unaffected and may happen freely. The cooldown window is measured from
`username_changed_at` (the last actual change), not from the last update of any field.

If a username change is attempted while `now < username_changed_at + 24h`, the **entire PUT
fails atomically** (no other fields are applied) with `429 Too Many Requests` and a
`Retry-After` indication of when the next change is allowed. On a successful change,
`username_changed_at` is reset to now.

Time is read through the injected `Clock` so the behavior is deterministic in tests.

See the PRD's *Username cooldown rule* in *Implementation Decisions*.

## Acceptance criteria

- [ ] A username change more than 24h after the last change succeeds and resets `username_changed_at`
- [ ] A username change within 24h of the last change returns `429` with a `Retry-After` indicating when the next change is allowed
- [ ] A blocked username change applies **no** other field changes (atomic failure of the whole PUT)
- [ ] An update that keeps the same username succeeds regardless of the cooldown (description/avatar edits are never blocked)
- [ ] The window is measured from `username_changed_at`, not the last update of any field
- [ ] Service tests use the injected `Clock` to cover the boundary (e.g. 23h blocked vs 25h allowed), the same-username no-op, and the atomic-failure behavior; handler test covers the 429 + Retry-After path

## Blocked by

- Blocked by `issues/004-update-user-put.md`

## User stories addressed

- User story 15
- User story 16
- User story 17
- User story 18
