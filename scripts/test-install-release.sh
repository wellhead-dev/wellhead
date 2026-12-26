#!/usr/bin/env bash
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
fixture=$(mktemp -d)
trap 'rm -rf "$fixture"' EXIT
fail() { echo "install release: $*" >&2; exit 1; }
sha256() { if command -v sha256sum > /dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }
commit=$(printf '%040d' 7)
tag_object=$(printf '%040d' 8)
mkdir "$fixture/bin" "$fixture/release"
for platform in linux_amd64 linux_arm64 darwin_amd64 darwin_arm64; do
  mkdir "$fixture/$platform"
  printf '#!/bin/sh\necho fake wellhead %s\n' "$platform" > "$fixture/$platform/wellhead"
  chmod +x "$fixture/$platform/wellhead"
  tar -czf "$fixture/release/wellhead_9.9.9_$platform.tar.gz" -C "$fixture/$platform" wellhead
done
(cd "$fixture/release" && sha256 ./*.tar.gz | sed 's# \./# #' > checksums.txt)
cp "$fixture/release/checksums.txt" "$fixture/good.txt"
cat > "$fixture/bin/curl" <<'CURL'
#!/usr/bin/env bash
set -euo pipefail
output='' url=${!#}
while (($#)); do case "$1" in -o) output=$2; shift ;; esac; shift; done
prefix=https://github.com/wellhead-dev/wellhead/releases/download/v9.9.9/
[[ "$url" == "$prefix"* ]] || { echo "curl: (22) 404 for $url" >&2; exit 22; }
cp "$FAKE_RELEASE/${url#"$prefix"}" "$output"
CURL
cat > "$fixture/bin/git" <<'GIT'
#!/usr/bin/env bash
set -euo pipefail
[[ "$*" == "ls-remote --tags https://github.com/wellhead-dev/wellhead v*" ]] || { echo "unexpected git $*" >&2; exit 2; }
printf '%s\trefs/tags/v9.9.9\n%s\trefs/tags/v9.9.9^{}\n' "$FAKE_TAG_OBJECT" "$FAKE_COMMIT"
GIT
cat > "$fixture/bin/uname" <<'UNAME'
#!/usr/bin/env bash
case "$1" in -s) echo "${FAKE_MACHINE%-*}" ;; -m) echo "${FAKE_MACHINE#*-}" ;; *) exit 2 ;; esac
UNAME
chmod +x "$fixture/bin/curl" "$fixture/bin/git" "$fixture/bin/uname"
machine=Linux-x86_64 platform=linux_amd64
install() {
  rm -rf "$fixture/runner"
  mkdir "$fixture/runner"
  : > "$fixture/path"
  : > "$fixture/output"
  PATH="$fixture/bin:$PATH" FAKE_RELEASE="$fixture/release" FAKE_COMMIT=$commit FAKE_TAG_OBJECT=$tag_object FAKE_MACHINE=$machine \
    WELLHEAD_VERSION=$1 WELLHEAD_ACTION_REF=$2 RUNNER_TEMP="$fixture/runner" GITHUB_PATH="$fixture/path" GITHUB_OUTPUT="$fixture/output" \
    bash "$root/scripts/install-release.sh" > "$fixture/log" 2>&1
}
installs() {
  install "$1" "$2" || fail "$3: $(cat "$fixture/log")"
  [[ "$("$(cat "$fixture/path")/wellhead")" == "fake wellhead $platform" ]] || fail "$3: the PATH does not hold wellhead for $platform"
  [[ "$(cat "$fixture/output")" == version=v9.9.9 ]] || fail "$3: the version output is $(cat "$fixture/output")"
}
refuses() {
  if install "$1" "$2"; then fail "$3 was installed"; fi
  [[ ! -s "$fixture/path" ]] || fail "$3 reached the PATH"
  grep -Fq "$4" "$fixture/log" || fail "$3 was refused without saying why: $(cat "$fixture/log")"
}
installs v9.9.9 '' 'a version input'
installs '' v9.9.9 'an action pinned to a tag'
installs '' "$commit" 'an action pinned to a commit'
installs v9.9.9 development 'a version input next to a branch'
while read -r machine platform; do
  installs v9.9.9 '' "$machine"
done <<'MACHINES'
Linux-aarch64 linux_arm64
Linux-arm64 linux_arm64
Darwin-x86_64 darwin_amd64
Darwin-arm64 darwin_arm64
MACHINES
machine=Windows_NT-x86_64
refuses v9.9.9 '' 'a system without a release' 'no release for Windows_NT on x86_64'
machine=Linux-x86_64 platform=linux_amd64
refuses '' development 'a branch' 'is not a release such as'
refuses '' '' 'an action without a ref' 'is not a release such as'
refuses '' "$(printf '%040d' 9)" 'a commit without a tag' 'is not a release;'
refuses '../v9.9.9' '' 'a version that is a path' 'is not a release such as'
refuses v9.9.8 '' 'a release that does not exist' 'cannot download checksums.txt'
sed 's/^[0-9a-f]\{8\}/00000000/' "$fixture/good.txt" > "$fixture/release/checksums.txt"
refuses v9.9.9 '' 'an archive with another checksum' 'does not match checksums.txt'
: > "$fixture/release/checksums.txt"
refuses v9.9.9 '' 'an archive without a checksum' 'does not list'
echo 'install release: ok'
