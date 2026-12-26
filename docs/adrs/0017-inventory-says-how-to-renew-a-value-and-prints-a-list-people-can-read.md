---
status: "accepted"
date: "2026-12-26"
review-by: "2027-06-26"
---

# wellhead inventory says how to renew a value and prints a list people can read

## Context and Problem Statement

A team that holds keys for its clusters needs one page that names every key, says where a new one comes
from and says how to put it in the vault. Kept by hand, that page falls behind the manifests. The
annotations hold most of it, but `inventory` (ADR-0006) leaves out `how`, `docs`, `lifetime` and
`expires`, and its output is a table of paths or JSON. How does a team get that page from its manifests?

## Decision Drivers

- The page follows from the manifests alone, so CI can compare it with the committed one.
- A reader finds a vault path once, also when several ExternalSecrets read it.
- It never offers a command that `seed` refuses.
- A consumer of the JSON or the table keeps working.

## Considered Options

- A third format, `inventory -o markdown`, and the four annotations in the JSON.
- Only the four annotations in the JSON, with a `jq` or template example that makes a page.
- A new command, `wellhead keys`.

## Decision Outcome

Chosen option: "a third format and the four annotations in the JSON", because the scan, the filters and
the mapping to paths are those of `inventory`, and grouping by path is more than a `jq` example should
hold.

```sh
wellhead inventory -o markdown kubernetes/ > docs/keys.md
```

- **JSON.** Every item gains `how`, `docs`, `lifetime` and `expires`, a string or `null`. `lifetime` is as
  written, such as `90d`; `expires` is `YYYY-MM-DD`. A value of either that cannot be read is `null`, and
  stderr names the file. No existing key changes, so `specVersion` stays `v1alpha1`.
- **Table.** Unchanged: paragraphs do not fit a column.
- **Markdown.** One entry per vault path: the same server, mount and key is the same path. Without a known
  mount, the store and the key identify it.
  - Entries are grouped by who writes the value: a person (`provided`, `preserve`, `rolled`), a controller
    (`minted`), another ExternalSecret that is not in the list (`projected`), or no origin. When a path has
    readers of several origins, the first of these groups holds it and the others are under "Also read by".
  - `Renew` gives `wellhead seed --rotate` for a `provided` value. It says "by hand" where the scanned store
    is one `seed` cannot write to, or where a field name is missing. `preserve` and `rolled` say why no
    command is given. A store outside the scanned paths gets the command, since `seed` reads it from the
    cluster.
  - A value a person enters without `how` says so.
  - The output has no date of its own and no line numbers, so it changes only when a manifest does.

### Consequences

- Good, because the page can be made again at any time, and a CI job can refuse one that is behind:
  `wellhead inventory -o markdown kubernetes/ | diff docs/keys.md -`.
- Good, because an absent `how` shows up on the page people use.
- Bad, because `expires` is the date in the manifest. The date `seed` stored in the vault is only in
  `wellhead missing` (ADR-0008), as `inventory` reads no vault.
- Bad, because a path without an ExternalSecret is not on the page.
- Bad, because `--origin` and `--store` also remove readers from "Also read by".

### Confirmation

`go test ./internal/cli/ -run Inventory` compares the JSON and the Markdown over
`testdata/inventory/manifests` with `inventory.json` and `inventory.md` next to it. It covers a path that
several ExternalSecrets read, each case in which no `seed` command is offered, a missing `how`, an unreadable
date and the unchanged table columns. `go test ./internal/spec/ -run Parse` covers that one unreadable
annotation does not hide the others.

## Pros and Cons of the Options

### Only the JSON, with an example

- Good, because wellhead would hold no layout.
- Bad, because every team would write the grouping by path and the rules of `seed` again.

### A new command

- Good, because its name could say what it makes.
- Bad, because it would repeat the arguments and filters of `inventory` for a second view of the same data.

## More Information

- 2026-12-26: accepted. Reopen it when people want another layout or language, or the vault's own dates on
  the page.
