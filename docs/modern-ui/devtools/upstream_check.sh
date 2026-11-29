#!/bin/sh
# Trial merge of upstream into the current branch in a temporary worktree: lists the conflicts and, without
# conflicts, builds and runs the Go tests there. The working tree and the branch stay untouched.
#   docs/modern-ui/devtools/upstream_check.sh [upstream-ref]     (default: upstream/main, fetched first)
set -e
REF=${1:-upstream/main}
GO=${GO_BIN:-$HOME/.cache/olh-go/go/bin}/go
[ -x "$GO" ] || GO=go
ROOT=$(git rev-parse --show-toplevel)
cd "$ROOT"
[ "$REF" = upstream/main ] && git fetch upstream --tags --quiet
WT=$(mktemp -d)
cleanup() { git -C "$WT" merge --abort >/dev/null 2>&1 || true; git worktree remove --force "$WT" >/dev/null 2>&1 || true; }
trap cleanup EXIT
git worktree add --quiet --detach "$WT" HEAD
cd "$WT"
echo "== $(git rev-list --count HEAD.."$REF") upstream commits not in this branch"
if git -c user.name=check -c user.email=check@localhost merge --no-commit --no-ff "$REF" >/dev/null 2>&1; then
  echo "== no conflicts"
else
  echo "== conflicts:"
  git diff --name-only --diff-filter=U | sed 's/^/   /'
  echo "   (see docs/FORK.md: the list of upstream files the fork changes)"
  exit 1
fi
export CGO_CFLAGS_ALLOW='-fno-strict-overflow' GOFLAGS=-mod=mod GOPROXY=off
echo "== build"; "$GO" build ./...
echo "== tests"; "$GO" test -count=1 ./src/... 2>&1 | grep -v "no test files"
