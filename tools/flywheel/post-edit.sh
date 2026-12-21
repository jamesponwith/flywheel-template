#!/usr/bin/env bash
# PostToolUse hook: check the Go file an agent just edited, so the agent sees
# the failure on the edit that caused it, not several edits later at Stop or
# at commit. Exit 2 hands stderr back to the agent; every other path is silent.
# Hard enforcement beats a CLAUDE.md line the agent may forget (ai-laws, law 3).
set -uo pipefail

# ponytail: grep over the hook JSON, not a parser — the first file_path is
# tool_input's, and a path containing a quote is skipped. jq if that bites.
f=$(grep -o '"file_path"[[:space:]]*:[[:space:]]*"[^"]*"' | head -1 | sed 's/.*"\([^"]*\)"$/\1/')
case $f in *.go) ;; *) exit 0 ;; esac
[ -f "$f" ] || exit 0
# Files outside the project are not ours to judge (no go.mod to vet against).
case $f in "${CLAUDE_PROJECT_DIR:-$PWD}"/*) ;; *) exit 0 ;; esac

if out=$(gofmt -l "$f") && [ -n "$out" ]; then
  echo "unformatted: $f (run gofmt -w)" >&2
  exit 2
fi
if ! out=$(cd "$(dirname "$f")" && go vet . 2>&1); then
  # A directory that is all build-tagged (tools.go, a go:build ignore
  # generator) has no default-build package; go vet ./... skips it, so do we.
  case $out in *"build constraints exclude all Go files"*) exit 0 ;; esac
  echo "go vet failed for $(dirname "$f"):" >&2
  echo "$out" >&2
  exit 2
fi
