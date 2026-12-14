#!/usr/bin/env bash
set -euo pipefail

# A slice needs a source to cut and an empty target to fill, so one container
# holds both: src holds two tenants, dst stays empty. Container name and host
# port are fixed so the tape can source env.sh instead of parsing docker output.

DEMO_DIR="/tmp/db-slice-demo"
DB_SLICE_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../db-slice" && pwd)"

CONTAINER="db-slice-demo-postgres"
PORT=15436

setup() {
  local project_dir="$1"
  shift

  build_binary
  seed "$project_dir"
  write_env

  echo "  -> demo environment ready at $DEMO_DIR/env.sh"
}

build_binary() {
  echo "Building db-slice..."
  mkdir -p "$DEMO_DIR/bin"
  (cd "$DB_SLICE_DIR" && go build -o "$DEMO_DIR/bin/db-slice" .)
  echo "  -> $DEMO_DIR/bin/db-slice"
}

# wait_for polls until a command succeeds, so a slow container start does not
# turn into a confusing failure halfway through seeding.
wait_for() {
  local description="$1"
  shift
  local attempt
  for attempt in $(seq 60); do
    if "$@" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  echo "timed out waiting for $description" >&2
  return 1
}

seed() {
  local project_dir="$1"

  echo "Starting Postgres..."
  docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
  docker run -d --name "$CONTAINER" \
    -e POSTGRES_PASSWORD=secret \
    -e POSTGRES_USER=postgres \
    -p "$PORT:5432" \
    postgres:17-alpine >/dev/null

  wait_for "Postgres" docker exec "$CONTAINER" pg_isready -U postgres

  docker exec "$CONTAINER" createdb -U postgres src
  docker exec "$CONTAINER" createdb -U postgres dst
  docker exec -i "$CONTAINER" psql -q -U postgres -d src -v ON_ERROR_STOP=1 \
    < "$project_dir/seed.sql"

  echo "  -> Postgres ready on port $PORT"
}

# env.sh carries the DSNs and a client per database, so a tape can show the rows
# without spelling out a connection string on screen.
write_env() {
  cat > "$DEMO_DIR/env.sh" <<EOF
export SRC="postgres://postgres:secret@127.0.0.1:$PORT/src?sslmode=disable"
export DST="postgres://postgres:secret@127.0.0.1:$PORT/dst?sslmode=disable"
export PSQL="psql -X \$SRC"
export DPSQL="psql -X \$DST"
export Q="psql -X \$SRC -c"
export D="psql -X \$DST -c"
EOF
}

cleanup() {
  echo "Removing demo container..."
  docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
  rm -rf "$DEMO_DIR"
}
