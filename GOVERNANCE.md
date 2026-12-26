# Governance

wellhead has one maintainer today. This page says how decisions are made now; it changes, by its own
rules, as people join.

## Roles

| Role | Who | What they can do |
| --- | --- | --- |
| Contributor | Anyone who opens an issue, a pull request or a review | Propose and review anything |
| Maintainer | Listed in [MAINTAINERS.md](MAINTAINERS.md) | Merge, release, and hold the project's accounts |

Maintainers are also the security response team ([SECURITY.md](SECURITY.md)) and the code of conduct
responders ([CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md)).

## How decisions are made

| Decision | Where | Who decides |
| --- | --- | --- |
| A code or documentation change | A pull request against `development` | A maintainer who did not write it. While there is one maintainer, that maintainer merges their own change once CI passes. |
| A change to the spec or another architectural decision | A new ADR in [docs/adrs/](docs/adrs/README.md), proposed in a pull request | Maintainers by lazy consensus over seven days |
| A stable release | Promoting `development` to `main` | A maintainer |
| Adding a maintainer | A public nomination issue, then a pull request to MAINTAINERS.md | The maintainers, once the nomination has been open seven days |
| Changing this page | A pull request open for at least seven days | The maintainers |

Lazy consensus: a proposal stands when no maintainer objects during its comment period. With two or
more maintainers, any maintainer may call a vote instead; a majority of maintainers decides.

## Continuity

wellhead's maintainer is today the only owner of the `wellhead-dev` GitHub organisation. Nobody else can
grant access, publish a release or answer a private security report. Who takes over is open. The project
names no successor who has not agreed to it in public.

### What the project holds

| Asset | Where it lives | If the maintainer disappears |
| --- | --- | --- |
| Source and history | [wellhead-dev/wellhead](https://github.com/wellhead-dev/wellhead), public, Apache-2.0 | Every clone keeps working, and anyone may fork. |
| The `wellhead-dev` organisation and its rulesets | GitHub; one owner | Nobody else can administer it. |
| Binaries, checksums and SBOMs | [GitHub releases](https://github.com/wellhead-dev/wellhead/releases) | Published versions stay available while the organisation exists. No new versions appear. |
| Helm chart | `ghcr.io/wellhead-dev/charts/wellhead` | The same as the binaries. |
| Go module | `github.com/wellhead-dev/wellhead` | Versions the Go module proxy has cached stay fetchable. New versions need the repository. |
| Signing identity | No key exists. The identity is `.github/workflows/publish.yml` in this repository, through GitHub Actions OIDC ([releasing](docs/releasing.md#verify-a-download)) | Published signatures stay verifiable. A fork signs as itself, and people who verify it have to change the identity they check. |
| The name `wellhead.dev` | The prefix of every annotation. wellhead never connects to it. The domain is registered and its DNS is at Cloudflare; this page does not record yet who holds it | Installed copies and annotated manifests keep working. If the registration lapses, someone else can take the domain. |
| The website | A Cloudflare Worker in the account that holds the `wellhead.dev` zone, deployed from `development` by Cloudflare's GitHub app. In this organisation the app is installed on this repository only, with write access to code, administration, checks, deployments and pull requests, which the app does not let you narrow. Its deploy token is made and kept by Cloudflare ([ADR-0020](docs/adrs/0020-the-website-is-served-by-a-cloudflare-worker.md)). Loading times of visitors go to Cloudflare Web Analytics in the same account ([ADR-0025](docs/adrs/0025-cloudflare-measures-how-fast-the-website-is-for-visitors.md)) | The site stays up while that account exists. The files in [site/](site/index.html) work on any static host. |
| Renovate app `wellhead-dev-renovate` | A GitHub App of the organisation. [A workflow in this repository](.github/workflows/renovate.yml) runs it every hour with the policy in [renovate.json5](renovate.json5), which uses only presets that ship with Renovate. No key is stored: the app has a workload federation policy that trusts that workflow on `development` | Updates continue until the policy is removed or GitHub disables the schedule, which it does after 60 days without activity in the repository. A scheduled run that fails opens an issue; a disabled schedule does not. |
| Release tooling | Packages of the public npm registry, locked in [scripts/release](scripts/release/package.json) and configured by [.releaserc.cjs](.releaserc.cjs) ([ADR-0012](docs/adrs/0012-releases-are-cut-by-upstream-packages-locked-in-this-repository.md)) | Releases keep working as long as the locked versions stay on the registry. |
| Private security advisories | GitHub; visible to organisation owners and repository admins | Nobody can read or answer them. |

A new account, app, domain or stored credential gets a row here in the same pull request that starts using
it. Accounts, apps and credentials belong to the project's organisation at each provider, never to a
person's own account, wherever the provider offers that.

### What happens and when

1. **While there is one maintainer**, the maintainer keeps their own account recoverable. The organisation
   requires two-factor authentication and accepts only secure methods, so no text messages.
2. **Within 30 days of a second maintainer joining**, they become an owner of the `wellhead-dev`
   organisation and of every other account in this table. Both maintainers check the table together and
   record the result in a public issue.
3. **Within 60 days of a second maintainer joining, and once a year after that**, the project runs a
   drill. For one day one maintainer uses none of their access. Another ships a release, answers a test
   security report and renews a credential, if the project holds one. A public issue records the date,
   what worked and what did not.
4. **Every January**, the maintainers check this table against the live settings and record the result in
   a public issue.
5. **When the maintainers are unavailable**, meaning no public activity from any of them and no answer to
   an issue that mentions them for 60 days, the project is stalled. Contributors may say so in an issue.
   Apache-2.0 lets anyone continue the code in a fork, with its own signing identity. wellhead under its
   own name cannot continue without someone who can administer `wellhead-dev`.

## Companies and users

Anyone may use, sell, host or support wellhead under the [Apache-2.0 licence](LICENSE). wellhead names
no estate, company or person that uses it in its code, documentation or defaults, and adds no feature
only one user can use. A pull request made for an employer or client says so.
