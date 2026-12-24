# Who else solves this, 2026-12-24

Does another project already do what wellhead does, who has the problem first, and whom should wellhead be
shown to? Updates the prior art in the [feature backlog](2026-10-27-feature-backlog.md) and in
[ADR-0001](../adrs/0001-an-externalsecret-declares-where-its-value-comes-from.md).

## Answer

- **No project found does all of it for `ExternalSecret`.** Two do most of it inside their own platform:
  Phalanx and Validated Patterns. Neither was in our earlier prior art.
- **The problem is real, and people solve it by hand.** Four public repositories wrote their own inventory,
  seed script or annotation convention for it.
- **Nobody was found asking External Secrets Operator (ESO) for it.** The complaints are in the repositories
  of the people who run ESO, not in ESO's issue tracker.
- **The first users are small platform teams that build environments again and again** (previews, new
  tenants, recovery) on ESO with Vault or OpenBao.
- **Vault-only is the largest limit on who can adopt wellhead.** Two of the four use AWS Secrets Manager.
- **Show it to:** mctl, GOV.UK's platform team and Validated Patterns, in that order. Nobody has been
  contacted.

## Method

Web searches, GitHub issue search, and shallow clones of the repositories below, all read on 2026-12-24.
GitHub's search matches words, so an issue that describes the problem in other words can be missed. Code
search across GitHub was not used. Slack, Reddit and conference talks were not read. Commercial products were
only looked at through their public pages.

## Who else does part of it

| Project | Declares | Finds what is missing | Seeds from a person | Tests the value | Enforces | Works on |
| --- | --- | --- | --- | --- | --- | --- |
| wellhead | on the `ExternalSecret` | yes | yes | yes | CI and admission | ESO with Vault or OpenBao KV v2 |
| [Phalanx][phalanx] | `secrets.yaml` per application | `secrets audit` | from 1Password or a file | no | file schema in CI | its own platform, Vault, not ESO |
| [Validated Patterns][vp] | one values file per pattern | while loading | yes, prompts | no | no | its own patterns, ESO with Vault |
| [SecretSpec][secretspec] | `secretspec.toml` per application | `check` | yes, prompts | no | `check` in CI | applications, many stores |
| [Varlock][varlock] | `.env.schema` per application | at load | no | type and format | at load | applications, many stores |
| [vaultwarden-eso-bridge][bridge] | on the `ExternalSecret` | on read | no, generates | no | no | ESO with Vaultwarden |
| [Bank-Vaults][bankvaults] | `startupSecrets` in the Vault configuration | no | no, value in the configuration | no | no | Vault |
| ESO [generators][generators] | a generator resource | no | no, generates | no | no | ESO |

"No" means that the documentation read for this page does not mention it.

### Phalanx

The Rubin Observatory's Kubernetes platform. Every application has a `secrets.yaml` in which each secret
needs a `description`: what it is for, what a leak would mean and how to rotate it. A secret is generated,
copied or static. `phalanx secrets audit` reports what Vault lacks and `phalanx secrets sync` fills it. The
[design note][sqr079] from 2023 gives the same reasons as ADR-0001: nobody had a complete picture of which
secrets an environment needs, and nothing checked the Vault tree.

It is the closest in design and the best evidence that the idea holds up: 89 applications had such a file on
the day it was read. It uses `VaultSecret` resources rather than ESO, and its tool works only inside Phalanx.

### Validated Patterns

Red Hat's GitOps patterns for OpenShift, on ESO with Vault. A [values file][vpfile] lists each secret with
its Vault path, fields and `onMissingValue: error`, `generate` or `prompt`; the `description` is the prompt a
person sees. The declaration sits beside the `ExternalSecret`, not on it, so the two can drift. The file
format has no field for a check of the value or for expiry.

### SecretSpec and Varlock

Both grew, and both still describe what an *application* needs.

- SecretSpec 0.22 (2026-12-08) reads and writes Vault, OpenBao and Kubernetes Secrets, and generates missing
  values. Its [list of ideas][opportunities] includes generating an `ExternalSecret` from the manifest and
  blocking a merge until a new secret exists in the store. **If it builds those two, it is the nearest
  competitor.** They are ideas, not a plan with dates.
- Varlock [joined Cloudflare][cloudflare] on 2026-12-02, stays MIT, and wants `.env.schema` to become an open
  standard. Its [Kubernetes plugin][varlockk8s] only reads. Its documentation says broader support, including
  checks of a deployment against the schema, is being considered.

### Commercial inventories

GitGuardian's scanner [tests vaulted secrets][gitguardian] and reports validity, scopes, owner and expiry. It
starts from the secrets that exist; that page says nothing about ones that are declared and missing.

## What ESO itself does and plans

- The [roadmap][roadmap] has nothing about origin, seeding or expiry of values. The only item not
  ticked off is a pentest.
- `esoctl` tests templates and scaffolds generators. It does not look for missing values.
- [#6832][eso6832] (open) asks for the real cause of a failure in `status.conditions`. A maintainer supports
  part of it, with care because a provider error once exposed a value. When it lands, `missing` still differs
  by reading every path, but "ESO hides the reason" becomes a weaker argument.
- Searches in its tracker for expiry, seeding by hand, prompting and checks at admission found no request for
  what wellhead does.
- [#6988][eso6988], which our README and ADR-0001 cite, is narrower than we make it sound. The quote "cannot
  be expressed in a chart" is real, but the issue is about one provider in which `PushSecret` cannot create an
  entry for a *generated* password. It is not a request for help with values a person provides.

## Who has the problem

| Who | What they wrote | Store |
| --- | --- | --- |
| [mctl][mctl1977], open since 2026-10-18 | Preview deployments wait five minutes and fail with `context deadline exceeded`. "Nothing tells the user which Vault paths are missing." It proposes listing the paths first, without reading values | Vault |
| [hugmesh][hugmesh352], closed 2026-09-10 | Manifests read 38 Vault paths and the seed script writes 30, so the application is always Degraded and "a real secret-sync failure is indistinguishable from the background noise" | Vault |
| [Unique, hello-aws][hello334], closed 2026-12-07 | An [inventory][helloinv] of every secret with a kind: `generate`, `derive`, `external` or `managed`. An added check proves that each outside source still resolves | AWS |
| [GOV.UK][govukdocs] | Every `ExternalSecret` should carry a description of "what the secret is used for and where to get the secret value" | AWS |
| [OpenAether][openaether298], closed 2026-10-13 | A new cluster stops at 29 of 35 and nothing points to the seed script | OpenBao |
| [open-bank-oss][openbank12008], closed 2026-10-03 | An `ExternalSecret` pointed at a key that no job seeds, and stayed in error | OpenBao |

The four that wrote their own solution are hugmesh (its issue specifies a closure check), Unique, GOV.UK and
OpenAether (its seed script).

Three things stand out.

**The pain comes when an environment is built, not when it runs.** Four of the six are about a preview, a new
cluster or a recovery. A cluster that was seeded once stays quiet until a value expires.

**Unique's four kinds match our origins.** `external` is `provided`, `managed` is close to `minted`. Two
projects reached the same split separately, which speaks for the spec.

**GOV.UK shows what a convention without a check does.** In [its charts][govukcharts], at commit `ec4a912`,
119 of 129 `ExternalSecret` manifests carry `kubernetes.io/description`. Read by hand, nearly all say what the
value is for and only one (`logit-host`) says clearly where to get it, although the instructions ask for both.
That is the case for a separate `how` that a rule requires. It also shows that people already use a
[standard Kubernetes annotation][k8sdesc] for what we call `purpose`.

Expiry is the second problem. One project [wrote its own alerts and rotation][pawtograder] in December for a
single token: "Nothing warns before it does."

## Where wellhead fits

> SecretSpec and Varlock say what an application needs. ESO delivers it. Wellhead says how each value gets
> into the vault, and proves that it did.

What it alone combines: the declaration on the `ExternalSecret` itself, a check of the value before it is
written, and the same rule in CI and at admission. The README's claim that no tool joins all five steps still
holds for ESO, but Phalanx and Validated Patterns should be named next to it.

What stands in the way of adoption:

1. **Only Vault and OpenBao.** `lint`, `inventory` and admission work with any store: `lint` was run on an
   `ExternalSecret` with an AWS store and reported WH001 as it should. `missing` and `seed` do not.
2. **Every manifest needs annotating before the first benefit.** `inventory` works without annotations, so it
   is the better first step to show.
3. **Helm templates.** `lint` and `inventory` read plain YAML. A repository of charts must render them first.

## Whom to show it to

| Order | Who | Why them | What to show | What we learn |
| --- | --- | --- | --- | --- |
| 1 | [mctl][mctl1977] | An open issue that asks for this, on Vault and ESO | `wellhead inventory` on the rendered release: the paths a preview needs, before `helm install` | Whether a stranger adopts one command without the annotations |
| 2 | [GOV.UK platform engineering][govukcharts] | They already have the convention, on 129 manifests, in the open | `wellhead lint` and the difference between `purpose` and `how` | Whether a team with its own convention would switch, and how much AWS support matters |
| 3 | [Validated Patterns][vp] | The same stack, and their values file already prompts a person | The annotation spec beside `values-secret` version 2.0 | Whether the spec can live outside this repository |

`wellhead inventory` was tried on a checkout of mctl's public repository. It listed 95 `ExternalSecret`
manifests and 74 distinct keys without any annotation. It also reported the Helm templates it could not parse,
so a demonstration should start from rendered manifests.

ESO's maintainers come after one outside user, not before. They have no request for this, and a proposal with
a user behind it is stronger. Their [policy][esollm] asks for disclosure of AI help in issues and discussions.
Phalanx is unlikely to adopt wellhead because it does not use ESO, but its developers have run this idea
since 2023 and would be the best critics of the spec.

## Suggested follow-up

None of this is decided here.

- Name Phalanx and Validated Patterns in the README, and describe #6988 as what it is.
- Let `purpose` fall back to `kubernetes.io/description`, or say why not. That needs an ADR.
- Weigh AWS Secrets Manager support for `missing` against the rest of the backlog.
- Look again when SecretSpec generates an `ExternalSecret`, when ESO closes #6832, or by 2027-06-24.

[phalanx]: https://github.com/lsst-sqre/phalanx/blob/main/docs/developers/secrets-spec.rst
[sqr079]: https://sqr-079.lsst.io/
[vp]: https://github.com/validatedpatterns/docs/blob/main/content/workshop/eso-and-vault.adoc
[vpfile]: https://github.com/validatedpatterns/rhvp.cluster_utils/blob/main/roles/vault_utils/README.md
[secretspec]: https://github.com/cachix/secretspec
[opportunities]: https://github.com/cachix/secretspec/blob/main/OPPORTUNITIES.md
[varlock]: https://github.com/dmno-dev/varlock
[varlockk8s]: https://varlock.dev/plugins/kubernetes/
[cloudflare]: https://blog.cloudflare.com/varlock-joins-cloudflare/
[bridge]: https://github.com/Josh-Archer/vaultwarden-eso-bridge#declarative-auto-generation
[bankvaults]: https://github.com/bank-vaults/bank-vaults/blob/main/vault-config.yml
[generators]: https://external-secrets.io/latest/guides/generator/
[gitguardian]: https://docs.gitguardian.com/releases/saas/2026/10/15/changelog
[roadmap]: https://github.com/external-secrets/external-secrets/blob/main/docs/contributing/roadmap.md
[esollm]: https://github.com/external-secrets/external-secrets/blob/main/docs/contributing/llm-policy.md
[eso6832]: https://github.com/external-secrets/external-secrets/issues/6832
[eso6988]: https://github.com/external-secrets/external-secrets/issues/6988
[mctl1977]: https://github.com/mctlhq/mctl-gitops/issues/1977
[hugmesh352]: https://github.com/hugmesh/hugmesh-generator/issues/352
[hello334]: https://github.com/Unique-AG/hello-aws/pull/334
[helloinv]: https://github.com/Unique-AG/hello-aws/blob/main/06-applications/secrets.yaml
[govukdocs]: https://docs.publishing.service.gov.uk/kubernetes/manage-app/manage-secrets
[govukcharts]: https://github.com/alphagov/govuk-helm-charts/tree/main/charts/external-secrets
[openaether298]: https://github.com/dis-bzh/OpenAether-infra/issues/298
[openbank12008]: https://github.com/JiRaska/open-bank-oss/issues/12008
[pawtograder]: https://github.com/pawtograder/platform/pull/1489
[k8sdesc]: https://kubernetes.io/docs/reference/labels-annotations-taints/#description
