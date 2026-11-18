#!/bin/sh
set -eu

# Buildx options (tags, --push or --output) are supplied by the caller.
cd "$(dirname "$0")/.."
platforms=linux/amd64,linux/amd64/v2,linux/amd64/v3,linux/arm64,linux/arm/v6,linux/arm/v7,linux/386,linux/loong64,linux/riscv64,linux/ppc64le,linux/s390x
exec docker buildx build --platform "$platforms" "$@" .
