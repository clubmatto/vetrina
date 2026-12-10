package cli

const rootUsage = `db-slice moves part of a database somewhere else.

Usage:
  db-slice export --source <dsn> --table <name[:predicate]> [options]
  db-slice load --target <dsn> --from <dir>

Commands:
  export  write a slice bundle from a source database
  load    put a slice bundle into a target database

Run "db-slice export --help" for the export options.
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
