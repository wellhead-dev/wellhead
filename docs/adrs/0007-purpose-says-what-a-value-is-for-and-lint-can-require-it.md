---
status: "accepted"
date: "2026-12-22"
review-by: "2027-06-22"
---

# wellhead.dev/purpose says what a value is for, and lint can require it

## Context and Problem Statement

`wellhead.dev/how` (ADR-0001) says where a person gets a value. Nothing says what the value does. A
person who finds a secret, or whom `wellhead missing` tells that one is absent, cannot tell whether it
matters: what uses it, and what stops working without it. That knowledge ends up in YAML comments and
runbooks, which `wellhead` cannot show when it is needed.

How does an ExternalSecret say what its value is for, and how can a repository insist on it without
breaking the ones that already use wellhead?

## Decision Drivers

- The sentence sits on the manifest, next to `how`, and changes in the same review.
- Upgrading the chart or the CLI must not make a manifest that passed fail.
- The rule file stays the only source of the `WHnnn` rules (ADR-0002, ADR-0003).
- A consumer of `wellhead inventory` can rely on the shape it reads today (ADR-0006).

## Considered Options

- A new optional annotation, `wellhead.dev/purpose`, with an opt-in `wellhead lint --require-purpose`.
- The same annotation, required by a new rule WH016.
- The same annotation, required by a rule that a chart value turns on.
- No new annotation: write the purpose into `how`.

## Decision Outcome

Chosen option: "a new optional annotation with an opt-in lint flag", because it is the only one that
gives the sentence a place of its own and leaves every existing manifest and install as valid as it was.

| Annotation | Value | Required |
| --- | --- | --- |
| `wellhead.dev/purpose` | One paragraph: what the value is for and what stops working without it | no, for any origin; `wellhead lint --require-purpose` asks for it when a person enters the value |

- **Spec version.** It stays `v1alpha1`. ADR-0001 asks for a new version when the meaning of a key
  changes; this adds a key and changes none. Whitespace is folded as for `how`.
- **Rules.** WH013 accepts the key. No rule requires it, so admission never warns about or refuses an
  ExternalSecret without one.
- **`wellhead lint --require-purpose`** also reports every ExternalSecret with origin `provided`,
  `preserve` or `rolled` whose purpose is absent or blank. It is off by default, follows `--store` and
  `--exclude`, counts as a violation, and sets exit status 1 like any other. `minted` and `projected`
  may carry a purpose but are not asked for one: no person has to decide anything about them.
- **The finding's id is `require-purpose`**, the name of the flag, in the place where a rule id stands:
  `FILE:LINE: NAMESPACE/NAME: require-purpose: ...`. A `WHnnn` id promises that the rule file holds the
  rule and that admission enforces it too; neither is true here. The flag's name says which it is and
  how to turn it off, and leaves WH016 free for the next policy rule.
- **`wellhead seed`** prints the purpose above `how`: first why the value matters, then where to get it.
- **`wellhead inventory -o json`** has `purpose` on every item, `null` when absent or blank, as
  `origin` is `null` without one. A new key breaks no reader of the old ones, so by ADR-0006
  `specVersion` stays. The table is unchanged: a paragraph does not fit a column.

### Consequences

- Good, because a person sees what depends on a value at the moment they are asked for it.
- Good, because an inventory can be turned into an overview that says what each secret does.
- Good, because a repository turns the requirement on when its manifests are ready, in one place.
- Bad, because WH013 of an older release does not know the key. An older chart warns about it, or refuses
  it in Deny, and an older CLI fails `lint` and refuses to `seed`. Upgrade the chart and the CLI first,
  then annotate.
- Bad, because the requirement holds only where `lint` runs with the flag; an ExternalSecret applied
  another way is not checked for it.
- Bad, because nothing can check that the sentence is true.

### Confirmation

- `go test ./internal/policy/ -run Purpose` evaluates the rules for every origin with and without a
  purpose, and checks that WH013 still names a misspelled key. `testdata/policy/pass/provided-extract.yaml`
  carries a purpose, so `scripts/check-policy-offline.sh` and the `admission` CI job accept it too.
- `go test ./internal/cli/ -run RequirePurpose` covers the finding's text, the origins it applies to, a
  blank purpose, `--store`, `--exclude`, and that nothing is reported without the flag.
- `go test ./internal/cli/ -run 'SeedShowsThePurpose|Inventory'` covers what `seed` prints, the golden
  JSON and the unchanged table columns.

## Pros and Cons of the Options

### Required by a new rule WH016

- Good, because lint and admission would agree, as for every other rule.
- Bad, because every existing `provided`, `preserve` and `rolled` ExternalSecret would break it on
  upgrade, and an install in Deny would start refusing them.

### Required by a rule that a chart value turns on

- Good, because admission could enforce it for whoever wants that.
- Bad, because the rule file has no optional rules: the chart, the CLI's embedded copy and the fixtures
  would each need to know which rules are on.

### Write the purpose into `how`

- Good, because nothing changes.
- Bad, because no tool can tell whether it is there, and `how` has to stay short enough to follow while
  fetching a value.

## More Information

- Re-evaluate when someone needs the requirement at admission, or when a next spec version is cut
  anyway and could make the annotation required.
- 2026-12-22: accepted.
