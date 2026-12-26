# Annotations

An ExternalSecret says where its value comes from in `wellhead.dev/` annotations. The spec is `v1alpha1`
and may change before v1.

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
| `wellhead.dev/verify.<kind>.<param>` | A parameter of a check ([verifiers](verifiers.md)) |
| `wellhead.dev/expires` | Expiry of the current value, `YYYY-MM-DD` |
| `wellhead.dev/lifetime` | Lifetime of a freshly issued value: `36h`, `90d`, `12w` |
| `wellhead.dev/rotate-on-compromise` | `"true"` or `"false"` |

Values are flat strings because admission CEL cannot parse JSON inside an annotation. The rules
(WH001 to WH015) and the reasoning are in
[ADR-0001](adrs/0001-an-externalsecret-declares-where-its-value-comes-from.md); `purpose` was added
by [ADR-0007](adrs/0007-purpose-says-what-a-value-is-for-and-lint-can-require-it.md), and a chart or
CLI from before it reports the key as unknown (WH013), so upgrade both before you use it.

[Try it](try-it.md#say-where-a-value-comes-from) has a complete example.

## A value External Secrets Operator does not read

A key that a CI job or a script reads from the vault itself can be declared too. Write an ExternalSecret for
it, add `config.kubernetes.io/local-config: "true"` and do not apply it: kustomize leaves it out, while `lint`,
`inventory` and `missing PATH` read it. Without kustomize, keep the file outside what you deploy; for Argo CD
add the comment `# +argocd:skip-file-rendering`.
[ADR-0018](adrs/0018-a-vault-path-without-an-externalsecret-is-declared-in-one-that-is-not-applied.md) has an
example and the reasoning.
