#!/usr/bin/env bash
# Commits the given files to the orphan "badges" branch (never merged into
# main) and pushes it. README.md's badges load these files from
# raw.githubusercontent.com: GitHub's image proxy times out on slow
# third-party badge services, but loads files from GitHub fast.
# Several workflows publish here, so a push that loses a race is retried.
#
#   hack/publish-badges.sh "update release badge" release.svg
set -euo pipefail

msg="$1"; shift
src="$(mktemp -d)"
cp "$@" "$src/"

git config user.name "github-actions[bot]"
git config user.email "github-actions[bot]@users.noreply.github.com"

for attempt in 1 2 3 4 5; do
  if git ls-remote --exit-code --heads origin badges >/dev/null 2>&1; then
    git fetch -q origin badges:refs/remotes/origin/badges
    git checkout -q -B badges origin/badges
  else
    git checkout -q --orphan badges
    git rm -rqf . >/dev/null 2>&1 || true
  fi
  for f in "$@"; do cp "$src/$(basename "$f")" .; git add "$(basename "$f")"; done
  if git diff --cached --quiet; then
    echo "badges unchanged"; exit 0
  fi
  git commit -qm "chore: $msg [skip ci]"
  if git push -q origin badges; then exit 0; fi
  echo "push lost a race (attempt $attempt), retrying"
  sleep $((attempt * 3))
done
echo "could not push the badges branch" >&2
exit 1
