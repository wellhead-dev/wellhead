#!/usr/bin/env bash
set -euo pipefail
if [ $# -ne 2 ]; then
  echo "usage: commit-headers-check.sh <base> <head>" >&2
  exit 2
fi
accepted='^((feat|fix|perf|refactor|revert|docs|test|build|ci|style|chore)(\([^()]+\))?!?: [^ ]|Revert ")'
refused=$(git log --no-merges --format='%h %s' "$1..$2" | while read -r hash subject; do
  [[ "$subject" =~ $accepted ]] || echo "$hash $subject"
done)
if [ -n "$refused" ]; then
  echo "$refused" >&2
  echo "semantic-release would leave these commits out of the version and the notes. Reword each as '<type>(<scope>): <subject>' (see docs/releasing.md)." >&2
  exit 1
fi
