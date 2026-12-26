# Try it with a throwaway vault

You need Linux or macOS and `curl`. No cluster, and no vault of your own: the second step starts a
throwaway one. Download the newest release into an empty directory and check it against its checksum:

```sh
mkdir wellhead-try && cd wellhead-try
sha256() { if command -v shasum >/dev/null; then shasum -a 256 "$@"; else sha256sum "$@"; fi; }
url="$(curl -fsSLI -o /dev/null -w '%{url_effective}' https://github.com/wellhead-dev/wellhead/releases/latest)"
version="${url##*/v}"
os="$(uname -s | tr '[:upper:]' '[:lower:]')"
arch="$(uname -m | sed -e 's/x86_64/amd64/' -e 's/aarch64/arm64/')"
archive="wellhead_${version}_${os}_${arch}.tar.gz"
curl -fsSLO "https://github.com/wellhead-dev/wellhead/releases/download/v${version}/${archive}"
curl -fsSLO "https://github.com/wellhead-dev/wellhead/releases/download/v${version}/checksums.txt"
grep " ${archive}\$" checksums.txt | sha256 -c - && tar -xzf "$archive" wellhead
./wellhead version
```

Start an [OpenBao](https://openbao.org/) development server (a 75 MB download). It listens on your own
machine only and keeps everything in memory. Put a username in it:

```sh
bao="openbao_2.7.4_${os}_${arch}.tar.gz"
curl -fsSLO "https://github.com/openbao/openbao/releases/download/v2.7.4/${bao}"
curl -fsSL -o openbao-checksums.txt https://github.com/openbao/openbao/releases/download/v2.7.4/checksums.txt
grep " ${bao}\$" openbao-checksums.txt | sha256 -c - && tar -xzf "$bao" bao
export VAULT_ADDR=http://127.0.0.1:18200 VAULT_TOKEN=root
./bao server -dev -dev-no-store-token -dev-root-token-id=root -dev-listen-address=127.0.0.1:18200 >bao.log 2>&1 &
for _ in 1 2 3 4 5 6 7 8 9 10; do ./bao status >/dev/null 2>&1 && break; sleep 1; done
./bao kv put secret/shop/database username=shop
```

Write some ordinary ExternalSecrets and ask what is missing:

```sh
cat > shop.yaml <<'EOF'
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: database
  namespace: shop
spec:
  secretStoreRef: { kind: ClusterSecretStore, name: vault }
  data:
    - { secretKey: username, remoteRef: { key: shop/database, property: username } }
    - { secretKey: password, remoteRef: { key: shop/database, property: password } }
---
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: registry
  namespace: shop
spec:
  secretStoreRef: { kind: ClusterSecretStore, name: vault }
  dataFrom:
    - extract: { key: shop/registry }
EOF
./wellhead missing --mount vault=secret shop.yaml
```

```text
EXTERNALSECRET  ORIGIN  PATH                  FIELD     STATE    DETAIL
shop/database   -       secret/shop/database  password  missing  no wellhead.dev/origin annotation
shop/registry   -       secret/shop/registry  *         missing  no wellhead.dev/origin annotation
3 fields: 2 missing, 0 rejected, 0 unknown, 1 ok
2 ExternalSecrets in the manifests, 0 not checked
```

The exit status is 1. The database has a username but no password, and the registry path does not exist. `*`
means the ExternalSecret takes every field at the path, so wellhead cannot know their names yet.

## Say where a value comes from

Neither ExternalSecret has a `wellhead.dev/origin` annotation, so `missing` cannot tell you how to fill the
gap. Annotate the registry login, and ask again:

```sh
cat > registry.yaml <<'EOF'
apiVersion: external-secrets.io/v1
kind: ExternalSecret
metadata:
  name: registry
  namespace: shop
  annotations:
    wellhead.dev/origin: provided
    wellhead.dev/purpose: Pulls the images of the shop. Without it new pods do not start.
    wellhead.dev/how: Registry, robot accounts, create one with pull rights on the shop project.
    wellhead.dev/fields: username password
    wellhead.dev/plain: username
    wellhead.dev/verify: http
    wellhead.dev/verify.http.url: https://registry.example.com/v2/
    wellhead.dev/verify.http.auth: basic:username:password
    wellhead.dev/lifetime: 365d
spec:
  refreshInterval: "0"
  secretStoreRef: { kind: ClusterSecretStore, name: vault }
  target: { name: registry }
  dataFrom:
    - extract: { key: shop/registry }
EOF
./wellhead missing --mount vault=secret registry.yaml
./wellhead lint registry.yaml
```

```text
EXTERNALSECRET  ORIGIN    PATH                  FIELD     STATE    DETAIL
shop/registry   provided  secret/shop/registry  username  missing  wellhead seed -f registry.yaml --mount vault=secret shop/registry
shop/registry   provided  secret/shop/registry  password  missing  wellhead seed -f registry.yaml --mount vault=secret shop/registry
2 fields: 2 missing, 0 rejected, 0 unknown, 0 ok
1 ExternalSecrets in the manifests, 0 not checked
1 ExternalSecrets checked against spec v1alpha1, 0 violations
```

`wellhead seed` uses the same annotations to ask a person for the username and password, and tries them on
the registry before it writes them. `wellhead lint` reports an ExternalSecret without them, such as those
in `shop.yaml`.

Stop the throwaway vault when you are done:

```sh
kill $!
unset VAULT_ADDR VAULT_TOKEN
```

Next: [run it on your own charts](../README.md#install), or read what each
[command](commands.md) and [annotation](annotations.md) does.
