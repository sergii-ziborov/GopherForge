#!/usr/bin/env bash
# Runs a transcript of lab prompts through the DevOps shell's simulated cluster
# and prints each prompt's output. Usage: scripts/k8s_try.sh FILE
# Lines starting with "$ " start a prompt; a prompt ending in " #!fail" must fail.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
FILE="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
GO="${GOPHERFORGE_SHELL_GO:-$HOME/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.3.darwin-arm64/bin/go}"
cd "$ROOT/packages/devops-shell"
TRY_FILE="$FILE" GOTOOLCHAIN=local "$GO" test -run '^TestTry$' -count=1 -v . 2>&1 | grep -v '^=== RUN\|^--- PASS\|^PASS$\|^ok \|^--- FAIL: TestTry\|try_test.go' || true
