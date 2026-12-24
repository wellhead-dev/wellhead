---
status: "accepted"
date: "2026-12-24"
review-by: "2027-06-24"
---

# wellhead missing warns about an expiry stored in the vault

## Context and Problem Statement

`seed` stores the date a value expires as `expires` in the custom metadata of its path, and nothing in
wellhead reads it again. A value that was entered once stays `ok` until the day it stops working. With
`--verify` an issuer's date reached the detail of an `ok` row, which is only shown with `--all`. How does
a person learn in time that a value is about to expire?

## Decision Drivers

- No new component, request or vault capability for people who already run `missing`.
- A date in metadata is a note, not a test: it must not turn a job red that was green.
- A date that belongs to an earlier value must not warn about the current one.

## Considered Options

- `missing` shows the stored date as a state, `expiring` or `expired`, with an unchanged exit status.
- The same, with exit status 1.
- A CronJob or exporter in the chart that publishes the dates as metrics.

## Decision Outcome

Chosen option: "a state in `missing`, with an unchanged exit status", because it is the smallest thing that
makes the date visible where people already look.

- A value that would be `ok` is `expiring` when its date is less than 14 days away, the limit `seed` uses,
  and `expired` once it has passed. Both are printed without `--all` and counted at the end of the
  summary when there are any. A
  `provided` value gets the `seed --rotate` command.
- The date comes with the KV version 2 data read, or from the metadata where wellhead reads that instead
  (ADR-0005). It costs no request.
- With `--verify`, a date an issuer reports now replaces the stored one.
- `expires` is an RFC 3339 time or a `YYYY-MM-DD` date, so a person may set it by hand. When
  `seeded-version` names another version than the current one, the date belongs to an older value and is
  ignored. An `expires` that is no date is counted on stderr.
- `seed` keeps this true. It removes `expires` when it replaces every field it reads at a path and knows no
  new date. Where it cannot write a field record it removes the old one, which ADR-0005 left in place as
  stale, since that old `seeded-version` would hide the new date.

### Consequences

- Good, because one command answers both "what is absent" and "what will be soon".
- Bad, because nobody is told unless something runs `missing` and someone reads it.
- Bad, because a job cannot fail on the date yet.
- Bad, because one date covers a whole path. After a write outside wellhead, seeding only one absent field
  there makes an older date count again.

### Confirmation

`go test ./internal/cli/ -run 'Expiry|AStaleRecord'` covers a near, past, distant, outdated and unreadable
date, with and without read access, and what `seed` removes. `go test ./internal/vault/` covers the custom
metadata of a data read and the removal of a key.

## Pros and Cons of the Options

### Exit status 1

- Good, because a scheduled job would alert by failing.
- Bad, because an upgrade would turn jobs red over a value that still works, and block an unrelated change.

### A CronJob or exporter

- Good, because it reaches people through the alerts they have.
- Bad, because it is a component to run and give vault access, before anyone asked for it.

## More Information

- 2026-12-24: accepted. Reopen it when a user wants a job to fail on a date, or another limit than 14 days.
