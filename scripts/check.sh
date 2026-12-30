#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

umask 077
mkdir -p .cache/go-build .cache/go-mod
export EVENTBRIDGE_UID="$(id -u)" EVENTBRIDGE_GID="$(id -g)"

runner=(
  docker run --rm --interactive
  --user "$EVENTBRIDGE_UID:$EVENTBRIDGE_GID"
  --workdir /workspace
  --mount "type=bind,source=$PWD/go.mod,target=/workspace/go.mod,readonly"
  --mount "type=bind,source=$PWD/go.sum,target=/workspace/go.sum,readonly"
  --mount "type=bind,source=$PWD/cmd,target=/workspace/cmd,readonly"
  --mount "type=bind,source=$PWD/internal,target=/workspace/internal,readonly"
  --mount "type=bind,source=$PWD/migrations,target=/workspace/migrations,readonly"
  --mount "type=bind,source=$PWD/tests,target=/workspace/tests,readonly"
  --mount "type=bind,source=$PWD/.cache/go-build,target=/cache/go-build"
  --mount "type=bind,source=$PWD/.cache/go-mod,target=/cache/go-mod"
  --env GOCACHE=/cache/go-build
  --env GOMODCACHE=/cache/go-mod
  --env GOTOOLCHAIN=local
)
image=golang:1.27.5-trixie

case "${1:-unit}" in
  deps)
    run_id=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
    network=$(docker network create --driver bridge "eventbridge-deps-$run_id")
    trap 'docker network rm "$network" >/dev/null' EXIT
    "${runner[@]}" --network "$network" --env GOPROXY=https://proxy.golang.org \
      --env GOSUMDB=sum.golang.org "$image" bash -euo pipefail <<'GO_DEPS'
go mod download
go mod tidy -diff
go mod verify
GO_DEPS
    ;;
  unit)
    "${runner[@]}" --network none --env GOPROXY=off "$image" bash -euo pipefail <<'GO_CHECKS'
go version
go mod tidy -diff
go list -m
go mod verify
unformatted=$(gofmt -l cmd internal migrations tests)
if [[ -n "$unformatted" ]]; then
  printf 'Arquivos que precisam de gofmt\n%s\n' "$unformatted"
  exit 1
fi
go build ./...
go vet ./...
go vet -tags=integration ./tests/integration/...
go test ./...
go test -race ./...
GO_CHECKS
    docker compose --profile tools config --quiet
    ;;
  integration)
    unset DB_TEST_PASSWORD
    export EVENTBRIDGE_TEST_RUN_ID
    EVENTBRIDGE_TEST_RUN_ID=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
    project="eventbridge-it-$EVENTBRIDGE_TEST_RUN_ID"
    compose=(docker compose -f compose.integration.yaml -p "$project" --env-file .env)
    "${compose[@]}" config --quiet
    if [[ -n $("${compose[@]}" ps -aq) ]]; then
      echo "O projeto de integração já existe."
      exit 1
    fi
    trap '"${compose[@]}" down' EXIT
    "${compose[@]}" up -d --wait --wait-timeout 90 --no-recreate postgres-test
    if ! "${compose[@]}" run --rm --no-deps -T integration; then
      if state=$("${compose[@]}" run --rm --no-deps -T integration go run ./cmd/migrate version) &&
        [[ "$state" == *"dirty=true" ]]; then
        trap - EXIT
        printf 'Estado dirty preservado para diagnóstico no projeto %s\n' "$project"
      fi
      exit 1
    fi
    ;;
  *)
    echo 'Uso do script'
    echo 'bash scripts/check.sh [deps|unit|integration]'
    exit 2
    ;;
esac
