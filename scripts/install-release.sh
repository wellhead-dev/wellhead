#!/usr/bin/env bash
set -euo pipefail
: "${GITHUB_PATH:?}" "${GITHUB_OUTPUT:?}" "${RUNNER_TEMP:?}"
repository=https://github.com/wellhead-dev/wellhead
fail() { echo "wellhead: $*" >&2; exit 2; }
sha256() { if command -v sha256sum > /dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }
version=${WELLHEAD_VERSION:-${WELLHEAD_ACTION_REF:-}}
if [[ "$version" =~ ^[0-9a-f]{40}$ ]]; then
  commit=$version
  tags=$(git ls-remote --tags "$repository" 'v*') || fail "cannot list the releases of $repository"
  version=$(awk -v commit="$commit" '$1 == commit { sub("^refs/tags/", "", $2); sub("\\^\\{\\}$", "", $2); print $2; exit }' <<< "$tags")
  [ -n "$version" ] || fail "commit $commit is not a release; pin the action to a release or set the version input"
fi
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$ ]] || fail "\"$version\" is not a release such as v0.4.0; pin the action to a release or set the version input"
case "$(uname -s)-$(uname -m)" in
  Linux-x86_64) platform=linux_amd64 ;;
  Linux-aarch64 | Linux-arm64) platform=linux_arm64 ;;
  Darwin-x86_64) platform=darwin_amd64 ;;
  Darwin-arm64) platform=darwin_arm64 ;;
  *) fail "no release for $(uname -s) on $(uname -m)" ;;
esac
archive="wellhead_${version#v}_${platform}.tar.gz"
directory=$(mktemp -d "$RUNNER_TEMP/wellhead.XXXXXX")
cd "$directory"
for file in checksums.txt "$archive"; do
  curl -fsSL --retry 3 -o "$file" "$repository/releases/download/$version/$file" || fail "cannot download $file of $version"
done
expected=$(awk -v file="$archive" '$2 == file { print $1 }' checksums.txt)
[ -n "$expected" ] || fail "checksums.txt of $version does not list $archive"
[ "$(sha256 "$archive" | cut -d' ' -f1)" = "$expected" ] || fail "$archive does not match checksums.txt of $version"
mkdir bin
tar -xzf "$archive" -C bin wellhead
echo "$directory/bin" >> "$GITHUB_PATH"
echo "version=$version" >> "$GITHUB_OUTPUT"
echo "Installed wellhead $version"
