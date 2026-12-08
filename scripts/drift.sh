#!/bin/sh
# Run this repository's tests against another version of the core, to learn
# what a pin bump would break. Needs the network. Works on a copy of HEAD, so
# the pin here is not changed and uncommitted edits are not included.
#
#   scripts/drift.sh main
#   scripts/drift.sh <commit or tag>
set -eu
ref=${1:?usage: scripts/drift.sh CORE-REF}
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git -C "$(dirname "$0")/.." archive HEAD | tar -x -C "$tmp"
cd "$tmp"
go get "github.com/Wayfare-labs/wayfare@$ref"
go mod tidy
echo "testing against $(go list -m github.com/Wayfare-labs/wayfare)"
# The pin is expected to differ; every other failure is drift.
go test -count=1 -skip '^TestCorePinMatchesGoMod$' ./...
