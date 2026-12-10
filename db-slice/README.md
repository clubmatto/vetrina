# DB Slice

Move part of a database somewhere else.

`db-slice` takes a filtered, referentially consistent slice of a database and
loads it into another one. You name the tables and the predicates that cut them;
the tool follows foreign keys so the slice does not arrive broken. The artifact
is a bundle directory on disk, always: a manifest and one NDJSON file per table.

v1 works within one engine. The Pro build crosses engines.

## Status

The slice spec and the `--dry-run` plan are in. `export` requires `--dry-run`
for now; the read and write paths are next.

## Usage

```bash
db-slice export --source "$PROD" --table 'orders:tenant_id = 42' --out ./slice
db-slice load --target "$LOCAL" --from ./slice
```

A table spec is `name` or `name:predicate`, where the predicate is SQL that cuts
the table. Repeat `--table` for more roots. Foreign keys are followed: every
parent, and children to `--children` levels.

Run `db-slice export --help` for the flags.

## Development

```bash
make test
make lint
make build
make ci
```

## License

MIT. See [LICENSE](LICENSE).
