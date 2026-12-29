# Architecture Decision Records

Decisions that outlive the change that prompted them are recorded here, in
[MADR 4.0](https://adr.github.io/madr/) with two local rules:

1. **Supersession is append-only.** An accepted record's `status:` is never flipped. A new record
   carries `supersedes: NNNN` in its front matter, and the table below shows the current view. Files
   are never renamed and numbers are never reused. A record's own history is appended, dated, under
   *More Information*.
2. **Every record says how it is checked.** A `### Confirmation` section names the test, CI job or
   script that fails when the decision is not followed. A decision that can change carries
   `review-by:` and names what would reopen it.

Evidence stays out of the record: research goes in `docs/research/YYYY-MM-DD-<topic>.md` and is linked.

## Records

| No. | Decision | Status |
| --- | --- | --- |
| [0001](0001-an-externalsecret-declares-where-its-value-comes-from.md) | An ExternalSecret declares where its value comes from (spec v1alpha1) | accepted |
| [0002](0002-the-cli-evaluates-the-admission-cel-and-talks-plain-http.md) | The CLI evaluates the admission CEL itself and talks plain HTTP | accepted |
| [0003](0003-the-policy-pack-is-a-native-validatingadmissionpolicy-with-an-optional-kyverno-policy.md) | The policy pack is a native ValidatingAdmissionPolicy, with an optional Kyverno policy | accepted |
| [0004](0004-semantic-release-cuts-tags-and-goreleaser-publishes-them.md) | semantic-release cuts tags, GoReleaser and Helm publish them, signed keylessly | accepted |
| [0005](0005-seed-writes-without-reading-from-metadata-and-a-field-record.md) | seed writes without reading, from metadata and a field record | accepted |
| [0006](0006-inventory-lists-vault-paths-from-manifests-as-versioned-json.md) | wellhead inventory lists the vault paths from manifests on disk, as versioned JSON | accepted |
| [0007](0007-purpose-says-what-a-value-is-for-and-lint-can-require-it.md) | wellhead.dev/purpose says what a value is for, and lint can require it | accepted |
| [0008](0008-missing-warns-about-an-expiry-stored-in-the-vault.md) | wellhead missing warns about an expiry stored in the vault | accepted |
| [0011](0011-missing-reads-manifests-or-standard-input-instead-of-a-cluster.md) | wellhead missing reads manifests or standard input instead of a cluster | accepted |
| [0012](0012-releases-are-cut-by-upstream-packages-locked-in-this-repository.md) | Releases are cut by upstream packages locked in this repository | accepted |
| [0013](0013-the-website-is-static-files-in-this-repository-on-github-pages.md) | The website is static files in this repository, on GitHub Pages | superseded by 0020 |
| [0014](0014-missing-can-fail-on-an-expiry-and-print-json.md) | wellhead missing can fail on an expiry, and print JSON | accepted |
| [0015](0015-missing-selects-by-workload-label-and-store.md) | wellhead missing selects by workload, label and store | accepted |
| [0016](0016-seed-reads-manifests-and-fills-everything-that-is-missing.md) | wellhead seed reads manifests, and fills everything that is missing in one run | accepted |
| [0017](0017-inventory-says-how-to-renew-a-value-and-prints-a-list-people-can-read.md) | wellhead inventory says how to renew a value and prints a list people can read | accepted |
| [0018](0018-a-vault-path-without-an-externalsecret-is-declared-in-one-that-is-not-applied.md) | A vault path without an ExternalSecret is declared in one that is not applied | accepted |
| [0019](0019-ci-installs-wellhead-with-an-action-that-names-its-own-release.md) | CI installs wellhead with an action that names its own release | accepted |
| [0020](0020-the-website-is-served-by-a-cloudflare-worker.md) | The website is served by a Cloudflare Worker | accepted |
| [0021](0021-an-agent-skill-does-everything-except-enter-the-values.md) | An agent skill does everything except enter the values | accepted |
| [0022](0022-the-website-runs-wellhead-in-the-browser.md) | The website runs wellhead in the browser | accepted |
| [0023](0023-wellhead-without-a-command-shows-the-next-step.md) | wellhead without a command shows the next step | accepted |
| [0024](0024-the-website-is-tested-in-every-browser-engine-and-has-speed-budgets.md) | The website is tested in every browser engine and has speed budgets | accepted |
| [0025](0025-cloudflare-measures-how-fast-the-website-is-for-visitors.md) | Cloudflare measures how fast the website is for visitors | accepted |
| [0026](0026-the-website-goes-to-staging-first-and-live-with-a-stable-release.md) | The website goes to staging first, and live with a stable release | accepted |
