# wellhead documentation

- [README](../README.md): what wellhead is, how to install it and one example of each step.
- [Try it](try-it.md): the whole tour against a throwaway vault, without a cluster.
- [Commands](commands.md): `missing`, `seed`, `lint`, `inventory` and the admission policy.
- [In CI](ci.md): the action for GitHub and Forgejo, on every change and every night.
- [Annotations](annotations.md): the table of every `wellhead.dev/` annotation.
- [Spec v1alpha1](adrs/0001-an-externalsecret-declares-where-its-value-comes-from.md): every annotation,
  origin and rule, and why. [ADR-0007](adrs/0007-purpose-says-what-a-value-is-for-and-lint-can-require-it.md)
  adds `wellhead.dev/purpose`.
- [Verifiers](verifiers.md): the check kinds and their parameters.
- [Releasing](releasing.md): branches, tags, the seed tag, and how to verify a download.
- [Decisions](adrs/README.md): the ADR ledger.
- [Brand](brand/README.md): the logo files, colours and type.
- [Website](../site/index.html): the source of wellhead.dev, published by
  [a workflow](../.github/workflows/site.yml) ([ADR-0013](adrs/0013-the-website-is-static-files-in-this-repository-on-github-pages.md)).
- Research: the [feature backlog](research/2026-10-27-feature-backlog.md) the v0.1 scope came from,
  [KV v2 without read access](research/2026-12-02-kv-v2-without-read-access.md), what an OpenBao server
  allows a token that may write a path but not read it, and
  [who else solves this](research/2026-12-24-who-else-solves-this.md), the prior art and the first users.

## Layout

| Path | What |
| --- | --- |
| `cmd/wellhead` | Environment-to-config wiring only |
| `internal/policy` | Compiles and evaluates the rule file with CEL |
| `internal/manifest` | Finds ExternalSecrets and their stores in plain multi-document YAML |
| `internal/spec` | Reads the annotations and the vault paths an ExternalSecret reads |
| `internal/kube` | Kubeconfig loader and the few Kubernetes calls wellhead makes |
| `internal/vault` | KV v2 over HTTP |
| `internal/verify` | The verifiers |
| `internal/cli` | The `lint`, `inventory`, `missing` and `seed` commands |
| `deploy/charts/wellhead` | The Helm chart; `files/rules.yaml` is the one rule source |
| `testdata/policy` | Pass and fail fixtures shared by lint tests, the Kyverno CLI and the kind matrix |
| `testdata/inventory` | Manifests and the golden JSON and Markdown of the `inventory` test |
