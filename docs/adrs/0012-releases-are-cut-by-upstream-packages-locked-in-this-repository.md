---
status: "accepted"
date: "2026-12-24"
review-by: "2027-06-24"
---

# Releases are cut by upstream packages locked in this repository

## Context and Problem Statement

[ADR-0004](0004-semantic-release-cuts-tags-and-goreleaser-publishes-them.md) has semantic-release decide
the version, configured by the shared preset `@webgrip/semantic-release-config`. The release job runs in
`ghcr.io/webgrip/semantic-release`, an image that carries that preset. The preset is not on the npm
registry, and image and preset are built outside this project. If that organisation removes the image,
wellhead cannot cut a version. What cuts wellhead's releases instead?

## Decision Drivers

- Nobody outside this repository, other than public registries, can stop a release.
- The next version and its notes come out the same. A `v*` tag cannot be moved or deleted.
- The fewest moving parts, and an existing tool before a new one.

## Considered Options

- The upstream semantic-release packages, locked in this repository.
- Move the preset and the image to the `wellhead-dev` organisation.
- Keep the dependency and write down what to do when it disappears.

## Decision Outcome

Chosen option: "the upstream packages, locked in this repository", because everything wellhead uses of the
preset is options of the upstream plugins. This replaces the preset of ADR-0004; the rest of that record
stands.

- `.releaserc.cjs` holds the whole configuration as plain options: branches, release rules and the
  sections of the notes.
- `scripts/release/package.json` pins the packages and its `package-lock.json` records the integrity of
  each. The release job installs them with `npm ci --ignore-scripts` on the Node.js of `mise.toml`.
- semantic-release depends on its npm plugin, which bundles the npm CLI. wellhead publishes nothing to
  npm, so `scripts/release/no-npm-plugin` stands in for it and that code stays out of a job that may
  write to the repository.
- A breaking change cuts a minor while wellhead is before v1. The preset already did this, against what
  ADR-0004 says. Changing `breaking` to `major` in `.releaserc.cjs` is the decision to release v1.0.0.
- The preset stopped a release when a merged commit was not a Conventional Commit, and history cannot be
  rewritten by then. `scripts/commit-headers-check.sh` refuses such a commit in the pull request instead.

### Consequences

- Good, because a release needs only GitHub, nodejs.org and the npm registry.
- Good, because the rules for a version can be read in one file here.
- Bad, because updates of the toolchain are now this repository's to merge.
- Bad, because `conventional-changelog-conventionalcommits` is pinned at 10.2.1 to keep the notes the
  same. 10.4 lists a dependency's major update (`fix(deps)!:`) under "BREAKING CHANGES", though it still
  cuts a patch. Taking a newer version means accepting that.

### Confirmation

- `mise run release-test`, a step of the `verify` CI job, installs the toolchain from its lockfile and
  cuts fixture releases against a local remote and a fake GitHub API. It fails when a change type cuts
  another version, when a release loses its notes, and when a commit header is accepted that
  semantic-release does not read.
- The `dco` CI job runs `scripts/commit-headers-check.sh` on every commit of a pull request.
- Before the switch, the old and the new toolchain each cut all twelve releases from v0.1.0-rc.1 to v0.4.0
  again, and twelve made-up next changes on both branches, against a local remote. Tags, notes and the
  release sent to GitHub were identical. Only the commit that is not conventional, a thirteenth case,
  differed, as described above.

## Pros and Cons of the Options

### Move the preset and the image

- Good, because nothing about a release changes.
- Bad, because wellhead would maintain a package and an image, mostly for options it does not use.

### Keep the dependency

- Good, because it costs nothing now.
- Bad, because the repair would be made on the day a release, perhaps a security fix, cannot go out.

## More Information

- 2026-12-24: accepted. Reopen it when semantic-release stops being maintained, or when wellhead publishes
  to npm.
