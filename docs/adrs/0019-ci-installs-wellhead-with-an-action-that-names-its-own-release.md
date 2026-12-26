---
status: "accepted"
date: "2026-12-26"
review-by: "2027-06-26"
---

# CI installs wellhead with an action that names its own release

## Context and Problem Statement

`lint` and `missing` help most when they run without anyone thinking of it: on every change, and every night.
[ADR-0008](0008-missing-warns-about-an-expiry-stored-in-the-vault.md) already notes that nobody is told
unless something runs `missing`. To run them in CI a repository has to pick the archive for its platform,
download it, check it and unpack it. One repository that does this carries a script of 52 lines with a
checksum for each platform, and stayed on v0.1.0 while v0.4.0 was out. How does a CI job get wellhead?

## Decision Drivers

- One line to add, and one line for an update tool to change.
- The version that runs is the version that is pinned, also when the pin is a commit.
- The fewest moving parts, for us and for the job.

## Considered Options

- A composite action that installs the release it is pinned to.
- A container image with the CLI.
- An example script in the documentation.

## Decision Outcome

Chosen option: "a composite action that installs the release it is pinned to", because it adds nothing to
publish: the action is a file in the tag that a release already makes.

- `action.yml` runs `scripts/install-release.sh`, which puts the CLI on the `PATH`. The job runs the
  commands itself, so a new flag needs no new input.
- The release is the tag the action is pinned to. A pinned commit is looked up among the tags. Anything else,
  such as a branch, is refused, and the `version` input overrides it.
- The archive must match `checksums.txt` of the same release.

### Consequences

- Good, because an update tool that knows GitHub Actions updates wellhead without a rule of its own.
- Bad, because the checksums come from the same release as the archive. They catch a damaged download, not a
  release that was replaced. The signature is not checked, because that needs cosign on the runner.
- Bad, because each job downloads the archive again.
- Bad, because a pinned commit costs a request to list the tags.

### Confirmation

- `scripts/test-install-release.sh`, a step of `mise run verify`, installs by tag, commit and input from a
  fake release. It fails when a branch, an unknown commit, a missing checksum or a wrong checksum is accepted.
- The `action` CI job runs the action on Linux and macOS against a published release, and lints with it.

## Pros and Cons of the Options

### A container image

- Good, because a digest pins every byte.
- Bad, because it is one more thing to build, sign and update, and a job that runs in a container of its own
  cannot use it without Docker.

### An example script

- Good, because it needs nothing from this repository.
- Bad, because every repository keeps a copy, and its checksums, up to date by hand.

## More Information

- 2026-12-26: accepted. Reopen it when a job needs the signature checked, or when a CI system without actions
  asks for wellhead.
