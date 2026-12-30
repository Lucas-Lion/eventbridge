#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

runner=(bash)
if ! command -v go >/dev/null; then
  mkdir -p .cache/go-build .cache/go-mod
  runner=(
    docker run --rm --interactive --network none
    --user "$(id -u):$(id -g)"
    --workdir /workspace
    --mount "type=bind,source=$PWD/go.mod,target=/workspace/go.mod,readonly"
    --mount "type=bind,source=$PWD/internal,target=/workspace/internal,readonly"
    --mount "type=bind,source=$PWD/.cache/go-build,target=/cache/go-build"
    --mount "type=bind,source=$PWD/.cache/go-mod,target=/cache/go-mod"
    --env GOCACHE=/cache/go-build
    --env GOMODCACHE=/cache/go-mod
    --env GOTOOLCHAIN=local
    golang:1.27.5-trixie bash
  )
fi

"${runner[@]}" -euo pipefail <<'GO_CHECKS'
go version
go mod tidy -diff
go list -m
go mod verify
unformatted=$(gofmt -l internal)
if [[ -n "$unformatted" ]]; then
  printf 'Arquivos que precisam de gofmt\n%s\n' "$unformatted"
  exit 1
fi
go build ./...
go vet ./...
go test ./...
go test -race ./...
GO_CHECKS

docker compose config --quiet
