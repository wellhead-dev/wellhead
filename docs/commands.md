# Commands

| Command | Use it to |
| --- | --- |
| [`wellhead missing`](#wellhead-missing) | find the fields the vault does not hold |
| [`wellhead seed`](#wellhead-seed) | ask a person for a value, test it and write it |
| [`wellhead lint`](#wellhead-lint) | check the annotations in CI |
| [`wellhead inventory`](#wellhead-inventory) | list the vault paths your ExternalSecrets read, and how to renew each value |
| [Admission policy](#admission-policy) | check the annotations in the cluster |

`missing` and `seed` work with Vault and OpenBao, KV version 2. The others work with an ExternalSecret on any
store.

## `wellhead`

Without a command, `wellhead` shows what it found on your machine and the command to run next:

```text
wellhead 0.6.0
Find the secrets your charts need and your vault does not have.

Commands
  missing    Find the values your vault does not have yet
  seed       Enter a value, test it and write it to the vault
  inventory  List every value, what it is for and how to renew it
  lint       Check that every ExternalSecret says where its value comes from

Your setup
  vault      https://vault.example.com
  cluster    dev

Next: see which values this chart is missing
  helm template . | wellhead missing -

Examples and flags: wellhead help COMMAND
```

It reads your environment, your kubeconfig and the current directory, and does not contact the vault or the
cluster. In CI, or when standard input is not a terminal, it prints the usage text and exits 2. The reasoning is
in [ADR-0023](adrs/0023-wellhead-without-a-command-shows-the-next-step.md).

## `wellhead missing`

Find what the vault does not hold, reading every path and field from the vault itself. Without arguments
`missing` takes the ExternalSecrets from the cluster; with manifests, or `-` for standard input, it needs no
cluster:

```sh
export VAULT_ADDR=https://vault.example.com VAULT_TOKEN=...   # or BAO_ADDR and BAO_TOKEN
helm template my-chart | wellhead missing --mount vault=secret -
wellhead missing            # add --verify to run each check on the values that exist
```

`--mount STORE=MOUNT` gives the KV version 2 mount of a store the manifests do not include. In
`--mount vault=secret`, `vault` is the name of the `SecretStore` or `ClusterSecretStore` and `secret` is the
mount. `missing` exits 2 when it knows no mount for an ExternalSecret. `--namespace` is also the namespace of every manifest that
names none. The reasoning is in
[ADR-0011](adrs/0011-missing-reads-manifests-or-standard-input-instead-of-a-cluster.md).

For a value that a person enters, `DETAIL` is the `seed` command that fills it. With manifests that command
reads the same paths. After standard input it says `FILE`: write the manifests to a file first, because
`seed` asks its questions there.

The token needs `read` on the data paths. If it may only read metadata, add `--write-only`: absent paths are
still found, and fields that wellhead did not write itself show as `unknown`.

`missing` also shows a value as `expiring` when the `expires` stored next to it is less than 14 days away,
and as `expired` after that. This is a warning and does not change the exit status, unless you ask for it:

```sh
wellhead missing --fail-on expiring --expiring-within 30d
```

| `--fail-on` | Also exits 1 when |
| --- | --- |
| `expiring` | a value is `expiring` or `expired` |
| `expired` | a value is `expired` |
| `unknown` | wellhead could not tell whether a field is there, as with a token that may only read metadata |

`-o json` prints the same rows for another tool. A value is never in it:

```json
{
  "specVersion": "v1alpha1",
  "counts": {"expired": 0, "expiring": 1, "missing": 0, "ok": 3, "rejected": 0, "unknown": 0},
  "items": [
    {
      "namespace": "shop",
      "name": "registry",
      "origin": "provided",
      "path": "secret/shop/registry",
      "field": "password",
      "state": "expiring",
      "detail": "expires 2027-01-08; wellhead seed --rotate shop/registry",
      "expires": "2027-01-08T00:00:00Z"
    }
  ],
  "notChecked": []
}
```

`items` leaves out what is `ok` unless you add `--all`; `counts` always has everything. `notChecked` says how
many ExternalSecrets were skipped, and why. The reasoning is in
[ADR-0014](adrs/0014-missing-can-fail-on-an-expiry-and-print-json.md).

To look at a part, select by workload, label or store:

```sh
wellhead missing --namespace shop --for deploy/shop   # the Secrets this Deployment uses
wellhead missing -l app=shop,tier!=test               # labels of the ExternalSecret
wellhead missing --store vault                        # repeatable
```

`--for` takes a Deployment, StatefulSet, DaemonSet, Job, CronJob or Pod, and reads which Secrets its pods use.
In the cluster that needs `get` on the workload, and no access to Secrets. Secrets that come from no
ExternalSecret are named on standard error and do not change the exit status. The flags also work on
manifests, as long as the workload is in them. The reasoning is in
[ADR-0015](adrs/0015-missing-selects-by-workload-label-and-store.md).

## `wellhead seed`

Seed one ExternalSecret. wellhead shows `purpose` and `how`, asks each missing field and shows
dots for what you type or paste (`plain` fields are shown), runs the checks, writes with check-and-set, records
`seeded-by`, `seeded-at` and `expires` as KV custom metadata, then forces ESO to sync and waits for Ready:

```sh
wellhead seed apps/registry
wellhead seed apps/github-app private_key=@./app.pem   # a file, read once; values never go on argv
```

Next to those keys `seed` keeps a field record: `seeded-fields`, the top-level field names at the path
after its write, and `seeded-version`, the KV version that write made. The record counts only while
`seeded-version` is the path's current version.

After Enter every value shows the same number of dots, so the screen does not give its length away. Ctrl+U
clears what you entered and Ctrl+C stops at once, without writing it. Values can also come from a pipe, one per line.

### Replace one value

`--rotate` asks every field again. To replace one value and keep the rest, name it with `--field`, which can
be repeated:

```sh
wellhead seed --rotate --field api_key apps/payments
```

The other fields stay as they are, and the checks run on the new and the kept values together. A path has one
`expires`, so a `lifetime` counts again from this write, also for the values that stayed. A name the
ExternalSecret does not read is an error that lists the names it does read.

### Fill everything that is missing

`--missing` goes through every ExternalSecret and asks only the values that are not in the vault yet:

```sh
wellhead seed --missing                    # or --namespace apps
```

Each ExternalSecret is asked, checked and written on its own. An empty answer, or a value its check rejects,
writes nothing for that one and goes on to the next; the last line names the ones that are left. A field that
needs a file is seeded by name, with `FIELD=@FILE`. `minted` and `projected` ExternalSecrets are skipped,
because no person enters their value. `--missing` never replaces a value that is there.

The exit status is 1 when something is left or an ExternalSecret does not meet the spec, and 2 when wellhead
could not check one.

### Seed before the deploy

`-f PATH` reads the ExternalSecrets from manifests instead of the cluster, so the value can be in the vault
before anything waits for it. It works for one ExternalSecret and with `--missing`:

```sh
helm template my-chart > rendered.yaml
wellhead seed -f rendered.yaml --mount vault=secret apps/registry
wellhead seed -f rendered.yaml --mount vault=secret --missing --namespace apps
```

`--mount`, `--exclude` and `--namespace` work as they do for `missing`. Nothing is synced. `-f -` is refused,
because standard input is where the values come from.

A manifest names the vault path a value goes to and the server a check sends it to. Seed only from manifests
you have reviewed, not from a pull request you have not read. The reasoning is in
[ADR-0016](adrs/0016-seed-reads-manifests-and-fills-everything-that-is-missing.md).

### Seed without read access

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
[ADR-0005](adrs/0005-seed-writes-without-reading-from-metadata-and-a-field-record.md).

## `wellhead lint`

Lint manifests in CI; the exit status is 1 when a rule is broken. [In CI](ci.md) has a workflow to copy.
Render Helm charts first:

```sh
wellhead lint kubernetes/
helm template my-chart > rendered.yaml && wellhead lint rendered.yaml
```

Add `--require-purpose` to also report every `provided`, `preserve` or `rolled` ExternalSecret without a
`wellhead.dev/purpose`. The admission policy never asks for one.

## `wellhead inventory`

List the vault paths the ExternalSecrets read, from the same manifests, for a tool that writes vault
policies or tracks owners. It needs no cluster and no vault; the mount comes from a `SecretStore` or
`ClusterSecretStore` found under the same paths, or is `null`:

```sh
wellhead inventory --origin provided -o json kubernetes/ | jq '.items[].paths[]'
```

The JSON carries `specVersion`; its shape is in
[ADR-0006](adrs/0006-inventory-lists-vault-paths-from-manifests-as-versioned-json.md). Each item also has
`purpose`, `how`, `docs`, `lifetime` and `expires` from the annotations, or `null`. `applied` is `false`
for a [value External Secrets Operator does not read](annotations.md#a-value-external-secrets-operator-does-not-read).

For a page people can read, use `-o markdown`. It has one entry per vault path: what the value is for, where
to get a new one, how long it lasts and the `seed` command that replaces it
([example](../testdata/inventory/inventory.md)):

```sh
wellhead inventory -o markdown kubernetes/ > docs/keys.md
wellhead inventory -o markdown kubernetes/ | diff docs/keys.md -   # in CI: fails when the page is behind
```

`expires` is the date in the manifest. `wellhead missing` shows the date `seed` stored in the vault. The
reasoning is in
[ADR-0017](adrs/0017-inventory-says-how-to-renew-a-value-and-prints-a-list-people-can-read.md).

## Admission policy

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
