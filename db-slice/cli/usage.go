package cli

const rootUsage = `db-slice moves part of a database somewhere else.

Usage:
  db-slice export --source <dsn> --table <name[:predicate]> [options]
  db-slice load --target <dsn> --from <dir>

Commands:
  export  write a slice bundle from a source database
  load    put a slice bundle into a target database

Run "db-slice export --help" or "db-slice load --help" for the options.
`

const exportUsage = `db-slice export writes a slice bundle from a source database.

Usage:
  db-slice export --source <dsn> --table <name[:predicate]> [options]

A table spec is a table name, optionally followed by a colon and a SQL predicate
that cuts the table. Repeat --table for more roots. Foreign keys are followed to
keep the slice consistent: every parent, and children to the depth set by
--children.

Options:
`

const exportUsageFooter = `
Exit codes:
  0  the slice was written
  1  the tool refused to write the slice
  2  the slice could not be written

Examples:
  db-slice export --source "$PROD" --table 'orders:tenant_id = 42' --out ./slice
  db-slice export --source "$PROD" --table orders --children 0 --dry-run
`

const loadUsage = `db-slice load creates the target schema and loads a slice bundle into it.

Usage:
  db-slice load --target <dsn> --from <dir>

The load runs in one transaction. It refuses a target that already holds one of
the bundle's tables, and adds the bundle's constraints after the rows.

Options:
`

const loadUsageFooter = `
Exit codes:
  0  the slice was loaded
  1  the tool refused to load the slice
  2  the slice could not be loaded

Examples:
  db-slice load --target "$LOCAL" --from ./slice
`
