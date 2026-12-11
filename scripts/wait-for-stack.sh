#!/usr/bin/env bash
# Blocks until Postgres, Redis and LocalStack in the compose stack accept connections.
#
# This polls with `compose exec` instead of relying on `compose up --wait`, because
# container healthchecks are only scheduled when the runtime has a systemd cgroup
# manager; rootless podman on cgroupfs never runs them and --wait hangs forever.
set -euo pipefail

compose=${COMPOSE:-docker compose}
deadline=$((SECONDS + ${WAIT_TIMEOUT:-120}))

wait_for() {
  local name=$1
  shift
  until $compose exec -T "$@" >/dev/null 2>&1; do
    if ((SECONDS >= deadline)); then
      echo "timed out waiting for ${name}" >&2
      exit 1
    fi
    sleep 1
  done
  echo "${name} is ready"
}

# -h 127.0.0.1: the image's init phase runs a temporary server on the unix socket
# only; checking over TCP avoids reporting ready before the real server is up.
wait_for postgres postgres pg_isready -h 127.0.0.1 -U maach -d maach
wait_for redis redis redis-cli ping
wait_for localstack localstack curl -fsS http://localhost:4566/_localstack/health
