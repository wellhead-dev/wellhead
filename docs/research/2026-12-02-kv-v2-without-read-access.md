# KV v2 without read access, 2026-12-02

What a Vault-compatible KV version 2 engine allows a token that may write a path but not read it.
Feeds [ADR-0005](../adrs/0005-seed-writes-without-reading-from-metadata-and-a-field-record.md).

## Method

An OpenBao 2.7.3 dev server (`bao server -dev`) on loopback, the default `secret/` KV v2 mount, and
tokens created with `no_default_policy` so only the policy under test applies. Requests went over the
HTTP API with curl, and again through wellhead's own `internal/vault` client. The server was thrown away
afterwards. Vault documents the same endpoints
([Vault KV v2 API](https://developer.hashicorp.com/vault/api-docs/secret/kv/kv-v2),
[OpenBao KV v2 API](https://openbao.org/api-docs/secret/kv/kv-v2/)); it was not tested here.

Policies used, each on `secret/data/p/*` and `secret/metadata/p/*`:

| Name | data | metadata |
| --- | --- | --- |
| write-only | `create`, `update`, `patch` | `create`, `read`, `update`, `patch` |
| patch-only | `patch` | `read` |
| create-patch | `create`, `patch` | `read`, `update` |
| create-only | `create` | `read` |

## Findings

### Reading

- With write-only, `GET data` is refused (403); `GET metadata` works and returns `current_version`, the
  `versions` map with `deletion_time` and `destroyed` per version, and `custom_metadata`. Deleting a
  version or the metadata is refused as well.
- `GET metadata` on a path that was never written is 404.
- `GET data` on a soft-deleted or destroyed current version is **404 with a body** that still carries
  `data.metadata.version` (and `data.data: null`). On a path that was never written, or that has
  metadata but no version, it is 404 with `{"errors":[]}`.
- A path whose metadata sets `delete_version_after` gets a `deletion_time` in the **future** on every
  new version. That version is live: `GET data` returns its data. A reader that treats any non-empty
  `deletion_time` as deleted is wrong.

### Writing

- `POST data` with `"options": {"cas": 0}` creates an absent path with only `create`. A second
  `cas: 0` on the now existing path is refused with "check-and-set parameter did not match the current
  version" (400).
- `POST data` over an existing version needs `update`: `create` alone and `create` + `patch` are both
  refused (403). The same holds over a soft-deleted or destroyed current version, and on a path that has
  metadata but no version yet (`current_version: 0`; created by a metadata write).
- Over a soft-deleted current version, `POST` with `cas: <current_version>` succeeds and makes a new
  live version; `cas: 0` is refused.
- `PATCH data` needs only `patch`; neither `update` nor `read` is required. It must be sent as
  `Content-Type: application/merge-patch+json`; `application/json` is refused with 415. It merges into
  the current version: fields the body does not name are kept. It honours `cas` (400 on a mismatch). A
  field set to `null` is removed.
- `PATCH data` on an absent path, on a soft-deleted current version and on a destroyed current version
  is 404, even with a root token.
- Its response carries the new `version`, as `POST` does.

### Custom metadata

- `POST metadata` with `custom_metadata` needs `update` on the metadata path and **replaces** the whole
  map; a client that wants to merge reads first (`read` + `update`). `PATCH metadata` with
  `-custom-metadata` merges and needs `patch`.
- Limits, each refused with 400 and a message naming the limit: at most 64 keys, a key of at most 128
  bytes, a value of at most 512 bytes and not empty.

## Consequences for wellhead

- The policy `create` + `patch` on the data path and `read` + `update` on the metadata path is enough to
  create an absent path, patch a live one, and merge custom metadata the way `MergeMetadata` does.
- A path that has metadata but no live version cannot be written without `update`, whatever wellhead
  does. Saying so is all a client can do.
- A first write can name `cas` exactly without a metadata read: the 404 of the data read already says
  which version is current.
