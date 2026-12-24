# wellhead

Which secrets are missing, before you install?

```sh
helm template my-chart | wellhead missing --mount vault=secret -
```

```text
EXTERNALSECRET  ORIGIN  PATH                  FIELD     STATE    DETAIL
shop/database   -       secret/shop/database  password  missing  no wellhead.dev/origin; nobody knows who writes it
shop/registry   -       secret/shop/registry  *         missing  no wellhead.dev/origin; nobody knows who writes it
3 fields: 2 missing, 0 rejected, 0 unknown, 1 ok
2 ExternalSecrets in the manifests, 0 not checked
```

`wellhead missing` reads the [External Secrets Operator](https://external-secrets.io/) `ExternalSecret`s in
your manifests, looks each path and field up in your vault, and lists what is not there. It needs no
cluster and no changes to your manifests, and it never prints a value. The exit status is 1 when something
is missing, so it can stop a CI job.

When you want more than the list, annotate an ExternalSecret with where its value comes from. Then
`wellhead seed` can ask a person for the value and test it before it is written, and `wellhead lint` and an
admission policy can require the annotations.

**Status: alpha.** The annotation spec is `v1alpha1` and may change before v1.
[Releases](https://github.com/wellhead-dev/wellhead/releases) lists what each version changed.

| Part | Works with | Needs annotations |
| --- | --- | --- |
| `wellhead missing` | Vault and OpenBao, KV version 2 | No |
| `wellhead inventory` | ExternalSecrets on any store | No |
| `wellhead seed` | Vault and OpenBao, KV version 2 | Yes |
| `wellhead lint` and the admission policy | ExternalSecrets on any store | They check them |

## Try it

You need Linux or macOS and `curl`. No cluster, and no vault of your own: the second step starts a
throwaway one. Download the newest release into an empty directory and check it against its checksum:

```sh
mkdir wellhead-try && cd wellhead-try
sha256() { if command -v shasum >/dev/null; then shasum -a 256 "$@"; else sha256sum "$@"; fi; }
url="$(curl -fsSLI -o /dev/null -w '%{url_effective}' https://github.com/wellhead-dev/wellhead/releases/latest)"
version="${url##*/v}"
os="$(uname -s | tr '[:upper:]' '[:lower:]')"
arch="$(uname -m | sed -e 's/x86_64/amd64/' -e 's/aarch64/arm64/')"
archive="wellhead_${version}_${os}_${arch}.tar.gz"
curl -fsSLO "https://github.com/wellhead-dev/wellhead/releases/download/v${version}/${archive}"
curl -fsSLO "https://github.com/wellhead-dev/wellhead/releases/download/v${version}/checksums.txt"
grep " ${archive}\$" checksums.txt | sha256 -c - && tar -xzf "$archive" wellhead
./wellhead version
```

Start an [OpenBao](https://openbao.org/) development server (a 75 MB download). It listens on your own
machine only and keeps everything in memory. Put one username in it:

```sh
bao="openbao_2.7.4_${os}_${arch}.tar.gz"
curl -fsSLO "https://github.com/openbao/openbao/releases/download/v2.7.4/${bao}"
curl -fsSL -o openbao-checksums.txt https://github.com/openbao/openbao/releases/download/v2.7.4/checksums.txt
grep " ${bao}\$" openbao-checksums.txt | sha256 -c - && tar -xzf "$bao" bao
export VAULT_ADDR=http://127.0.0.1:18200 VAULT_TOKEN=root
./bao server -dev -dev-no-store-token -dev-root-token-id=root -dev-listen-address=127.0.0.1:18200 >bao.log 2>&1 &
for _ in 1 2 3 4 5 6 7 8 9 10; do ./bao status >/dev/null 2>&1 && break; sleep 1; done
./bao kv put secret/shop/database username=shop
```

Write two ordinary ExternalSecrets and ask what is missing:

```sh
cat > shop.yaml <<'EOF'
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: database
  namespace: shop
spec:
  secretStoreRef: { kind: ClusterSecretStore, name: vault }
  data:
    - { secretKey: username, remoteRef: { key: shop/database, property: username } }
    - { secretKey: password, remoteRef: { key: shop/database, property: password } }
---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: registry
  namespace: shop
spec:
  secretStoreRef: { kind: ClusterSecretStore, name: vault }
  dataFrom:
    - extract: { key: shop/registry }
EOF
./wellhead missing --mount vault=secret shop.yaml
```

That prints the table at the top of this page, and the exit status is 1. The database has a username but no
password, and nothing was ever written for the registry. `*` means the ExternalSecret takes every field at
the path, so wellhead cannot know their names yet.

### Say where a value comes from

"Nobody knows who writes it" is what the annotations solve. Describe the registry login, and ask again:

```sh
cat > registry.yaml <<'EOF'
apiVersion: external-secrets.io/v1
kind: ExternalSecret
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
    wellhead.dev/lifetime: 365d
spec:
  refreshInterval: "0"
  secretStoreRef: { kind: ClusterSecretStore, name: vault }
  target: { name: registry }
  dataFrom:
    - extract: { key: shop/registry }
EOF
./wellhead missing --mount vault=secret registry.yaml
./wellhead lint registry.yaml
```

```text
EXTERNALSECRET  ORIGIN    PATH                  FIELD     STATE    DETAIL
shop/registry   provided  secret/shop/registry  username  missing  once applied: wellhead seed shop/registry
shop/registry   provided  secret/shop/registry  password  missing  once applied: wellhead seed shop/registry
2 fields: 2 missing, 0 rejected, 0 unknown, 0 ok
1 ExternalSecrets in the manifests, 0 not checked
1 ExternalSecrets checked against spec v1alpha1, 0 violations
```

`wellhead seed` uses the same annotations to ask a person for the username and password, and tries them on
the registry before it writes them. `wellhead lint` reports an ExternalSecret without them, such as the two
in `shop.yaml`.

Stop the throwaway vault when you are done:

```sh
kill $!
unset VAULT_ADDR VAULT_TOKEN
```

### On your own charts

Point wellhead at your own vault and pipe a rendered chart into it. The token needs `read` on the data
paths. If it may only read metadata, add `--write-only`: absent paths are still found, and fields that
wellhead did not write itself show as `unknown`.

```sh
export VAULT_ADDR=https://vault.example.com VAULT_TOKEN=...
helm template my-chart | wellhead missing --mount vault=secret -
```

In `--mount vault=secret`, `vault` is the name of the `SecretStore` or `ClusterSecretStore` your
ExternalSecrets refer to, and `secret` is the KV mount it reads. Leave it out when the store is in the same
manifests. Plain YAML works too: `wellhead missing kubernetes/`.

To keep the CLI, run `sudo install wellhead /usr/local/bin/`. With Go you can use
`go install github.com/wellhead-dev/wellhead/cmd/wellhead@latest` instead; that build reports its version
as `dev`. To check the signature as well as the checksum, see
[verify a download](docs/releasing.md#verify-a-download).

## Why

ESO copies values out of a vault. Nothing records how a value gets into the vault, so:

- a value a person must provide can sit unseeded for days while a fail-soft consumer logs
  "not present yet; skipping";
- which values a person must bring, and where to get them, lives in comments and runbooks that nothing
  checks;
- ESO's status stops at the first failing `data[]` entry and hides the rest.

Other tools do part of this:

- [Phalanx](https://github.com/lsst-sqre/phalanx) and
  [Validated Patterns](https://github.com/validatedpatterns/docs) come closest. Each declares its secrets,
  finds the missing ones and fills them, inside its own platform and in a file next to the manifests.
- [SecretSpec](https://github.com/cachix/secretspec) and [Varlock](https://github.com/dmno-dev/varlock)
  describe what an application needs, not how a value gets into the vault behind an ExternalSecret.
- ESO [generators](https://external-secrets.io/latest/guides/generator/) create random values in the cluster.
  They do not help with a value a person has to bring.

wellhead puts the declaration on the ExternalSecret itself, tests a value before writing it, and applies
the same rules in CI and at admission.

## The spec

| Annotation | Value |
| --- | --- |
| `wellhead.dev/origin` | **Required.** `provided` (a person supplies it), `preserve` (provided or generated once, never regenerated), `rolled` (provided once, then a controller rotates it), `minted` (a controller in the cluster writes it), `projected` (another ExternalSecret seeds the path) |
| `wellhead.dev/purpose` | What the value is for and what stops working without it, one paragraph. Optional; `wellhead lint --require-purpose` asks for it when a person enters the value |
| `wellhead.dev/how` | Where a person gets the value, one paragraph. Required for `provided`, `preserve`, `rolled` |
| `wellhead.dev/docs` | An `https://` URL |
| `wellhead.dev/fields` | Field names at the path, space-separated; needed with `dataFrom.extract` |
| `wellhead.dev/plain` | Fields shown while typed |
| `wellhead.dev/generate` | Fields that may be left empty to generate; a typed value is asked twice |
| `wellhead.dev/verify` | Checks: `http`, `format`, `github-app`, `github-token`, `gitlab-token`, `slack-bot-token`, `cloudflare-token`, `x-...`, or `none` as a reviewed exception. Required when a person enters the value |
| `wellhead.dev/verify.<kind>.<param>` | A parameter of a check ([verifiers](docs/verifiers.md)) |
| `wellhead.dev/expires` | Expiry of the current value, `YYYY-MM-DD` |
| `wellhead.dev/lifetime` | Lifetime of a freshly issued value: `36h`, `90d`, `12w` |
| `wellhead.dev/rotate-on-compromise` | `"true"` or `"false"` |

Values are flat strings because admission CEL cannot parse JSON inside an annotation. The rules
(WH001 to WH015) and the reasoning are in
[ADR-0001](docs/adrs/0001-an-externalsecret-declares-where-its-value-comes-from.md); `purpose` was added
by [ADR-0007](docs/adrs/0007-purpose-says-what-a-value-is-for-and-lint-can-require-it.md), and a chart or
CLI from before it reports the key as unknown (WH013), so upgrade both before you use it.

[Say where a value comes from](#say-where-a-value-comes-from) has a complete example.

## Use it

Find what the vault does not hold, reading every path and field from the vault itself. Without arguments
`missing` takes the ExternalSecrets from the cluster; with manifests, or `-` for standard input, it needs no
cluster:

```sh
export VAULT_ADDR=https://vault.example.com VAULT_TOKEN=...   # or BAO_ADDR and BAO_TOKEN
helm template my-chart | wellhead missing --mount vault=secret -
wellhead missing            # add --verify to run each check on the values that exist
```

`--mount STORE=MOUNT` gives the KV version 2 mount of a store the manifests do not include. `missing` exits 2
when it knows no mount for an ExternalSecret, rather than leaving it out quietly. `--namespace` is also the
namespace of every manifest that names none. The reasoning is in
[ADR-0011](docs/adrs/0011-missing-reads-manifests-or-standard-input-instead-of-a-cluster.md).

`missing` also shows a value as `expiring` when the `expires` stored next to it is less than 14 days away,
and as `expired` after that. This is a warning and does not change the exit status.

Lint manifests in CI; the exit status is 1 when a rule is broken. Render Helm charts first:

```sh
wellhead lint kubernetes/
helm template my-chart > rendered.yaml && wellhead lint rendered.yaml
```

Add `--require-purpose` to also report every `provided`, `preserve` or `rolled` ExternalSecret without a
`wellhead.dev/purpose`. The admission policy never asks for one.

List the vault paths the ExternalSecrets read, from the same manifests, for a tool that writes vault
policies or tracks owners. It needs no cluster and no vault; the mount comes from a `SecretStore` or
`ClusterSecretStore` found under the same paths, or is `null`:

```sh
wellhead inventory --origin provided -o json kubernetes/ | jq '.items[].paths[]'
```

The JSON carries `specVersion`; its shape is in
[ADR-0006](docs/adrs/0006-inventory-lists-vault-paths-from-manifests-as-versioned-json.md). Each item also
has the `purpose`, so the same file can say what every secret does:

```sh
wellhead inventory -o json kubernetes/ | jq -r '.items[] | "\(.namespace)/\(.name): \(.purpose // "no purpose given")"'
```

Seed one ExternalSecret. wellhead shows `purpose` and `how`, asks each missing field without echo
(`plain` fields are shown), runs the checks, writes with check-and-set, records `seeded-by`, `seeded-at` and
`expires` as KV custom metadata, then forces ESO to sync and waits for Ready:

```sh
wellhead seed apps/registry
wellhead seed apps/github-app private_key=@./app.pem   # a file, read once; values never go on argv
```

Next to those keys `seed` keeps a field record: `seeded-fields`, the top-level field names at the path
after its write, and `seeded-version`, the KV version that write made. The record counts only while
`seeded-version` is the path's current version.

`--rotate` asks every field again. To replace one value and keep the rest, name it with `--field`, which can
be repeated:

```sh
wellhead seed --rotate --field api_key apps/payments
```

The other fields stay as they are and the checks run on the new and the kept values together. The write
updates `seeded-by`, `seeded-at` and `expires` like any other. There is one `expires` for the whole path, so
a `lifetime` counts again from this write, also for the values that stayed. A name the ExternalSecret does
not read is an error that lists the names it does read.

A person who may put a value in the vault but not read it back can seed too, with a policy like this
one:

```hcl
path "secret/data/payments/stripe"     { capabilities = ["create", "patch"] }
path "secret/metadata/payments/stripe" { capabilities = ["read", "update"] }
```

On a denied read, `seed` and `missing` decide from the path's metadata and the field record, create an
absent path, and write only the asked fields with a check-and-set `PATCH`, so fields they cannot read
are kept. Pass `--write-only` to skip the read and the denied request it leaves in the audit log.

Without read access `seed` asks only the fields a current record lacks, refuses a live path without a
current record unless `--rotate` is given, and never writes over a `preserve` or `rolled` value it
cannot see. `missing` reports such fields as `unknown`, which does not change its exit status. Writing
over a deleted or destroyed version also needs `update` on the data path. `--rotate --field` patches only
the fields you name, but a check that also needs another field cannot decide then: wellhead asks whether to
write anyway, or writes nothing when there is no terminal. The reasoning is in
[ADR-0005](docs/adrs/0005-seed-writes-without-reading-from-metadata-and-a-field-record.md).

Install the admission policy (Kubernetes 1.30 or newer, Helm 3.8 or newer). It warns and audits by
default:

```sh
helm install wellhead oci://ghcr.io/wellhead-dev/charts/wellhead
# once every ExternalSecret is annotated:
helm upgrade wellhead oci://ghcr.io/wellhead-dev/charts/wellhead --set 'admissionPolicy.validationActions={Deny}'
```

Chart 0.2.0 and older report `wellhead.dev/purpose` as an unknown annotation (WH013), and there is no
0.3.0 chart. `helm show chart oci://ghcr.io/wellhead-dev/charts/wellhead` shows the version you get.

Set `kyverno.enabled=true` (and `admissionPolicy.enabled=false`) for a Kyverno `ValidatingPolicy`
with background PolicyReports instead.

## Get help

Ask a question or report a bug in [GitHub Issues](https://github.com/wellhead-dev/wellhead/issues). Report a
vulnerability privately, as [SECURITY.md](SECURITY.md) says.

## Develop

Install [mise](https://mise.jdx.dev/) first.

```sh
mise run setup     # pinned toolchain
mise run verify    # gofmt, vet, build, test, golangci-lint, helm lint, offline policy fixtures, actionlint
mise run admission # the fixtures against the cluster in your current context
```

Start at [docs/index.md](docs/index.md). Contributions: [CONTRIBUTING.md](CONTRIBUTING.md).

## License

Code: [Apache-2.0](LICENSE). Documentation: [CC-BY-4.0](LICENSES/CC-BY-4.0.txt).
