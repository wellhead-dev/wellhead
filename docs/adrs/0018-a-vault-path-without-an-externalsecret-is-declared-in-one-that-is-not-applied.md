---
status: "accepted"
date: "2026-12-26"
review-by: "2027-06-26"
---

# A vault path without an ExternalSecret is declared in one that is not applied

## Context and Problem Statement

Some values in a vault are read by something other than External Secrets Operator: a CI job, a script, an
application with its own vault login. A person still has to enter and renew them, but wellhead finds paths
through ExternalSecrets, so `inventory` does not list them and `missing` does not check them. How does a
repository declare such a path?

## Decision Drivers

- The same annotations, rules and commands as for every other value.
- External Secrets Operator gets no access to a value it does not need.
- As little new as possible to learn, validate and keep.

## Considered Options

- An ExternalSecret manifest that is not applied, marked with `config.kubernetes.io/local-config: "true"`.
- A file format of its own, such as `kind: VaultPath` in `wellhead.dev/v1alpha1`.
- An ExternalSecret that is applied, with `creationPolicy: None`, so that no Secret is made.

## Decision Outcome

Chosen option: "an ExternalSecret manifest that is not applied", because `lint`, `inventory` and
`missing PATH` already read it, the spec does not change, and no operator reads the value.

```yaml
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: release-bot
  namespace: vault-only
  annotations:
    config.kubernetes.io/local-config: "true"
    wellhead.dev/origin: provided
    wellhead.dev/purpose: Signs releases. CI reads it from the vault itself.
    wellhead.dev/how: GitHub, organisation settings, GitHub Apps, private keys.
    wellhead.dev/fields: app_id private_key
    wellhead.dev/verify: none
spec:
  secretStoreRef: { kind: ClusterSecretStore, name: vault }
  target: { name: release-bot, creationPolicy: None }
  dataFrom:
    - extract: { key: ci/release-bot }
```

- **The mark is kustomize's own.** kustomize leaves a manifest with the value `"true"` out of what it
  builds. wellhead reads the same value and adds no annotation.
- **`inventory`** has `applied` on every item, `false` with the mark. A tool that writes the vault policy of
  External Secrets Operator leaves those items out. The Markdown says "not applied to a cluster", and its
  `Renew` line reads the file: `wellhead seed --rotate -f FILE --mount STORE=MOUNT NAMESPACE/NAME`.
- **`missing PATH`** checks the path as any other. `missing` without a path reads the cluster and does not
  see it.
- **`creationPolicy: None`** is advice, not a rule: if the file is applied by mistake, no Secret is made.
- `namespace` and `name` only name the declaration. They need not exist in a cluster.

### Consequences

- Good, because there is no second format and no change to the rules.
- Good, because moving the value to External Secrets Operator later means removing one line.
- Bad, because other tools do not know the mark. Argo CD needs the comment `# +argocd:skip-file-rendering`
  in the file when it reads a directory without kustomize, and `kubectl apply -f` applies it.
- Bad, because the file looks like an ExternalSecret that is in use. The annotation and `purpose` say
  otherwise.
- Bad, because nothing finds a path that nobody declared.

### Confirmation

`go test ./internal/spec/ -run Applied` covers the values of the mark. `go test ./internal/cli/ -run Inventory`
covers `applied` in the JSON and the `Renew` line, through `testdata/inventory/manifests/release-bot.yaml` and
its golden files.

## Pros and Cons of the Options

### A file format of its own

- Good, because nobody can take it for an ExternalSecret, and a cluster refuses it.
- Bad, because the spec, the rule file, the fixtures and every command would need a second input.

### An applied ExternalSecret without a Secret

- Good, because `missing` and `seed` see it in the cluster.
- Bad, because External Secrets Operator reads the value on every refresh, so its vault role must be able to
  read a key that no workload in the cluster uses.

## More Information

- 2026-12-26: accepted. Tried with `kubectl kustomize`: `"true"` drops the manifest and `"false"` keeps it.
  Reopen it when people apply such files by mistake.
