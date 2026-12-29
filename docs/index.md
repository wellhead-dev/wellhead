# wellhead documentation

- [README](../README.md): what wellhead is, how to install it and one example of each step.
- [Try it](try-it.md): the whole tour against a throwaway vault, without a cluster.
- [Agent skill](../skills/wellhead/SKILL.md): what a coding agent does to install wellhead and find what is missing
  ([ADR-0021](adrs/0021-an-agent-skill-does-everything-except-enter-the-values.md)).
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
- [Website](../site/index.html): the source of wellhead.dev, served by a Cloudflare Worker
  ([ADR-0020](adrs/0020-the-website-is-served-by-a-cloudflare-worker.md)), with staging on staging.wellhead.dev
  ([ADR-0026](adrs/0026-the-website-goes-to-staging-first-and-live-with-a-stable-release.md)).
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
| `skills/wellhead` | The agent skill; people install it with `npx skills add wellhead-dev/wellhead` |
| `testdata/policy` | Pass and fail fixtures shared by lint tests, the Kyverno CLI and the kind matrix |
| `testdata/inventory` | Manifests and the golden JSON and Markdown of the `inventory` test |
