<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/lockup-horizontal-night.svg">
    <img src="docs/brand/lockup-horizontal.svg" alt="wellhead" height="64">
  </picture>
</h1>

<p align="center">
  Find the secrets your Helm chart needs and your vault does not have, before you install.<br>
  For <a href="https://external-secrets.io/">External Secrets Operator</a> (ESO) with HashiCorp Vault or OpenBao.
</p>

<p align="center">
  <a href="https://github.com/wellhead-dev/wellhead/releases/latest"><img src="https://img.shields.io/github/v/release/wellhead-dev/wellhead?label=release&color=0F58EA" alt="Latest release"></a>
  <a href="https://github.com/wellhead-dev/wellhead/actions/workflows/ci.yml"><img src="https://github.com/wellhead-dev/wellhead/actions/workflows/ci.yml/badge.svg?branch=development" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-0F58EA" alt="License: Apache-2.0"></a>
</p>

<p align="center">
  <a href="#install">Install</a> ·
  <a href="docs/try-it.md">Try it on your laptop</a> ·
  <a href="docs/commands.md">Commands</a> ·
  <a href="docs/annotations.md">Annotations</a> ·
  <a href="docs/index.md">All docs</a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/brand/overview-night.svg">
    <img src="docs/brand/overview.svg" width="640" alt="In your chart: the username and password of shop/database, and everything at shop/registry. In your vault: only the username. The rest is missing.">
  </picture>
</p>

An `ExternalSecret` tells the cluster which vault path to read. It does not put a value there. wellhead reads
the ExternalSecrets in your manifests, looks up each path and field in your vault, and lists what is not
there yet:

```sh
helm template my-chart | wellhead missing --mount vault=secret -
```

```text
EXTERNALSECRET  ORIGIN  PATH                  FIELD     STATE    DETAIL
shop/database   -       secret/shop/database  password  missing  no wellhead.dev/origin annotation
shop/registry   -       secret/shop/registry  *         missing  no wellhead.dev/origin annotation
3 fields: 2 missing, 0 rejected, 0 unknown, 1 ok
2 ExternalSecrets in the manifests, 0 not checked
```

It works on the charts you have today, without a cluster and without changes to your manifests. The exit
status is 1 when something is missing, so it can stop a CI job.

## Install

With Go:

```sh
go install github.com/wellhead-dev/wellhead/cmd/wellhead@latest
```

<details>
<summary><b>Without Go:</b> download the newest release for Linux or macOS and check its checksum</summary>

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

</details>

Then tell wellhead where your vault is, and run the command above on your own chart:

```sh
export VAULT_ADDR=https://vault.example.com VAULT_TOKEN=...
```

In `--mount vault=secret`, `vault` is the name of the store your ExternalSecrets refer to and `secret` is the
KV mount it reads.

### Try it

No vault at hand? [This tour](docs/try-it.md) downloads wellhead, starts a throwaway vault on your own machine
and finds what is missing in the picture above. It needs no cluster.

### Or let your coding agent do it

This repository has an [agent skill](skills/wellhead/SKILL.md) for Claude Code, Codex, Cursor and other agents
that read skills. In the repository with your chart:

```sh
npx skills add wellhead-dev/wellhead
```

Then ask: "Use wellhead to find the secrets my chart is missing." The agent installs the CLI, runs `missing`,
writes the annotations and gives you the `wellhead seed` command. You enter the values in your own terminal. The
skill tells the agent never to ask for a value and never to run `seed`.

## Fill the gap, and test the value first

Say on the ExternalSecret where the value comes from:

```yaml
metadata:
  name: mail
  namespace: shop
  annotations:
    wellhead.dev/origin: provided
    wellhead.dev/purpose: Sends order confirmations.
    wellhead.dev/how: Mail provider, API keys, create one for the shop.
    wellhead.dev/verify: http
    wellhead.dev/verify.http.url: https://api.mail.example/v1/me
    wellhead.dev/verify.http.auth: bearer:api_key
```

`wellhead seed` shows that to the person who has the key, and tries the key before it writes it. Here someone
pastes the wrong one:

```text
$ wellhead seed shop/mail
shop/mail (provided)
  Sends order confirmations.
  Mail provider, API keys, create one for the shop.
api_key for secret/shop/mail (hidden):
  http: rejected: https://api.mail.example/v1/me refuses it (HTTP 401)
wellhead: rejected; nothing written
```

And then the right one:

```text
api_key for secret/shop/mail (hidden):
  http: accepted: GET https://api.mail.example/v1/me answered HTTP 200
  wrote api_key to secret/shop/mail (version 1)
  shop/mail is Ready
```

There are [checks](docs/verifiers.md) for GitHub, GitLab, Slack and Cloudflare tokens, for any HTTP endpoint,
and for a format. [Annotations](docs/annotations.md) lists every key.

## All commands

| When | Use | What happens | Annotations |
| --- | --- | --- | --- |
| Before you install | [`missing`](docs/commands.md#wellhead-missing) | Lists the fields the vault does not hold | Not needed |
| Someone has to enter a value | [`seed`](docs/commands.md#wellhead-seed) | Asks for it, tests it, writes it to the vault | Needed |
| In CI | [`lint`](docs/commands.md#wellhead-lint) | Fails when an ExternalSecret does not say where its value comes from | Checked |
| In the cluster | [Admission policy](docs/commands.md#admission-policy) | Warns about the same rules, or denies when you turn that on | Checked |
| For other tools | [`inventory`](docs/commands.md#wellhead-inventory) | Lists the vault paths your manifests read, as a table, JSON or a Markdown page | Not needed |

## What it can see and change

- `missing` uses your own vault token and only reads. It needs `read` on the paths your ExternalSecrets name,
  for example `path "secret/data/shop/*" { capabilities = ["read"] }`. It prints field names, never values.
- `seed` writes only the vault paths of the ExternalSecret you name, then asks ESO to sync it. It sends a
  value to your vault and to the service in the `verify` annotation, and nowhere else.
- `lint` and `inventory` read files and make no network calls.
- There is no telemetry.
- Release checksums are signed, and every archive has an SBOM. See
  [verify a download](docs/releasing.md#verify-a-download).

## Is it for you?

**Yes**, if you use ESO with Vault or OpenBao (KV version 2), and people have to
bring some of the values: API keys, tokens, registry logins.

**Not yet**, if your secrets are in AWS, Google Cloud or Azure. `lint`, `inventory` and the admission policy
work with any ESO store, but `missing` and `seed` do not.

**No**, if you want secrets rotated for you. `missing` shows a value as expiring 14 days before
its stored date, and `seed --rotate` asks a person for the new one.

ESO itself reports a missing value only after the install, and its status stops at the first `data[]` entry
that fails. Other tools do part of this:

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
