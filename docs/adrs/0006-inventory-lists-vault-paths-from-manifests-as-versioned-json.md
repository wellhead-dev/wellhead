---
status: "accepted"
date: "2026-12-02"
review-by: "2027-06-02"
---

# wellhead inventory lists the vault paths from manifests on disk, as versioned JSON

## Context and Problem Statement

Tools next to wellhead need the vault paths people seed: a generator that writes vault policies
(`create` + `patch` on the data path of every `provided` secret, nothing on a `minted` one), a report of
who owns which credential, a check that every seeded path has a backup. Each would otherwise re-parse
the manifests and re-implement what wellhead already knows: how an ExternalSecret maps to paths and
fields, which store it uses, and its origin. What does wellhead offer them, and in what shape?

## Decision Drivers

- No network: it must run in CI on a checkout, without a cluster or a vault.
- One mapping from ExternalSecret to paths, shared with `missing` and `seed`, so the inventory never
  disagrees with what `seed` would ask for.
- A shape other tools can depend on, and refuse when it changes.
- Say what is not known instead of guessing it.

## Considered Options

- A read-only `wellhead inventory` over manifests on disk, printing a table or a JSON document that
  carries `specVersion`.
- The same, resolving stores from the cluster as `missing` does.
- No command: document the mapping and let each tool implement it.

## Decision Outcome

Chosen option: "a read-only command over manifests, table or versioned JSON", because it reuses
`manifest.Scan`, `spec.Store`, `spec.Paths` and the key normalisation of `missing`, and needs nothing
but files.

```sh
wellhead inventory [--origin ORIGIN]... [--store NAME]... [--exclude GLOB]... [-o table|json] [PATH]...
```

- The scan keeps ExternalSecrets and the `SecretStore` and `ClusterSecretStore` documents under the same
  paths (`manifest.ScanFor`). An ExternalSecret's store resolves the way `missing` caches it: a
  `ClusterSecretStore` by name, a `SecretStore` by namespace and name, both as written in the files.
- JSON: `{"specVersion": "v1alpha1", "items": [...]}`. Each item has `namespace`, `name`, `file`,
  `line`, `origin` (`null` without `wellhead.dev/origin`), `store`, `paths` and `unlisted`.
  - `store` is `{kind, name, found, vault, kvVersion}`. `found` says whether the store was in the
    scanned paths; `vault` is `null` when it was not, `false` for another provider; `kvVersion` is the
    provider's KV version or `null`. Such items are listed, never skipped, so a consumer sees what it is
    not getting.
  - Each path is `{key, mount, fields, whole}`. `mount` is the store's mount, or `null` when the store is
    not a Vault or OpenBao store in the scanned paths; wellhead never guesses `secret`. With a mount the
    key has a leading `mount/` (and, for KV v2, `mount/data/`) stripped, as `missing` does; without one
    it is the key as written. `fields` is always a list, empty when `whole` is true and none are named:
    "every field at the path".
  - `unlisted` names the sources that read no named path: `find` for `dataFrom.find`, `generator` for a
    `sourceRef.generatorRef`. An item with entries there is incomplete for a consumer.
- `wellhead.dev/fields` applies to every `dataFrom.extract` key of an ExternalSecret, so two extract
  keys get the same field list. The inventory reports what `seed` would ask for, which is the point.
- Table: one row per path and field, `*` for a whole path, and a `(find)` or `(generator)` row per
  unlisted source. Stderr counts the items and the paths without a mount.
- Exit status as `lint`: 0, or 2 when a file does not parse; what parsed is still printed.

### Consequences

- Good, because a policy generator needs only
  `jq '.items[] | select(.origin == "provided") | .paths[]'`.
- Good, because a rule about paths or fields changes once, in `internal/spec`, for every command.
- Bad, because a store kept outside the scanned tree, or a namespace a build tool adds later, leaves
  `mount: null`; the stderr count makes that visible.
- Bad, because a `data[].sourceRef.storeRef` that points one entry at another store is listed under the
  ExternalSecret's own store, as `missing` and `seed` already treat it.

### Confirmation

- `go test ./internal/cli/ -run Inventory` compares `-o json` over `testdata/inventory/manifests` with
  the golden file `testdata/inventory/inventory.json` (an ExternalSecret per origin, `dataFrom.extract`
  with `wellhead.dev/fields`, `remoteRef.property`, `dataFrom.find`, a generator, a non-default mount,
  KV v1, a non-Vault store and a store that is not in the tree), checks the filters and the table, and
  runs without a cluster or vault in its dependencies.
- A change to the JSON shape changes the golden file in review, and a breaking one changes
  `specVersion` with the spec.

## Pros and Cons of the Options

### Resolve stores from the cluster

- Good, because every mount resolves.
- Bad, because CI on a checkout has no cluster, and a policy generator should not need one.

### No command

- Good, because nothing to maintain.
- Bad, because every consumer re-implements `spec.Paths`, and the copies drift from what `seed` asks.

## More Information

Choices made against the draft this record started from: `store` carries `found`, `vault` and
`kvVersion` on every item rather than only when something is wrong, so consumers read one shape;
`unlisted` is always present; a KV v1 key keeps a `data/` segment, which is a real folder there.

- 2026-12-02: accepted.
- 2026-12-22: [ADR-0007](0007-purpose-says-what-a-value-is-for-and-lint-can-require-it.md) adds `purpose` to
  every item, a string or `null`. No existing key changes, so `specVersion` stays `v1alpha1`.
- 2026-12-26: [ADR-0017](0017-inventory-says-how-to-renew-a-value-and-prints-a-list-people-can-read.md) adds
  `how`, `docs`, `lifetime` and `expires` to every item and `-o markdown`.
