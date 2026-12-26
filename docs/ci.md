# In CI

The action in this repository puts the `wellhead` CLI on the `PATH`. It downloads one release for the
runner's platform and checks it against the checksums of that release. After that you run any
[command](commands.md) yourself.

## On every change

`lint` reads files only, so it needs no secret:

```yaml
name: wellhead
on:
  pull_request:
    paths: [kubernetes/**]
permissions:
  contents: read
jobs:
  lint:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: wellhead-dev/wellhead@<release>
      - run: wellhead lint kubernetes/
```

Replace `<release>` with a tag from [Releases](https://github.com/wellhead-dev/wellhead/releases), or with
the full commit of that tag. The action installs the release you pin, so there is no second version to keep
in step. The first release with the action is the one after v0.4.1. To install another release than the
pinned one, set the `version` input:

```yaml
      - uses: wellhead-dev/wellhead@<release>
        with:
          version: v0.4.0
```

## Every night

A value can go missing, expire or be revoked without a change in Git. A scheduled `missing` job goes red when that
happens. The runner must be able to reach your vault:

```yaml
name: wellhead nightly
on:
  schedule:
    - cron: "23 5 * * *"
permissions:
  contents: read
jobs:
  missing:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v7
      - uses: wellhead-dev/wellhead@<release>
      - run: wellhead missing --fail-on expiring --mount vault=secret kubernetes/
        env:
          VAULT_ADDR: https://vault.example.com
          VAULT_TOKEN: ${{ secrets.VAULT_TOKEN }}
```

- The token needs `read` on the data paths. With `--write-only` it needs only the metadata. Then an absent
  path still fails the job, but a field that wellhead did not write shows as `unknown` and does not, unless
  you add `--fail-on unknown`.
- `--verify` also runs the [checks](verifiers.md) of each ExternalSecret and fails on a rejected value. The
  job then sends the values to the services that issued them.
- `--fail-on expiring` makes the job red 14 days before a stored expiry. `--expiring-within 30d` makes that
  earlier. A value without a stored expiry is not covered.
- Run this on a schedule or on a protected branch, not on pull requests from forks: those can change the
  commands that see the token.

## Forgejo

Name the action by its full address, and set `version`:

```yaml
      - uses: https://github.com/wellhead-dev/wellhead@<release>
        with:
          version: <release>
```

This repository tests the action on GitHub's Linux and macOS runners, not on Forgejo. The runner's image
needs `bash`, `curl` and `tar`.
