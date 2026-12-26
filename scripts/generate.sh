#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
schema=litmus/engine/v1/engine.proto
module=$(go list -m)
protoc -I proto --go_out=. --go_opt="module=$module" \
  --go_opt="M$schema=$module/internal/engine/pb" "$schema"
