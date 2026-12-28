#!/usr/bin/env bash
# Fails unless every function, and so every line, is covered by the tests.
set -euo pipefail
profile="$(mktemp)"
trap 'rm -f "$profile"' EXIT
go test -race -count=1 -coverprofile="$profile" ./...
go tool cover -func="$profile" | tee /dev/stderr | awk '
  $NF != "100.0%" { bad = 1; print "not fully covered: " $0 > "/dev/stderr" }
  END { exit bad }'
echo "coverage: 100% of lines and functions"
