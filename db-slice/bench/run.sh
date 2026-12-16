#!/usr/bin/env bash
# Benchmark one million rows through both halves: export to a bundle, then load
# the bundle into an empty database.
#
# A throwaway Postgres holds two tenants. The big one has 1,000,000 events, the
# small one 10,000, so the slice can be checked for leaving rows behind. Numbers
# are wall clock around the CLI, and bytes are the bundle on disk (Parquet
# compressed with zstd).
#
# Usage: ./bench/run.sh
#
# RUNTIME defaults to auto: a native PostgreSQL from PATH (or PG_BIN) when one
# is available, otherwise Docker. Set RUNTIME=native or RUNTIME=docker to pick.
# KEEP=1 keeps the container or the native data directory around for a look in
# psql.

set -euo pipefail

BENCH_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$BENCH_DIR/.." && pwd)"

WORK_DIR="${WORK_DIR:-/tmp/db-slice-bench}"
CONTAINER="${CONTAINER:-db-slice-bench-postgres}"
PORT="${PORT:-15434}"
IMAGE="${IMAGE:-postgres:17-alpine}"
RUNTIME="${RUNTIME:-auto}"
PG_BIN="${PG_BIN:-}"

case "$WORK_DIR" in
  "" | "/" | "/tmp" | "$HOME")
    echo "refusing to use $WORK_DIR as the work directory" >&2
    exit 1
    ;;
esac

find_native_bin() {
  local tool
  if [ -n "$PG_BIN" ]; then
    for tool in postgres initdb pg_ctl pg_isready psql createdb; do
      if [ ! -x "$PG_BIN/$tool" ]; then
        return 1
      fi
    done

    return 0
  fi

  local initdb
  initdb=$(command -v initdb 2>/dev/null || true)
  if [ -z "$initdb" ]; then
    return 1
  fi

  PG_BIN=$(dirname "$initdb")
  for tool in postgres pg_ctl pg_isready psql createdb; do
    if [ ! -x "$PG_BIN/$tool" ]; then
      return 1
    fi
  done
}

case "$RUNTIME" in
  auto)
    if find_native_bin; then
      RUNTIME=native
    elif command -v docker >/dev/null 2>&1; then
      RUNTIME=docker
    else
      echo "no native PostgreSQL or Docker found" >&2
      exit 1
    fi
    ;;
  native)
    if ! find_native_bin; then
      echo "native PostgreSQL tools not found; set PG_BIN to their directory" >&2
      exit 1
    fi
    ;;
  docker)
    if ! command -v docker >/dev/null 2>&1; then
      echo "docker is required for RUNTIME=docker" >&2
      exit 1
    fi
    ;;
  *)
    echo "unknown RUNTIME=$RUNTIME (expected auto, native, or docker)" >&2
    exit 1
    ;;
esac

if [ "$RUNTIME" = docker ]; then
  SRC="postgres://postgres:secret@127.0.0.1:${PORT}/src?sslmode=disable"
  DST="postgres://postgres:secret@127.0.0.1:${PORT}/dst?sslmode=disable"
else
  SRC="postgres://postgres@127.0.0.1:${PORT}/src?sslmode=disable"
  DST="postgres://postgres@127.0.0.1:${PORT}/dst?sslmode=disable"
fi

PGDATA="$WORK_DIR/pgdata"
BIN="$WORK_DIR/bin/db-slice"
BUNDLE="$WORK_DIR/slice"

now_ms() {
  python3 -c 'import time; print(int(time.time() * 1000))'
}

seconds() {
  python3 -c "print(f'{$1 / 1000:.2f}')"
}

dir_bytes() {
  python3 - "$1" <<'PY'
import os
import sys

total = 0
for root, _, files in os.walk(sys.argv[1]):
    for name in files:
        total += os.path.getsize(os.path.join(root, name))
print(total)
PY
}

human_bytes() {
  python3 - "$1" <<'PY'
import sys

size = int(sys.argv[1])
for unit in ("B", "KiB", "MiB", "GiB"):
    if size < 1024 or unit == "GiB":
        print(f"{size:.1f} {unit}" if unit != "B" else f"{size} B")
        break
    size /= 1024
PY
}

psql_src() {
  if [ "$RUNTIME" = docker ]; then
    docker exec -i "$CONTAINER" psql -X -q -U postgres -d src -v ON_ERROR_STOP=1 "$@"
  else
    "$PG_BIN/psql" -X -q -h 127.0.0.1 -p "$PORT" -U postgres -d src -v ON_ERROR_STOP=1 "$@"
  fi
}

psql_dst() {
  if [ "$RUNTIME" = docker ]; then
    docker exec -i "$CONTAINER" psql -X -q -U postgres -d dst -v ON_ERROR_STOP=1 "$@"
  else
    "$PG_BIN/psql" -X -q -h 127.0.0.1 -p "$PORT" -U postgres -d dst -v ON_ERROR_STOP=1 "$@"
  fi
}

scalar() {
  if [ "$RUNTIME" = docker ]; then
    docker exec "$CONTAINER" psql -X -tA -U postgres -d "$1" -c "$2"
  else
    "$PG_BIN/psql" -X -tA -h 127.0.0.1 -p "$PORT" -U postgres -d "$1" -c "$2"
  fi
}

cleanup() {
  if [ "$RUNTIME" = docker ]; then
    if [ "${KEEP:-0}" = "1" ]; then
      echo "container kept: $CONTAINER (port $PORT)"
      return
    fi
    docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
  else
    if [ "${KEEP:-0}" = "1" ]; then
      echo "Postgres kept: $PGDATA (port $PORT); stop it with: $PG_BIN/pg_ctl -D $PGDATA stop"
      return
    fi
    "$PG_BIN/pg_ctl" -D "$PGDATA" stop -m fast >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

wait_for_postgres() {
  local attempt
  for attempt in $(seq 60); do
    if [ "$RUNTIME" = docker ]; then
      if docker exec "$CONTAINER" pg_isready -U postgres >/dev/null 2>&1; then
        return 0
      fi
    elif "$PG_BIN/pg_isready" -h 127.0.0.1 -p "$PORT" -U postgres >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  echo "timed out waiting for Postgres" >&2
  return 1
}

echo "Preparing $WORK_DIR"
if [ "$RUNTIME" = native ] && [ -f "$PGDATA/postmaster.pid" ]; then
  "$PG_BIN/pg_ctl" -D "$PGDATA" stop -m fast >/dev/null 2>&1 || true
fi
rm -rf "$WORK_DIR"
mkdir -p "$WORK_DIR/bin"

echo "Building db-slice"
(cd "$PROJECT_DIR" && go build -o "$BIN" .)

if [ "$RUNTIME" = docker ]; then
  echo "Starting Postgres ($IMAGE) in Docker"
  docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
  docker run -d --name "$CONTAINER" \
    -e POSTGRES_PASSWORD=secret \
    -e POSTGRES_USER=postgres \
    -p "${PORT}:5432" \
    "$IMAGE" >/dev/null
  wait_for_postgres
  docker exec "$CONTAINER" createdb -U postgres src
  docker exec "$CONTAINER" createdb -U postgres dst
else
  echo "Starting native Postgres ($("$PG_BIN/postgres" --version | awk '{print $3}'))"
  "$PG_BIN/initdb" -D "$PGDATA" -U postgres -A trust --encoding=UTF8 --locale=C >/dev/null
  "$PG_BIN/pg_ctl" -D "$PGDATA" -l "$WORK_DIR/postgres.log" \
    -o "-p $PORT -h 127.0.0.1 -k $WORK_DIR" -w start >/dev/null
  wait_for_postgres
  "$PG_BIN/createdb" -h 127.0.0.1 -p "$PORT" -U postgres src
  "$PG_BIN/createdb" -h 127.0.0.1 -p "$PORT" -U postgres dst
fi

echo "Seeding one million events"
seed_start=$(now_ms)
psql_src < "$BENCH_DIR/seed.sql"
seed_ms=$(( $(now_ms) - seed_start ))

source_rows=$(scalar src "SELECT count(*) FROM events")

echo "Exporting the acme tenant"
export_start=$(now_ms)
"$BIN" export \
  --source "$SRC" \
  --table 'tenants:id = 1' \
  --children 2 \
  --out "$BUNDLE" | tee "$WORK_DIR/export.log"
export_ms=$(( $(now_ms) - export_start ))

bundle_bytes=$(dir_bytes "$BUNDLE")
slice_rows=$(python3 - "$BUNDLE/manifest.json" <<'PY'
import json
import sys

with open(sys.argv[1]) as handle:
    manifest = json.load(handle)
print(sum(table["rows"] for table in manifest["tables"]))
PY
)

echo "Loading into an empty database"
load_start=$(now_ms)
"$BIN" load --target "$DST" --from "$BUNDLE" | tee "$WORK_DIR/load.log"
load_ms=$(( $(now_ms) - load_start ))

src_events=$(scalar src "SELECT count(*) FROM events WHERE account_id <= 990")
dst_events=$(scalar dst "SELECT count(*) FROM events")
dst_accounts=$(scalar dst "SELECT count(*) FROM accounts")
dst_tenants=$(scalar dst "SELECT count(*) FROM tenants")
dst_orphans=$(scalar dst "SELECT count(*) FROM events e LEFT JOIN accounts a ON a.id = e.account_id WHERE a.id IS NULL")
dst_small=$(scalar dst "SELECT count(*) FROM events WHERE account_id > 990")

if [ "$dst_events" != "$src_events" ] || [ "$dst_accounts" != "990" ] || [ "$dst_tenants" != "1" ] || [ "$dst_orphans" != "0" ] || [ "$dst_small" != "0" ]; then
  echo "verification failed: events=$dst_events/$src_events accounts=$dst_accounts tenants=$dst_tenants orphans=$dst_orphans small=$dst_small" >&2
  exit 1
fi

source_version=$(scalar src "SHOW server_version")
go_version=$(cd "$PROJECT_DIR" && go version | awk '{print $3}')
cpu=$(sysctl -n machdep.cpu.brand_string 2>/dev/null || echo unknown)
memory=$(( $(sysctl -n hw.memsize 2>/dev/null || echo 0) / 1024 / 1024 / 1024 ))
if [ "$(uname -s)" = "Darwin" ]; then
  os_name="macOS"
  os_version=$(sw_vers -productVersion)
else
  os_name=$(uname -s)
  os_version=$(uname -r)
fi

if [ "$RUNTIME" = docker ]; then
  docker_version=$(docker --version | awk '{print $3}' | tr -d ',')
  runtime_line="Postgres $source_version on $IMAGE, localhost through Docker $docker_version on $os_name $os_version"
else
  runtime_line="Postgres $source_version native on $os_name $os_version"
fi

export_rate=$(python3 -c "print(f'{$slice_rows / ($export_ms / 1000):,.0f}')")
load_rate=$(python3 -c "print(f'{$slice_rows / ($load_ms / 1000):,.0f}')")

summary="$WORK_DIR/summary.md"
{
  echo "| Step | Wall clock | Rows | Rate | Bytes |"
  echo "| --- | ---: | ---: | ---: | ---: |"
  echo "| Export | $(seconds "$export_ms")s | $slice_rows | $export_rate rows/s | $(human_bytes "$bundle_bytes") |"
  echo "| Load | $(seconds "$load_ms")s | $slice_rows | $load_rate rows/s | |"
  echo
  echo "- $runtime_line"
  echo "- $cpu, ${memory} GiB, Go $go_version"
  echo "- Seed: $(seconds "$seed_ms")s, $source_rows events in the source"
  echo "- Bundle: $BUNDLE ($bundle_bytes bytes), rows per table in manifest.json"
  echo "- Checks: $dst_events of $src_events events for the tenant, $dst_accounts accounts, $dst_tenants tenant, $dst_orphans orphans, $dst_small rows from the other tenant"
} > "$summary"

echo
cat "$summary"
echo
echo "Logs: $WORK_DIR/export.log, $WORK_DIR/load.log"
