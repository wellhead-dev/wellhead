---
status: "accepted"
date: "2026-12-26"
review-by: "2027-06-26"
---

# wellhead seed reads manifests, and fills everything that is missing in one run

## Context and Problem Statement

`wellhead missing` reports an absent value from manifests, before the deploy (ADR-0011). `wellhead seed`
then needs the ExternalSecret in a cluster and takes one per run. So a person deploys something that cannot
start, and for a new environment with ten values copies ten names from one command into another. How does
`seed` take its ExternalSecrets from manifests, and how does it take more than one?

## Decision Drivers

- The value can be in the vault before anything waits for it.
- One mistake must not throw away the values already entered, or stop the ones that follow.
- Nothing that is left out may look done.
- What `seed NAMESPACE/NAME` does today stays the same.

## Considered Options

For the input:

- `-f PATH`, repeatable.
- `PATH` as an argument, as in `missing`.
- `-f PATH`, and `-f -` for standard input with the questions on `/dev/tty`.

For more than one:

- `--missing`, which seeds each ExternalSecret on its own.
- `--missing`, which asks everything first and writes at the end.
- Several `NAMESPACE/NAME` arguments.

## Decision Outcome

Chosen options: "`-f PATH`" and "`--missing`, each on its own".

- **Input.** `-f` reads the manifests as `missing` does, with the same `--mount` and `--exclude`. It needs no
  cluster and does not sync. `--kubeconfig` and `--context` with `-f` are usage errors. `-f -` is refused with
  the advice to write a file, because values are read from standard input.
- **One by name.** A manifest without a namespace gets the one in `NAMESPACE/NAME`. A name that occurs twice
  is an error: a base and its patch are not what the cluster gets, so render them first.
- **`--missing`.** It walks the ExternalSecrets in order of name and asks only the fields the vault lacks. Each
  is asked, checked and written before the next. An empty answer, a rejected value, a declined question or a
  path the token may not write leaves that one as it was, and the run goes on. Ending the input stops it. The
  last line names what is left.
- **Skipped.** `minted`, `projected` and stores wellhead does not support are counted per reason. An
  ExternalSecret that breaks the spec is counted too, with a pointer to `lint`.
- **Exit status.** 0 when nothing a person enters is left, 1 when something is or when an ExternalSecret breaks
  the spec, 2 when one could not be checked (a store without a known mount, a file that does not parse).
- **Sync.** With a cluster, `--missing` forces a sync right after each write and waits for Ready at the end, so
  nobody waits between two questions.
- **Refused.** `--missing` with `--rotate` or `--field`, since it never replaces a value, and with
  `FIELD=@FILE`, since the same field name can occur in several ExternalSecrets.

### Consequences

- Good, because a pull request can be followed by a seed instead of a failed deploy.
- Good, because a run can be repeated: what was written is not asked again.
- Bad, because a manifest decides which vault path a value goes to and which server a check sends it to. In a
  cluster, admission and review stand before that; a file on disk may come from an unread pull request.
  `docs/commands.md` says to seed only from reviewed manifests.
- Bad, because a multi-line value still takes a run of its own.

### Confirmation

`go test ./internal/cli/ -run 'SeedManifests|SeedMissing'` covers both without a cluster in the dependencies of
`-f`, and `scripts/openbao-test.sh` runs both against a real OpenBao in CI.

## Pros and Cons of the Options

### `PATH` as an argument

- Good, because it matches `missing`, `lint` and `inventory`.
- Bad, because `apps/registry` is both a path and a `NAMESPACE/NAME`.

### Standard input for manifests, `/dev/tty` for the questions

- Good, because `helm template` could be piped straight in.
- Bad, because it is a second way to ask, with its own behaviour per platform, to save one file.

### Ask everything first, write at the end

- Good, because the waiting is in one place.
- Bad, because an interrupted run loses every value typed so far, some of which an issuer shows only once.

### Several names

- Good, because it is explicit.
- Bad, because the person still copies the names from `missing`.

## More Information

- 2026-12-26: accepted. Reopen it when people ask to pipe manifests in, or when `--missing` is mostly used for
  values that need a file.
