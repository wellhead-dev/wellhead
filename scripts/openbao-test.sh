#!/usr/bin/env bash
# Runs missing and seed, with and without --write-only, against a real OpenBao: a disposable dev server
# at BAO_ADDR whose root token is BAO_TOKEN. It writes policies, tokens and made-up values there, so
# never point it at a server that holds anything. The Kubernetes side is static JSON: wellhead only
# reads the ExternalSecrets and their store from it, and every seed passes --no-sync.
set -euo pipefail
cd "$(dirname "$0")/.."
: "${BAO_ADDR:?set BAO_ADDR to a disposable OpenBao dev server}"
: "${BAO_TOKEN:?set BAO_TOKEN to the root token of that server}"
root="$BAO_TOKEN"
# wellhead reads VAULT_* before BAO_*; a real vault in the environment must never be the one tested.
unset VAULT_ADDR VAULT_TOKEN VAULT_NAMESPACE BAO_NAMESPACE KUBECONFIG
export BAO_ADDR WELLHEAD_SEEDED_BY=openbao-test

tmp="$(mktemp -d)"
server=
trap '[ -z "$server" ] || kill "$server" 2>/dev/null || true; rm -rf "$tmp"' EXIT

go build -o "$tmp/wellhead" ./cmd/wellhead

bao() {
  local method="$1" path="$2" body="${3:-}"
  curl --silent --show-error --fail-with-body --max-time 10 --request "$method" \
    --header "X-Vault-Token: $root" ${body:+--data "$body"} "$BAO_ADDR/v1/$path"
}

for _ in $(seq 1 30); do
  bao GET sys/health >/dev/null 2>&1 && break
  sleep 1
done
echo "OpenBao $(bao GET sys/health | jq -r .version)"
if bao GET 'secret/metadata/openbao-test?list=true' >/dev/null 2>&1; then
  echo "secret/openbao-test already holds values; start a fresh dev server" >&2
  exit 1
fi

token() {
  local name="$1" policy="$2"
  bao PUT "sys/policies/acl/$name" "$(jq -n --arg p "$policy" '{policy: $p}')" >/dev/null
  bao POST auth/token/create "$(jq -n --arg n "$name" '{policies: [$n], no_default_policy: true, ttl: "1h"}')" | jq -r .auth.client_token
}
reader="$(token reader '
  path "secret/data/openbao-test/*"     { capabilities = ["create", "read", "update"] }
  path "secret/metadata/openbao-test/*" { capabilities = ["read", "update"] }')"
# The policy docs/commands.md gives to a person who may write a value and not read it back.
writer="$(token writer '
  path "secret/data/openbao-test/*"     { capabilities = ["create", "patch"] }
  path "secret/metadata/openbao-test/*" { capabilities = ["read", "update"] }')"

api="$tmp/api/apis/external-secrets.io/v1"
mkdir -p "$api/clustersecretstores"
jq -n --arg server "$BAO_ADDR" '{
  apiVersion: "external-secrets.io/v1", kind: "ClusterSecretStore", metadata: {name: "vault"},
  spec: {provider: {vault: {server: $server, path: "secret", version: "v2"}}}
}' >"$api/clustersecretstores/vault"

# external_secret NAMESPACE NAME ORIGIN KEY CHECKED FIELD... where the format check covers the fields
# named in CHECKED, space-separated.
external_secret() {
  local ns="$1" name="$2" origin="$3" key="$4" checked="$5"
  shift 5
  mkdir -p "$api/namespaces/$ns/externalsecrets"
  jq -n --arg ns "$ns" --arg name "$name" --arg origin "$origin" --arg key "openbao-test/$key" --arg checked "$checked" '{
    apiVersion: "external-secrets.io/v1", kind: "ExternalSecret",
    metadata: {namespace: $ns, name: $name, annotations: ({
      "wellhead.dev/origin": $origin,
      "wellhead.dev/how": "Made up by scripts/openbao-test.sh.",
      "wellhead.dev/verify": "format"
    } + ($checked | split(" ") | map({key: "wellhead.dev/verify.format.\(.)", value: "\(.)-[a-z0-9-]+"}) | from_entries))},
    spec: {
      refreshInterval: "0",
      secretStoreRef: {kind: "ClusterSecretStore", name: "vault"},
      target: {name: $name},
      data: ($ARGS.positional | map({secretKey: ., remoteRef: {key: $key, property: .}}))
    }
  }' --args "$@" >"$api/namespaces/$ns/externalsecrets/$name"
}
external_secret read one provided read/one 'user token' user token
external_secret write one provided write/one user user
external_secret write wider provided write/one token user token
external_secret write pair provided write/one 'user token' user token
external_secret write kept preserve write/kept token token
external_secret write outside provided write/outside token token
external_secret write gone provided write/gone token token
external_secret field all provided field/keys 'user token' user token other
external_secret field user provided field/keys user user token other
for ns in read write field; do
  jq -s '{items: .}' "$api/namespaces/$ns/externalsecrets/"* >"$tmp/list"
  mv "$tmp/list" "$api/namespaces/$ns/externalsecrets/index.html"
done

python3 -u -m http.server 0 --bind 127.0.0.1 --directory "$tmp/api" >"$tmp/server.log" 2>&1 &
server=$!
port=
for _ in $(seq 1 50); do
  port="$(sed -n 's/.* port \([0-9][0-9]*\) .*/\1/p' "$tmp/server.log")"
  [ -z "$port" ] || break
  sleep 0.1
done
: "${port:?the static Kubernetes API did not start}"
cat >"$tmp/kubeconfig" <<EOF
current-context: test
clusters: [{name: test, cluster: {server: "http://127.0.0.1:$port"}}]
contexts: [{name: test, context: {cluster: test}}]
EOF
export KUBECONFIG="$tmp/kubeconfig"

status=0
fail() {
  echo "FAIL $step: $1" >&2
  sed 's/^/  | /' "$tmp/out" >&2
  status=1
}

# run STEP TOKEN WANTED_EXIT ARG... runs wellhead with the values on stdin, one per line.
run() {
  step="$1"
  local token="$2" want="$3" code=0
  shift 3
  BAO_TOKEN="$token" "$tmp/wellhead" "$@" >"$tmp/out" 2>&1 || code=$?
  cat "$tmp/out" >>"$tmp/all"
  [ "$code" -eq "$want" ] || fail "exit $code, want $want"
  echo "ran  $step"
}
says() { grep -qE -- "$1" "$tmp/out" || fail "the output lacks: $1"; }
silent() { ! grep -qE -- "$1" "$tmp/out" || fail "the output has: $1"; }
# holds KEY VERSION DATA compares the vault itself, read with the root token.
holds() {
  local got
  got="$(bao GET "secret/data/openbao-test/$1" | jq -cS '[.data.metadata.version, .data.data]')" || got=
  [ "$got" = "$(jq -cnS --argjson d "$3" "[$2, \$d]")" ] || fail "$1 is not version $2 with the wanted fields"
}
# record KEY FIELDS VERSION compares the field record in the custom metadata.
record() {
  local got
  got="$(bao GET "secret/metadata/openbao-test/$1" | jq -r '.data.custom_metadata | "\(."seeded-by") \(."seeded-fields") @\(."seeded-version")"')" || got=
  [ "$got" = "openbao-test $2 @$3" ] || fail "$1 has the record '$got', want 'openbao-test $2 @$3'"
}

run "missing lists what an empty vault lacks" "$reader" 1 missing --namespace read </dev/null
says '^read/one .* token +missing'
run "seed refuses a value its check rejects" "$reader" 1 seed --no-sync read/one <<<$'user-a\nwrong'
says 'rejected; nothing written'
run "nothing was written by the refused seed" "$reader" 1 missing --namespace read </dev/null
says '^read/one .* user +missing'
run "seed creates an absent path" "$reader" 0 seed --no-sync read/one <<<$'user-a\ntoken-a'
holds read/one 1 '{"user":"user-a","token":"token-a"}'
record read/one 'token user' 1
run "missing finds nothing after the seed" "$reader" 0 missing --verify --namespace read </dev/null
says ' 0 missing, 0 rejected, 0 unknown, 2 ok'
run "seed asks nothing when the vault holds every field" "$reader" 0 seed --no-sync read/one </dev/null
holds read/one 1 '{"user":"user-a","token":"token-a"}'
bao POST secret/data/openbao-test/read/one '{"data":{"user":"user-a","other":"other-a","port":5432,"options":{"tls":true}}}' >/dev/null
run "seed adds the missing field and keeps the others" "$reader" 0 seed --no-sync read/one <<<token-b
holds read/one 3 '{"user":"user-a","other":"other-a","token":"token-b","port":5432,"options":{"tls":true}}'
record read/one 'options other port token user' 3
bao DELETE secret/data/openbao-test/read/one >/dev/null
run "missing reports a deleted version" "$reader" 1 missing --namespace read </dev/null
says '^read/one .* token +missing'
run "seed writes over a deleted version" "$reader" 0 seed --no-sync read/one <<<$'user-c\ntoken-c'
holds read/one 4 '{"user":"user-c","token":"token-c"}'

step="the writer token cannot read values"
: >"$tmp/out"
code="$(curl --silent --output /dev/null --write-out '%{http_code}' --header "X-Vault-Token: $writer" "$BAO_ADDR/v1/secret/data/openbao-test/read/one")"
[ "$code" = 403 ] || fail "a read answered HTTP $code, want 403"

run "missing --write-only lists what an empty vault lacks" "$writer" 1 missing --write-only --namespace write </dev/null
says '^write/one .* user +missing'
run "seed --write-only creates an absent path" "$writer" 0 seed --write-only --no-sync write/one <<<user-a
silent 'no read access'
holds write/one 1 '{"user":"user-a"}'
record write/one user 1
run "seed --write-only writes nothing when a check needs a field it cannot read" "$writer" 1 seed --write-only --no-sync write/pair <<<token-a
says 'needs user, which wellhead cannot read'
holds write/one 1 '{"user":"user-a"}'
run "seed without the flag falls back and patches only the missing field" "$writer" 0 seed --no-sync write/wider <<<token-a
says 'no read access to secret/openbao-test/write/one'
holds write/one 2 '{"user":"user-a","token":"token-a"}'
record write/one 'token user' 2
run "seed --write-only --rotate patches a field and keeps the others" "$writer" 0 seed --write-only --rotate --no-sync write/one <<<user-b
holds write/one 3 '{"user":"user-b","token":"token-a"}'
record write/one 'token user' 3

bao POST secret/data/openbao-test/write/outside '{"data":{"token":"token-a","other":"other-a"}}' >/dev/null
run "seed --write-only refuses a path written outside wellhead" "$writer" 1 seed --write-only --no-sync write/outside <<<token-b
says 'pass --rotate'
holds write/outside 1 '{"token":"token-a","other":"other-a"}'
run "missing without read access reports that path as unknown" "$writer" 1 missing --namespace write </dev/null
says '^write/outside .* token +unknown'
run "missing with read access reports it as ok" "$root" 1 missing --all --namespace write </dev/null
says '^write/outside .* token +ok'
run "missing --write-only does not read, even with a token that may" "$root" 1 missing --write-only --namespace write </dev/null
says '^write/outside .* token +unknown'
run "seed --write-only --rotate writes that path and keeps the unseen field" "$writer" 0 seed --write-only --rotate --no-sync write/outside <<<token-b
says 'field record of .* not updated'
holds write/outside 2 '{"token":"token-b","other":"other-a"}'

bao POST secret/data/openbao-test/write/kept '{"data":{"token":"token-a"}}' >/dev/null
run "seed --write-only never overwrites a preserve value" "$writer" 1 seed --write-only --no-sync write/kept <<<token-b
says 'never risks overwriting'
holds write/kept 1 '{"token":"token-a"}'

bao POST secret/data/openbao-test/write/gone '{"data":{"token":"token-a"}}' >/dev/null
bao DELETE secret/data/openbao-test/write/gone >/dev/null
run "seed --write-only over a deleted version names the capability it lacks" "$writer" 1 seed --write-only --no-sync write/gone <<<token-b
says 'writing it needs update'
run "seed --write-only over a deleted version works with update" "$reader" 0 seed --write-only --no-sync write/gone <<<token-b
holds write/gone 2 '{"token":"token-b"}'

bao POST secret/data/openbao-test/field/keys '{"data":{"user":"user-a","token":"token-a","other":"other-a","port":5432}}' >/dev/null
run "seed --rotate --field refuses a name that is not read" "$reader" 2 seed --rotate --field tokn --no-sync field/all <<<token-b
says 'field/all reads: other, token, user'
holds field/keys 1 '{"user":"user-a","token":"token-a","other":"other-a","port":5432}'
run "seed --rotate --field replaces one field and keeps the others" "$reader" 0 seed --rotate --field token --no-sync field/all <<<token-b
holds field/keys 2 '{"user":"user-a","token":"token-b","other":"other-a","port":5432}'
record field/keys 'other port token user' 2
run "seed --write-only --rotate --field patches only that field" "$writer" 0 seed --write-only --rotate --field user --no-sync field/user <<<user-b
holds field/keys 3 '{"user":"user-b","token":"token-b","other":"other-a","port":5432}'
record field/keys 'other port token user' 3

jq -s '{apiVersion: "v1", kind: "List", items: .}' "$api/clustersecretstores/vault" <(external_secret file one provided file/one user user token
  external_secret file two preserve file/two token token
  cat "$api/namespaces/file/externalsecrets/"*) >"$tmp/manifests.yaml"
unset KUBECONFIG
run "seed -f needs no cluster" "$reader" 0 seed -f "$tmp/manifests.yaml" file/one <<<$'user-a\ntoken-a'
says 'not synced'
holds file/one 1 '{"user":"user-a","token":"token-a"}'
bao POST secret/data/openbao-test/file/one '{"data":{"user":"user-a"}}' >/dev/null
run "seed --missing -f goes on after a rejected value" "$reader" 1 seed --missing -f "$tmp/manifests.yaml" <<<$'token-b\nwrong'
says '2 ExternalSecrets, 1 seeded, 1 not seeded: file/two'
holds file/one 3 '{"user":"user-a","token":"token-b"}'
run "seed --missing -f asks only what is still missing" "$reader" 0 seed --missing -f "$tmp/manifests.yaml" <<<token-c
holds file/one 3 '{"user":"user-a","token":"token-b"}'
holds file/two 1 '{"token":"token-c"}'
run "seed --missing -f has nothing left to ask" "$reader" 0 seed --missing -f "$tmp/manifests.yaml" </dev/null

step="no output shows a value"
grep -oE '(user|token|other)-[abc]\b|\bwrong\b' "$tmp/all" >"$tmp/out" && fail "wellhead printed a value"

[ "$status" -ne 0 ] || echo "openbao: seed, missing and --write-only behave as documented"
exit "$status"
