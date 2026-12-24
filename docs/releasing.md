# Releasing

wellhead is versioned by [semantic-release](https://semantic-release.gitbook.io/) from Conventional
Commits ([ADR-0004](adrs/0004-semantic-release-cuts-tags-and-goreleaser-publishes-them.md)).

| Branch | Cuts | Example |
| --- | --- | --- |
| `development` (trunk; pull requests land here) | a release candidate on every releasable merge | `v0.1.0-rc.1` |
| `main` | a stable release when `development` is promoted to it | `v0.1.0` |

`feat` cuts a minor, `fix`, `perf`, `refactor`, `revert` and dependency bumps cut a patch; `docs`,
`test`, `ci` and `chore` cut nothing. A breaking change cuts a minor until wellhead releases v1. Releases are
tags only: nothing is committed back.

[.releaserc.cjs](../.releaserc.cjs) holds these rules, and
[scripts/release](../scripts/release/package.json) locks the toolchain that applies them
([ADR-0012](adrs/0012-releases-are-cut-by-upstream-packages-locked-in-this-repository.md)).
`mise run release-test` cuts fixture releases with both, without touching GitHub. CI refuses a pull request
with a commit whose header is not `<type>(<scope>): <subject>`, because semantic-release would leave it out.

## Before the first release: the seed tag

semantic-release makes its first release `1.0.0` whatever the commits say. To start at `v0.1.0`, a
maintainer pushes a `v0.0.0` tag on the root commit once, before the first merge to `development`:

```sh
git tag v0.0.0 "$(git rev-list --max-parents=0 HEAD)"
git push origin v0.0.0
```

The first release's notes then cover the whole history up to it, once.

## What a release publishes

The `Release` workflow runs semantic-release and hands the new tag to `Publish`, which runs two jobs side
by side. Each runs `mise run verify` on the tag first.

- `binaries` builds `wellhead` for linux and darwin on amd64 and arm64 with GoReleaser, writes
  `checksums.txt` and an SPDX SBOM per archive, signs `checksums.txt` keylessly
  (`checksums.txt.sigstore.json`), and attaches everything to the GitHub release.
- `chart` packages the chart at the tag's version, pushes it to
  `oci://ghcr.io/wellhead-dev/charts/wellhead` and signs it by digest. GHCR can answer `not found` for a
  manifest it has just accepted, so [push-chart.sh](../scripts/push-chart.sh) then pushes again, at most
  10 times, 15 seconds apart. Any other refusal stops the job at once, with Helm's error in the log.

## Repair a failed publish

Use "Re-run failed jobs" on the failed run. It repeats only the job that failed, with the workflow and
push script of that run's commit.

When the run is too old to repeat, or the repair needs a newer workflow, run `Publish` by hand with the
tag and only the part that is missing:

```sh
gh workflow run publish.yml --ref development -f tag=v0.1.0 -f artifacts=chart
```

- `artifacts=binaries` stops when the release already holds one of its files, because GoReleaser does not
  replace a published file. If an upload stopped halfway, delete that release's files first, then repeat it.
- `artifacts=chart` pushes the version again. Use it only for a version that is missing or unsigned: a
  chart that is already published would get a new digest.
- The tag supplies the chart and the toolchain; the workflow's own commit supplies the push script, so a
  tag from before the script existed can be repaired too.

## Verify a download

```sh
cosign verify-blob checksums.txt \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github.com/wellhead-dev/wellhead/\.github/workflows/publish\.yml@' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --ignore-missing -c checksums.txt

cosign verify ghcr.io/wellhead-dev/charts/wellhead:0.1.0 \
  --certificate-identity-regexp '^https://github.com/wellhead-dev/wellhead/\.github/workflows/publish\.yml@' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```
