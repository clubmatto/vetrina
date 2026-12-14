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
# KEEP=1 keeps the container around for a look in psql.

set -euo pipefail

BENCH_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_DIR="$(cd "$BENCH_DIR/.." && pwd)"

WORK_DIR="${WORK_DIR:-/tmp/db-slice-bench}"
CONTAINER="${CONTAINER:-db-slice-bench-postgres}"
PORT="${PORT:-15434}"
IMAGE="${IMAGE:-postgres:17-alpine}"

SRC="postgres://postgres:secret@127.0.0.1:${PORT}/src?sslmode=disable"
DST="postgres://postgres:secret@127.0.0.1:${PORT}/dst?sslmode=disable"

case "$WORK_DIR" in
  "" | "/" | "/tmp" | "$HOME")
    echo "refusing to use $WORK_DIR as the work directory" >&2
    exit 1
    ;;
esac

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
  docker exec -i "$CONTAINER" psql -q -U postgres -d src -v ON_ERROR_STOP=1 "$@"
}

psql_dst() {
  docker exec -i "$CONTAINER" psql -q -U postgres -d dst -v ON_ERROR_STOP=1 "$@"
}

scalar() {
  docker exec "$CONTAINER" psql -tA -U postgres -d "$1" -c "$2"
}

cleanup() {
  if [ "${KEEP:-0}" = "1" ]; then
    echo "container kept: $CONTAINER (port $PORT)"
    return
  fi
  docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
}
trap cleanup EXIT

wait_for_postgres() {
  local attempt
  for attempt in $(seq 60); do
    if docker exec "$CONTAINER" pg_isready -U postgres >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  echo "timed out waiting for Postgres" >&2
  return 1
}

if ! command -v docker >/dev/null 2>&1; then
  echo "docker is required" >&2
  exit 1
fi

echo "Preparing $WORK_DIR"
rm -rf "$WORK_DIR"
mkdir -p "$WORK_DIR/bin"

echo "Building db-slice"
(cd "$PROJECT_DIR" && go build -o "$BIN" .)

echo "Starting Postgres ($IMAGE)"
docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
docker run -d --name "$CONTAINER" \
  -e POSTGRES_PASSWORD=secret \
  -e POSTGRES_USER=postgres \
  -p "${PORT}:5432" \
  "$IMAGE" >/dev/null
wait_for_postgres

docker exec "$CONTAINER" createdb -U postgres src
docker exec "$CONTAINER" createdb -U postgres dst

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
os_version=$(sw_vers -productVersion 2>/dev/null || uname -sr)
docker_version=$(docker --version | awk '{print $3}' | tr -d ',')

export_rate=$(python3 -c "print(f'{$slice_rows / ($export_ms / 1000):,.0f}')")
load_rate=$(python3 -c "print(f'{$slice_rows / ($load_ms / 1000):,.0f}')")

summary="$WORK_DIR/summary.md"
{
  echo "| Step | Wall clock | Rows | Rate | Bytes |"
  echo "| --- | ---: | ---: | ---: | ---: |"
  echo "| Export | $(seconds "$export_ms")s | $slice_rows | $export_rate rows/s | $(human_bytes "$bundle_bytes") |"
  echo "| Load | $(seconds "$load_ms")s | $slice_rows | $load_rate rows/s | |"
  echo
  echo "- Postgres $source_version on $IMAGE, localhost through Docker $docker_version on macOS $os_version"
  echo "- $cpu, ${memory} GiB, Go $go_version"
  echo "- Seed: $(seconds "$seed_ms")s, $source_rows events in the source"
  echo "- Bundle: $BUNDLE ($bundle_bytes bytes), rows per table in manifest.json"
  echo "- Checks: $dst_events of $src_events events for the tenant, $dst_accounts accounts, $dst_tenants tenant, $dst_orphans orphans, $dst_small rows from the other tenant"
} > "$summary"

echo
cat "$summary"
echo
echo "Logs: $WORK_DIR/export.log, $WORK_DIR/load.log"
