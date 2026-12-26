---
name: wellhead
description: Finds the secrets a Helm chart or Kubernetes manifests need and the vault does not hold, and helps fill them, with the wellhead CLI. Installs the CLI, runs `wellhead missing`, writes the wellhead.dev annotations and hands the person the `wellhead seed` command that asks for the values. Use when someone wants to install, try or start with wellhead; when an ExternalSecret shows SecretSyncedError, "could not get secret data from provider" or "Secret does not exist"; when a pod waits on a Secret that External Secrets Operator should have made; before installing a chart that contains ExternalSecrets; or to check in CI that no secret is missing. For HashiCorp Vault and OpenBao, KV version 2.
license: CC-BY-4.0
compatibility: Linux or macOS with a shell, curl and tar. Needs network access to GitHub to install the CLI and to the vault to look up fields.
---

# wellhead

An ExternalSecret names a vault path. It does not put a value there. wellhead lists the fields that are not in
the vault, and asks a person for them. You do everything except enter the values.

## Secret values stay with the person

- Never ask for a secret value in the conversation. If the person pastes one, do not use or repeat it; tell
  them to replace that secret.
- Never run `wellhead seed` yourself, also not with a value piped in or in a file. Give the person the command
  to run in their own terminal, outside this conversation.
- Never read a value or a token: no `vault kv get`, `bao kv get`, `kubectl get secret -o yaml`, `env`,
  `echo $VAULT_TOKEN` or `cat ~/.vault-token`.
- A rendered chart can contain Secrets. Pipe it into wellhead, or write it to a file you do not open. Never
  print it.
- `missing`, `lint` and `inventory` only read, and print field names, never values. You may run them.

## 1. Install the CLI

Run `wellhead help`. If it is not there, install the newest release and check its checksum:

```sh
(
  set -e
  cd "$(mktemp -d)"
  url="$(curl -fsSLI -o /dev/null -w '%{url_effective}' https://github.com/wellhead-dev/wellhead/releases/latest)"
  version="${url##*/v}"
  os="$(uname -s | tr '[:upper:]' '[:lower:]')"
  arch="$(uname -m | sed -e 's/x86_64/amd64/' -e 's/aarch64/arm64/')"
  archive="wellhead_${version}_${os}_${arch}.tar.gz"
  curl -fsSLO "https://github.com/wellhead-dev/wellhead/releases/download/v${version}/${archive}"
  curl -fsSLO "https://github.com/wellhead-dev/wellhead/releases/download/v${version}/checksums.txt"
  if command -v sha256sum >/dev/null; then sum="sha256sum"; else sum="shasum -a 256"; fi
  grep " ${archive}\$" checksums.txt | $sum -c -
  tar -xzf "$archive" wellhead
  mkdir -p "$HOME/.local/bin"
  install wellhead "$HOME/.local/bin/"
)
```

If `~/.local/bin` is not on the `PATH`, use the full path and tell the person which line to add to their shell
profile. Do not use `sudo` without asking.

Look in `wellhead help` whether `seed` has `-f PATH`. Step 4 depends on it.

## 2. Find what is missing

wellhead takes the vault address from `VAULT_ADDR` or `BAO_ADDR`, and the token from `VAULT_TOKEN` or
`BAO_TOKEN`, or from the file that `vault login` or `bao login` leaves. Run the command and let wellhead say
what it lacks. If it asks for an address or a token, have the person set the address, log in with
`vault login` in their own terminal, or start you from a shell that has both. The token needs `read` on the
paths, nothing more.

Find the store name in `secretStoreRef.name`, and the mount in `spec.provider.vault.path` of that
`SecretStore` or `ClusterSecretStore`. Look in the repository first, then with
`kubectl get clustersecretstore NAME -o jsonpath='{.spec.provider.vault.path}'`. If neither shows it, ask. Do
not guess the mount: a wrong one makes every field look missing.

```sh
helm template RELEASE CHART --namespace NS -f VALUES | wellhead missing --namespace NS --mount STORE=MOUNT -
wellhead missing --mount STORE=MOUNT path/to/manifests/
wellhead missing                                # everything in the current cluster
```

Use the values files the person installs with. Leave `--mount` out when the store is in the manifests. For
kustomize, pipe `kustomize build DIR` the same way.

| Exit status | Meaning |
| --- | --- |
| 0 | Every field is in the vault, or its state is `unknown`: the token may not read that path. Say which are unknown |
| 1 | Something is missing or rejected |
| 2 | wellhead could not check everything. Read the message and solve that first; do not report the result as complete |

Show the person the table, and say per row what will not work without that value, as far as the chart shows it.
`*` in FIELD means the ExternalSecret takes every field at the path; read the chart or its documentation for
the names.

If nothing is missing, say so and go to step 5.

## 3. Say where each value comes from

`wellhead seed` needs annotations on the ExternalSecret. Add them only to the ones with something missing,
unless the person wants all of them. In a Helm chart, edit the template, not the rendered output. If the chart
is not theirs, ask whether they keep an overlay or fork. Without one, skip this step and let the person fill
the vault the way they do now.

```yaml
metadata:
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

| Annotation | What to write |
| --- | --- |
| `origin` | `provided`: a person brings the value. `preserve`: set once and never regenerated, such as an encryption key. `rolled`: brought once, then rotated by a controller. `minted`: a controller writes it. `projected`: another ExternalSecret fills this path |
| `purpose` | What the value is for and what stops without it |
| `how` | Where a person gets the value. Required for `provided`, `preserve` and `rolled` |
| `fields` | The field names, separated by spaces. Required with `dataFrom.extract` |
| `plain` | Fields that may be visible while typed, such as a username |
| `generate` | Fields wellhead may generate when left empty. Only for a value that is not in use anywhere yet |
| `verify` | The check to run before writing. Required for `provided`, `preserve` and `rolled` |

Checks: `github-token`, `github-app`, `gitlab-token`, `slack-bot-token` and `cloudflare-token` for those
tokens; `http` for a service with an endpoint that needs the credentials; `format` with
`wellhead.dev/verify.format.FIELD: REGEX` for a value nothing can be asked about. `none` is an exception the
person has to agree to. Parameters are in the
[verifier list](https://github.com/wellhead-dev/wellhead/blob/development/docs/verifiers.md).

Take what you can from the chart, its values and its documentation. Ask the person for what you cannot see
there, all in one message. Do not invent a `how` or a URL: `seed` sends the value to the `verify` URL, so it has
to be the service the value belongs to.

Then check your work, and show the person the diff before anyone seeds from it:

```sh
rendered="$(mktemp -d)/rendered.yaml"
helm template RELEASE CHART --namespace NS -f VALUES > "$rendered" && wellhead lint "$rendered"; rm -f "$rendered"
```

`lint` takes files that end in `.yaml` or `.yml`, not standard input. It reports every ExternalSecret without
annotations, so the ones you left alone stay in the list.

## 4. Let the person enter the values

Give one command, with every placeholder filled in, to run in their own terminal. Say which values it will ask
for and where to get them. wellhead hides what they type, tests it, and writes nothing when the check rejects it.
Their token needs write access to the paths.

If `seed` has `-f`, the vault can be filled before the install:

```sh
rendered="$(mktemp -d)/rendered.yaml"
helm template RELEASE CHART --namespace NS -f VALUES > "$rendered"
wellhead seed -f "$rendered" --mount STORE=MOUNT --namespace NS --missing
rm -f "$rendered"
```

If it does not, `seed` reads the ExternalSecret from the cluster. The person applies the chart first, and then
runs this for each ExternalSecret with something missing. Pods that wait for the Secret start after it:

```sh
wellhead seed NAMESPACE/NAME
```

A value that is a file, such as a private key: `wellhead seed NAMESPACE/NAME FIELD=@./path`.

Wait until the person says it is done. Then run step 2 again and show the result. Do not say it is solved before
`missing` exits 0.

## 5. Keep it that way

Offer these once, and do only what the person picks:

- `wellhead missing` in the deploy job, before `helm upgrade`. It needs a token with `read` on the paths.
- `wellhead lint` in the pull request job, so that a new ExternalSecret says where its value comes from.
- A page with every value and how to renew it: `wellhead inventory -o markdown`, if `wellhead help` lists that
  format.

Do not commit, push, apply to a cluster or change CI without a yes.

## More

[Commands](https://github.com/wellhead-dev/wellhead/blob/development/docs/commands.md),
[annotations](https://github.com/wellhead-dev/wellhead/blob/development/docs/annotations.md) and a
[tour with a throwaway vault](https://github.com/wellhead-dev/wellhead/blob/development/docs/try-it.md) for
someone without a vault at hand. Use that tour when the person only wants to see what wellhead does.
