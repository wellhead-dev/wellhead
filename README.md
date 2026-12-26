<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/lockup-horizontal-night.svg">
    <img src="docs/brand/lockup-horizontal.svg" alt="wellhead" height="64">
  </picture>
</h1>

<p align="center">
  Find the secrets your Helm chart needs and your vault does not have, before you install.
</p>

<p align="center">
  <a href="https://github.com/wellhead-dev/wellhead/releases/latest"><img src="https://img.shields.io/github/v/release/wellhead-dev/wellhead?label=release&color=0F58EA" alt="Latest release"></a>
  <a href="https://github.com/wellhead-dev/wellhead/actions/workflows/ci.yml"><img src="https://github.com/wellhead-dev/wellhead/actions/workflows/ci.yml/badge.svg?branch=development" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-0F58EA" alt="License: Apache-2.0"></a>
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="docs/try-it.md">Try it without a vault</a> ·
  <a href="docs/commands.md">Commands</a> ·
  <a href="docs/annotations.md">Annotations</a> ·
  <a href="docs/index.md">All docs</a>
</p>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/brand/overview-night.svg">
  <img src="docs/brand/overview.svg" width="100%" alt="The chart asks for three things. The vault holds the username of shop/database. Its password and everything at shop/registry are missing.">
</picture>

wellhead reads the [External Secrets Operator](https://external-secrets.io/) (ESO) `ExternalSecret`s in your
manifests, looks up each path and field in Vault or OpenBao, and lists what is not there. It needs no
cluster and no changes to your manifests, and `missing` never prints a value.

## Quick start

Download the newest release for Linux or macOS and check it against its checksum:

```sh
sha256() { if command -v shasum >/dev/null; then shasum -a 256 "$@"; else sha256sum "$@"; fi; }
url="$(curl -fsSLI -o /dev/null -w '%{url_effective}' https://github.com/wellhead-dev/wellhead/releases/latest)"
version="${url##*/v}"
os="$(uname -s | tr '[:upper:]' '[:lower:]')"
arch="$(uname -m | sed -e 's/x86_64/amd64/' -e 's/aarch64/arm64/')"
archive="wellhead_${version}_${os}_${arch}.tar.gz"
curl -fsSLO "https://github.com/wellhead-dev/wellhead/releases/download/v${version}/${archive}"
curl -fsSLO "https://github.com/wellhead-dev/wellhead/releases/download/v${version}/checksums.txt"
grep " ${archive}\$" checksums.txt | sha256 -c - && tar -xzf "$archive" wellhead
sudo install wellhead /usr/local/bin/
```

With Go, `go install github.com/wellhead-dev/wellhead/cmd/wellhead@latest` works too; that build reports its
version as `dev`. To check the signature as well, see [verify a download](docs/releasing.md#verify-a-download).

Point wellhead at your vault and pipe a rendered chart into it:

```sh
export VAULT_ADDR=https://vault.example.com VAULT_TOKEN=...
helm template my-chart | wellhead missing --mount vault=secret -
```

```text
EXTERNALSECRET  ORIGIN  PATH                  FIELD     STATE    DETAIL
shop/database   -       secret/shop/database  password  missing  no wellhead.dev/origin annotation
shop/registry   -       secret/shop/registry  *         missing  no wellhead.dev/origin annotation
3 fields: 2 missing, 0 rejected, 0 unknown, 1 ok
2 ExternalSecrets in the manifests, 0 not checked
```

In `--mount vault=secret`, `vault` is the name of the store your ExternalSecrets refer to and `secret` is the
KV mount it reads. The exit status is 1 when something is missing, so it can stop a CI job.

### Try it

No cluster and no vault at hand? [This tour](docs/try-it.md) downloads wellhead, starts a throwaway vault on
your own machine and finds the two missing values from the picture.

## What it does, step by step

`missing` works on the manifests you have today. `seed`, `lint` and the admission policy use annotations
that say where a value comes from.

| When | Use | What happens | Annotations |
| --- | --- | --- | --- |
| Before you install | [`missing`](docs/commands.md#wellhead-missing) | Lists the fields the vault does not hold | Not needed |
| A value has to be entered | [`seed`](docs/commands.md#wellhead-seed) | Asks a person for it, tests it, then writes it to the vault | Needed |
| In CI | [`lint`](docs/commands.md#wellhead-lint) | Fails when an ExternalSecret does not say where its value comes from | Checks them |
| In the cluster | [Admission policy](docs/commands.md#admission-policy) | Warns about the same rules, or denies when you turn that on | Checks them |
| Any time | [`inventory`](docs/commands.md#wellhead-inventory) | Lists every vault path your manifests read, as a table or JSON | Not needed |

`missing` and `seed` work with Vault and OpenBao, KV version 2. The rest works with any ESO store.

## Say where a value comes from

Put the answer on the ExternalSecret itself:

```yaml
metadata:
  name: registry
  namespace: shop
  annotations:
    wellhead.dev/origin: provided
    wellhead.dev/purpose: Pulls the images of the shop. Without it new pods do not start.
    wellhead.dev/how: Registry, robot accounts, create one with pull rights on the shop project.
    wellhead.dev/fields: username password
    wellhead.dev/plain: username
    wellhead.dev/verify: http
    wellhead.dev/verify.http.url: https://registry.example.com/v2/
    wellhead.dev/verify.http.auth: basic:username:password
```

`missing` now names both fields and the command that fills them. `wellhead seed shop/registry` shows the
person `purpose` and `how`, asks for the username and password, and tries them on the registry before it
writes them.

There are [checks](docs/verifiers.md) for GitHub, GitLab, Slack and Cloudflare tokens, for any HTTP endpoint,
and for a format. Every annotation is in [the table](docs/annotations.md).

## Why

An ExternalSecret says which vault path to read. It has no field for how the value gets there. Where to get a
token, and who has to bring it, is then written in comments and runbooks, which `helm lint` does not read, and
a missing value shows up after the install.

Other tools do part of this:

- [Phalanx](https://github.com/lsst-sqre/phalanx) and
  [Validated Patterns](https://github.com/validatedpatterns/docs) come closest. Each declares its secrets,
  finds the missing ones and fills them, inside its own platform and in a file next to the manifests.
- [SecretSpec](https://github.com/cachix/secretspec) and [Varlock](https://github.com/dmno-dev/varlock)
  describe what an application needs, not how a value gets into the vault behind an ExternalSecret.
- ESO [generators](https://external-secrets.io/latest/guides/generator/) create random values in the cluster.
  They do not help with a value a person has to bring.

## Status

**Alpha.** The annotation spec is `v1alpha1` and may change before v1.
[Releases](https://github.com/wellhead-dev/wellhead/releases) lists what each version changed.

## Help and contributing

Ask a question or report a bug in [GitHub Issues](https://github.com/wellhead-dev/wellhead/issues). Report a
vulnerability privately, as [SECURITY.md](SECURITY.md) says. To work on wellhead, start with
[CONTRIBUTING.md](CONTRIBUTING.md).

## License

Code: [Apache-2.0](LICENSE). Documentation: [CC-BY-4.0](LICENSES/CC-BY-4.0.txt).
