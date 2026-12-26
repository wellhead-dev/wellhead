---
status: "accepted"
date: "2026-12-24"
review-by: "2027-06-24"
---

# wellhead missing reads manifests or standard input instead of a cluster

## Context and Problem Statement

`wellhead missing` lists the ExternalSecrets in a cluster and reads their paths from the vault. By then
they are deployed: a preview environment already waits for a value nobody entered. The people who ask for
this want the answer before the deploy, from the output of `helm template` or a checkout, often in a job
that can reach the vault but not the cluster. How does `missing` get its ExternalSecrets there?

## Decision Drivers

- It works for someone who has not adopted the annotations and has no cluster at hand.
- What it could not check is an error, not silence: a CI job must not turn green on nothing.
- A run without arguments keeps doing what it does today, also in a job whose standard input is a pipe.
- The mapping from ExternalSecret to paths stays the one `seed` and `inventory` use (ADR-0006).

## Considered Options

- Paths as arguments, `-` for standard input, and the cluster without arguments.
- The same, but read standard input without `-` whenever it is a pipe.
- A pipeline of `wellhead inventory -o json` into `missing`.

## Decision Outcome

Chosen option: "paths as arguments, `-` for standard input", because it is what `lint` and `inventory`
do and what `kubectl -f -` taught people, and because it never guesses where the input comes from.

```sh
helm template my-chart | wellhead missing --mount vault=secret -
wellhead missing [--namespace NS] [--mount STORE=MOUNT]... [--exclude GLOB]... kubernetes/
```

- A store resolves from the same manifests, as in `inventory`. A rendered chart rarely includes its
  store, so `--mount STORE=MOUNT` names the KV version 2 mount of one; it wins over a store in the
  manifests.
- An ExternalSecret whose store is in neither is not checked. `missing` says so, names the flag, still
  prints the rest and exits 2. A store of another provider is skipped as it is in the cluster.
- A file that does not parse, and an empty standard input, also exit 2 after printing the rest. An
  empty input is what a failed command before the pipe leaves behind.
- `--namespace` keeps the ExternalSecrets of that namespace, and is the namespace of every manifest that
  names none, since `helm template` often leaves it out.
- `seed` still reads the ExternalSecret from the cluster, so the hint says `once applied: wellhead seed ...`.
- `--kubeconfig` or `--context` with a path, and `--mount` or `--exclude` without one, are usage errors.

### Consequences

- Good, because a pull request can report an absent value before anything waits for it.
- Good, because the annotations are not needed; without them only the hint is poorer.
- Bad, because `helm template | wellhead missing` without `-` reads the cluster.
- Bad, because the job needs a vault token. One that reads only metadata is enough with `--write-only`,
  which reports a field as unknown where wellhead did not write it (ADR-0005).

### Confirmation

`go test ./internal/cli/ -run MissingManifests` runs without a cluster in its dependencies and covers
files, standard input, a store in the manifests, `--mount`, an unresolved store, `--namespace`, a broken
file, an empty input and the refused flag combinations.

## Pros and Cons of the Options

### Read standard input whenever it is a pipe

- Good, because it saves one character.
- Bad, because CI and cron often start a job with a pipe as standard input. A `wellhead missing` that
  reads the cluster today would there read nothing, or wait forever.

### Pipe the inventory

- Good, because `missing` would need no manifest reading.
- Bad, because it takes two commands, and the JSON has `mount: null` for a store outside the tree, so
  the mount still has to come from somewhere.

## More Information

- 2026-12-24: accepted. Reopen it when people keep leaving out `-`, or when one store name stands for
  different mounts in one run.
- 2026-12-26: [ADR-0016](0016-seed-reads-manifests-and-fills-everything-that-is-missing.md): `seed` can read
  manifests too, with `-f`. The hint of `missing` still names the run after the deploy.
- 2026-12-26: the hint is now that command, `wellhead seed -f PATH ...`, with the paths and mounts of the run.
