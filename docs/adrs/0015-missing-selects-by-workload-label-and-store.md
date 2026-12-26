---
status: "accepted"
date: "2026-12-26"
review-by: "2027-06-26"
---

# wellhead missing selects by workload, label and store

## Context and Problem Statement

`missing` checks a namespace or everything. Someone whose pod does not start has one workload, and has to
find its ExternalSecrets in the full table. A token that may read only one store gets a denied read on every
path of the others. How does `missing` look at a part?

## Decision Drivers

- The question starts at the workload, not at the ExternalSecret.
- No access to Secrets, in the cluster or in the output.
- The same selection on manifests as in the cluster.
- A typo must not look like a clean result.

## Considered Options

- Flags that follow kubectl: `--for KIND/NAME`, `-l SELECTOR`, and the `--store NAME` that `inventory` has.
- Only `--namespace`, and filtering the output with other tools.
- Following owner references from a running pod.

## Decision Outcome

Chosen option: "flags that follow kubectl", because people already know how to write them and they stop the
vault reads that are not needed.

- `--for` takes one Deployment, StatefulSet, DaemonSet, Job, CronJob or Pod. wellhead reads the Secret names
  in its pod spec: environment variables, volumes and image pull secrets, of every container. It keeps the
  ExternalSecrets in the same namespace whose target is one of those Secrets.
- Secrets that no checked ExternalSecret writes are named on standard error and do not change the exit
  status. They can come from somewhere else by design.
- In the cluster, `--for` without `--namespace` uses the namespace of the kubeconfig context, as kubectl does.
- `-l` takes `key=value`, `key!=value`, `key` and `!key`, separated by commas, on the labels of the
  ExternalSecret. Set-based selectors are refused.
- `--store` is repeatable. All three narrow each other.
- A `-l` and `--store` that leave nothing, or a workload that does not exist, exit 2.

### Consequences

- Good, because one command answers which value a workload is waiting for.
- Good, because a token for one store can be used without denied reads on the others.
- Bad, because `--for` in the cluster needs `get` on that kind of workload.
- Bad, because a Secret that a program reads through the API, or that a service account adds, is not seen.
- Bad, because `--store` looks at `spec.secretStoreRef`. An ExternalSecret that names another store on a
  single entry is selected by the first.

### Confirmation

`go test ./internal/... -run 'MissingSelects|MissingFor|MissingRefuses|Workload'` covers each flag alone and
together, on manifests and through the cluster client, every place a pod names a Secret, and the refusals.

## Pros and Cons of the Options

### Only a namespace

- Good, because there is nothing to add.
- Bad, because the vault is still asked for every path, and the table does not say which workload uses what.

### Owner references

- Good, because it can start at a pod with a generated name.
- Bad, because it needs a running pod and does not work on manifests.

## More Information

- 2026-12-26: accepted. Reopen it when a user needs another kind of workload, such as a Rollout.
