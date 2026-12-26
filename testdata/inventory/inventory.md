# Keys

Made with `wellhead inventory -o markdown`. To change an entry, change the annotations of its ExternalSecret.

## Entered by a person

### `kv/ci/release-bot`

- Purpose: Signs releases. CI reads it from the vault itself.
- Fields: `app_id`, `private_key`
- Where to get it: GitHub, organisation settings, GitHub Apps, private keys.
- Renew: `wellhead seed --rotate -f testdata/inventory/manifests/release-bot.yaml --mount vault=kv vault-only/release-bot`
- Store: `ClusterSecretStore/vault`
- ExternalSecret: `vault-only/release-bot` in `testdata/inventory/manifests/release-bot.yaml`, not applied to a cluster

### `kv/payments/stripe`

- Purpose: Charges customers and checks the provider's webhooks. Without it every checkout fails.
- Fields: `api_key`, `webhook_secret`
- Where to get it: Payment provider dashboard, developers, API keys.
- Docs: https://docs.example.com/payments/api-keys
- Lifetime: 90d
- Expires: 2027-03-01
- Renew: `wellhead seed --rotate team-a/payments-api`
- Store: `ClusterSecretStore/vault`
- ExternalSecret: `team-a/payments-api` in `testdata/inventory/manifests/payments-api.yaml`

### `kv/registry/robot`

- Fields: `username`, `password`
- Where to get it: Registry, robot accounts; a controller rotates it afterwards.
- Renew: a controller does this after the first value
- Store: `ClusterSecretStore/vault`
- ExternalSecret: `team-a/registry` in `testdata/inventory/manifests/registry.yaml`

### `secret/sessions/current`

- Fields: `key`
- Where to get it: Leave empty to generate.
- Renew: never; it is entered or generated once and `wellhead seed` does not replace it
- Store: `SecretStore/legacy`
- ExternalSecret: `team-a/session-key` in `testdata/inventory/manifests/database.yaml`

### `secret/sessions/previous`

- Fields: `key`
- Where to get it: Leave empty to generate.
- Renew: never; it is entered or generated once and `wellhead seed` does not replace it
- Store: `SecretStore/legacy`
- ExternalSecret: `team-a/session-key` in `testdata/inventory/manifests/database.yaml`

## Written by a controller

A controller in the cluster writes and renews these.

### `kv/database/app`

- Purpose: The database login of the app; without it the app does not start.
- Fields: every field at the path
- Store: `ClusterSecretStore/vault`
- ExternalSecret: `team-a/database` in `testdata/inventory/manifests/database.yaml`

## Seeded through another ExternalSecret

The ExternalSecret that seeds these is not in this list.

### `cloud/token`

- Fields: every field at the path
- Store: `SecretStore/cloud`
- ExternalSecret: `team-a/cloud-token` in `testdata/inventory/manifests/elsewhere.yaml`

## No origin

These ExternalSecrets have no `wellhead.dev/origin` annotation.

### `legacy/app`

- Fields: every field at the path
- Store: `SecretStore/elsewhere`
- ExternalSecret: `team-b/legacy-app` in `testdata/inventory/manifests/elsewhere.yaml`

## Without a path

These ExternalSecrets also read sources that name no path.

- `team-a/database` in `testdata/inventory/manifests/database.yaml`: find
- `team-a/cloud-token` in `testdata/inventory/manifests/elsewhere.yaml`: generator
