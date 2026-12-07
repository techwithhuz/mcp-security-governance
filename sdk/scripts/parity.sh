#!/usr/bin/env bash
# Runs the Go and npm scanners on the same inputs and fails if their JSON
# reports differ. Usage: sdk/scripts/parity.sh [dir ...]
set -euo pipefail
cd "$(dirname "$0")/.."
targets=("$@")
[ ${#targets[@]} -eq 0 ] && targets=(testdata/fixture-repo ../examples/safe-skills ../examples/malicious-skills)
(cd go && go build -o ../.mcpg-go ./cmd/mcpg)
trap 'rm -f .mcpg-go' EXIT
status=0
for t in "${targets[@]}"; do
  for extra in "" "--category=database" "--category=data"; do
    go_out=$(./.mcpg-go scan "$t" --json $extra)
    js_out=$(node npm/bin/mcpg.js scan "$t" --json $extra)
    if node -e 'const [a,b]=process.argv.slice(1).map(JSON.parse);process.exit(require("node:util").isDeepStrictEqual(a,b)?0:1)' "$go_out" "$js_out"; then
      echo "ok   $t $extra"
    else
      echo "DIFF $t $extra"
      diff <(echo "$go_out") <(echo "$js_out") | head -40 || true
      status=1
    fi
  done
done
exit $status
