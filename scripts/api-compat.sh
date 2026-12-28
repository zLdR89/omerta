#!/bin/sh
# Refuses changes to api/openapi.yaml that break clients of the last release, whose contract is
# api/openapi.released.yaml. When releasing: cp api/openapi.yaml api/openapi.released.yaml
set -eu
cd "$(dirname "$0")/.."
exec go run github.com/oasdiff/oasdiff@v1.46.0 breaking --fail-on ERR \
  api/openapi.released.yaml api/openapi.yaml
