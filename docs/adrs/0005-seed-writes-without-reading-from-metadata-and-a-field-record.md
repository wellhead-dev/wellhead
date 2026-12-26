---
status: "accepted"
date: "2026-12-02"
review-by: "2027-06-02"
---

# seed writes without reading, from metadata and a field record

## Context and Problem Statement

`wellhead seed` read the current version of every path, to learn which fields were missing and to carry
the existing fields into the whole next version it POSTed. So the person who seeds a value also had to
be allowed to read every other value at that path. Many setups want the opposite: whoever supplies a
third-party API key may put it in the vault and rotate it, but not read it back, nor read the fields a
controller or a colleague wrote next to it. `wellhead missing` failed the same way on its first read.

How do `seed` and `missing` work with a token that may write a path but not read its data, without ever
overwriting a value they cannot see?

## Decision Drivers

- No path to an unconfirmed overwrite of a `preserve` or `rolled` value.
- With read access nothing changes: same requests, same output.
- Denied requests show up in audit logs, and some setups alert on them.
- The KV v2 API only: no server plugin, no extra store.

## Considered Options

- Decide from the path's metadata plus a field record wellhead keeps in custom metadata, and write the
  asked fields with a check-and-set `PATCH`. Fall back to this on a denied read, with a `--write-only`
  flag that skips the read.
- The same, but only behind the flag.
- The same, but only automatic.
- Always ask every declared field and `PATCH` them, with no record.

## Decision Outcome

Chosen option: "metadata, a field record and `PATCH`, automatic with a flag", because it seeds with the
narrowest policy KV v2 allows, keeps the audit log clean for whoever asks, and changes nothing for a
token that can read.

The facts it relies on were confirmed against an OpenBao 2.7.3 server
([research note](../research/2026-12-02-kv-v2-without-read-access.md)).

- **Field record.** Every write by `seed` merges two custom metadata keys next to `seeded-by`,
  `seeded-at` and `expires`: `seeded-fields`, the space-separated, sorted top-level field names at the
  path after the write, and `seeded-version`, the KV version the write made. The record counts only
  when `seeded-version` equals the live `current_version`. Any other write (a CLI put, a controller, a
  failed metadata merge after a successful data write) moves the version and the record goes stale.
  wellhead writes the record only when it knows the whole field set after its write: after a full
  write with read access, after creating a path, or after patching a path whose record was current. A
  patch over an unknown field set (`--rotate` without a current record) leaves the old record stale and
  says so. A list longer than the 512 bytes a value may hold, or a field name with whitespace, skips
  the record with a warning; the seed itself goes on. These two keys are a contract other tools may
  read.
- **Mode.** By default `seed` and `missing` read as before. On HTTP 403 (the new
  `vault.ErrPermissionDenied`) they go on from `GET <mount>/metadata/<path>` for that path, and say so in
  one line. `--write-only` on either command skips the read.
- **What `seed` asks without read access.** An absent path, or one whose current version is deleted or
  destroyed: every declared field. A live path with a current record: the declared fields the record
  lacks (a dotted `remoteRef.property` counts as present when its head is). A live path without a
  current record: refused, unless `--rotate` on a `provided` secret asks every declared field.
  `preserve` and `rolled` are always refused there, as `--rotate` already was for them.
- **How it writes.** A live path: `PATCH <mount>/data/<path>` as `application/merge-patch+json` with
  `cas` set to the current version; KV v2 merges it, so fields wellhead never read are kept. A path
  without a live version: `POST` with `cas` set to the current version, `0` for a path that has none. A
  403 there names the capability that is missing: `create` for a new path, `update` for a path that keeps
  metadata without a live version.
- **Check-and-set on every write.** `vault.Client.Write` no longer has a mode without `cas`. With read
  access, a first write used to go out without check-and-set, because a path without a live version
  passed `-1`. The data read now returns a `*vault.NotLiveError` carrying the version to name: `0` for
  an absent path, the current version for a deleted one, taken from the body of the 404.
- **Checks.** Without read access `seed` holds only the values typed in this run. `verify.Fields` lists
  the fields each check kind reads; a check that needs a field wellhead could not read concludes
  unknown ("needs username, which wellhead cannot read") and goes through the existing confirm or refuse
  step, instead of rejecting a value that is fine.
- **`missing` without read access** reports per field: `missing` (absent path, no live version, or a
  current record that lacks the field), `ok` (`version N, from seeded-fields`) or `unknown` (no current
  record). `unknown` is counted in the summary and does not change the exit status, so paths seeded
  before this release do not turn a CI job red. `--verify` marks ok fields it could not read
  "unverified: no read access" and counts them on stderr; it is a detail, not another state.

The KV v2 surface named in ADR-0002 grows from four calls to six: metadata read and data `PATCH`.

### Consequences

- Good, because the narrowest workable policy is `create` + `patch` on the data path and `read` +
  `update` on the metadata path.
- Good, because a first write is now check-and-set too, and a value written with
  `delete_version_after` is no longer mistaken for a deleted one.
- Bad, because a path written outside wellhead stays `unknown` to a token that cannot read it until
  someone seeds it with read access, or `--rotate`s a `provided` secret.
- Bad, because the record is only as good as wellhead's own writes: a tool that writes the path and
  copies `seeded-version` forward would fool it. Nothing in KV v2 prevents that.
- Bad, because writing over a deleted version still needs `update`; no policy without it can do so.

### Confirmation

- `go test ./internal/vault/` drives `PATCH` (content type, check-and-set, unnamed fields kept),
  `Metadata`, `ErrPermissionDenied`, the version carried by `NotLiveError` and the future
  `deletion_time` against an httptest KV v2 server with a token that may not read data.
- `go test ./internal/cli/` covers: a first write sends `cas: 0` (fails on the code before this
  record); creating an absent path without read access; patching only the field a current record lacks;
  `--write-only` never reading; a stale record refusing `provided` without `--rotate` and refusing
  `preserve`; a check on an unread field being unknown; the `update` message for a deleted version; and
  `missing` reporting `unknown` with exit 0.

## Pros and Cons of the Options

### Only behind a flag

- Good, because there is one code path per invocation and no probe.
- Bad, because every operator without read access must learn the flag before the first seed works.

### Only automatic

- Good, because nothing to learn.
- Bad, because every run leaves a denied read in the audit log, which pages setups that alert on denials.

### Always ask every declared field, no record

- Good, because no record to keep.
- Bad, because every seed is a rotation, and a merge patch overwrites every field it names: a
  `preserve` value would be overwritten whenever a person seeds a sibling field.

## More Information

Choices made against the draft this record started from, and why:

- The draft refused a path whose current version is deleted. wellhead tries the `POST` with the
  current version as `cas` instead, which a token with `update` completes; without it, the error names
  `update`.
- The draft fixed the first-write check-and-set from a metadata read. The 404 of the data read already
  carries the current version, so the fix costs no request and no capability. When a server omits it,
  `cas: 0` is refused rather than overwriting.
- The draft had `--write-only` on `seed` only. `missing` takes it too, for the same audit-log reason.
- The draft left open how to tell a check needs an unread field. A per-kind list (`verify.Fields`,
  matching the Fields column of the verifier reference) decides it before the check runs, rather than
  reading meaning into a rejection.
- 2026-12-02: accepted.
- 2026-12-24: [ADR-0008](0008-missing-warns-about-an-expiry-stored-in-the-vault.md): where `seed` left a stale
  record in place, it now removes it. Readers of the record see the same: no current record.
- 2026-12-24: `--rotate` still asks every declared field, and `--rotate --field NAME` only the named ones, so
  nobody has to type a value that must not change to replace the one next to it. It needs no read access:
  the `PATCH` above already keeps what it does not name. A declared field that is absent and not named stays
  absent, because without a current record wellhead cannot tell that it is. With read access the write
  carries the other fields over with the type they have in the vault. An empty answer that means "keep"
  was considered instead, and rejected: it would turn a failed paste into a silent no-op.
  `go test ./internal/cli/ -run SeedField` covers this.
