package pg

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/lib/pq"

	"matto.club/vetrina/db-slice/bundle"
	"matto.club/vetrina/db-slice/closure"
	"matto.club/vetrina/db-slice/slice"
	"matto.club/vetrina/schema"
)

// chunkRows is how many rows one read query returns. Export pages through a
// table instead of holding the result in memory.
const chunkRows = 1000

// keyBatch caps how many key rows go into one insert.
const keyBatch = 500

// Geometry of a qualified table name and of a generated slice id.
const (
	qualifiedParts = 2
	sliceIDBytes   = 16
)

// The sampling seed has to land in [-1, 1], which is what setseed accepts.
const (
	sampleSeedRange  = 2_000_001
	sampleSeedSpan   = 2_000_000
	sampleSeedOffset = 0.5
)

// Progress reports one table finished.
type Progress struct {
	Table string
	Rows  int64
	Bytes int64
}

// ExportOptions is one export run.
type ExportOptions struct {
	Spec   slice.Spec
	Plan   *closure.Plan
	Out    string
	Seed   int64
	Chunk  int
	Report func(Progress)
}

// Export reads the slice from Postgres and writes a bundle.
func Export(ctx context.Context, db *sql.DB, cat *schema.Catalog, opts ExportOptions) (*bundle.Manifest, error) {
	ex, err := newExporter(ctx, db, cat, opts)
	if err != nil {
		return nil, err
	}
	defer ex.close()

	if err := ex.prepare(ctx); err != nil {
		return nil, err
	}

	writer, err := bundle.Create(opts.Out, ex.manifest())
	if err != nil {
		return nil, err
	}

	ex.writer = writer

	order, err := ex.readOrder()
	if err != nil {
		return nil, err
	}

	for _, index := range order {
		if err := ex.exportTable(ctx, index); err != nil {
			return nil, err
		}

		if opts.Report != nil {
			table := ex.tables[index]
			opts.Report(Progress{Table: table.name, Rows: table.rows, Bytes: table.bytes})
		}
	}

	if err := writer.Finish(); err != nil {
		return nil, err
	}

	manifest := writer.Manifest()

	return &manifest, nil
}

// tablePlan is one table prepared for reading.
type tablePlan struct {
	name     string
	role     closure.Role
	depth    int
	columns  []schema.Column
	kept     map[string]bool
	data     []string
	read     []string
	pk       []string
	cursor   []string
	entry    []int
	incoming []int
	populate []int
	rows     int64
	bytes    int64
}

// edge is one foreign key between two included tables. Its key table holds the
// parent's referenced columns, filled as the child is read.
type edge struct {
	child      string
	parent     string
	childCols  []string
	parentCols []string
	table      string
	rows       [][]string
}

type exporter struct {
	conn   *sql.Conn
	cat    *schema.Catalog
	spec   slice.Spec
	opts   ExportOptions
	writer *bundle.Writer
	tables []*tablePlan
	edges  []*edge
	byName map[string]*tablePlan
	seed   int64
}

func newExporter(ctx context.Context, db *sql.DB, cat *schema.Catalog, opts ExportOptions) (*exporter, error) {
	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("hold a connection: %w", err)
	}

	ex := &exporter{conn: conn, cat: cat, spec: opts.Spec, opts: opts, seed: opts.Seed}
	if ex.opts.Chunk <= 0 {
		ex.opts.Chunk = chunkRows
	}

	if err := ex.buildTables(); err != nil {
		_ = conn.Close()

		return nil, err
	}

	return ex, nil
}

func (ex *exporter) close() {
	_ = ex.conn.Close()
}

func (ex *exporter) buildTables() error {
	ex.byName = make(map[string]*tablePlan, len(ex.opts.Plan.Tables))
	ex.tables = make([]*tablePlan, 0, len(ex.opts.Plan.Tables))

	for _, table := range ex.opts.Plan.Tables {
		entry, err := ex.systemTable(table.Name)
		if err != nil {
			return err
		}
		if entry.Kind == schema.TablePartitioned {
			return fmt.Errorf("table %q is partitioned; partitioned tables are not supported yet", table.Name)
		}

		kept, err := keptColumns(entry, ex.columnSet(table.Name))
		if err != nil {
			return err
		}

		plan := &tablePlan{
			name:    table.Name,
			role:    table.Role,
			depth:   table.Depth,
			columns: entry.Columns,
			kept:    kept,
		}

		plan.pk = ex.cat.PrimaryKey(table.Name)
		if len(plan.pk) > 0 {
			plan.cursor = plan.pk
		} else {
			plan.cursor = []string{"ctid"}
		}

		ex.tables = append(ex.tables, plan)
		ex.byName[table.Name] = plan
	}

	if err := ex.validateColumnTables(); err != nil {
		return err
	}

	if err := ex.buildEdges(); err != nil {
		return err
	}

	if err := ex.validateTraversal(); err != nil {
		return err
	}

	ex.buildReadColumns()

	return nil
}

// validateColumnTables catches a --columns for a table the closure never
// pulled in, which the spec alone cannot see.
func (ex *exporter) validateColumnTables() error {
	for name := range ex.spec.Columns {
		table, err := ex.cat.Lookup(name)
		if err != nil {
			return err
		}
		if _, included := ex.byName[table.Key()]; !included {
			return fmt.Errorf("columns were given for %q, which is not in the slice", name)
		}
	}

	return nil
}

// columnSet resolves a per-table column selection whether the spec named the
// table by its qualified key or by its unqualified name.
func (ex *exporter) columnSet(name string) slice.ColumnSet {
	if set, ok := ex.spec.Columns[name]; ok {
		return set
	}

	for key, set := range ex.spec.Columns {
		table, err := ex.cat.Lookup(key)
		if err == nil && table.Key() == name {
			return set
		}
	}

	return slice.ColumnSet{}
}

func (ex *exporter) validateTraversal() error {
	for _, plan := range ex.tables {
		switch {
		case plan.role == closure.RoleChild && len(plan.entry) == 0:
			return fmt.Errorf("table %q has no parent to read it from", plan.name)
		case plan.role == closure.RoleParent && len(plan.incoming) == 0:
			return fmt.Errorf("table %q has no child to read it from", plan.name)
		}
	}

	return nil
}

func (ex *exporter) systemTable(name string) (*schema.Table, error) {
	if table := ex.cat.Table(name); table != nil {
		return table, nil
	}

	return nil, fmt.Errorf("table %q is not in the source", name)
}

// buildEdges records every foreign key whose two sides are in the slice.
func (ex *exporter) buildEdges() error {
	for _, plan := range ex.tables {
		for _, fk := range ex.cat.Parents(plan.name) {
			parent, ok := ex.byName[fk.ParentKey()]
			if !ok || parent.role == closure.RoleReference || plan.role == closure.RoleReference {
				continue
			}

			index := len(ex.edges)
			e := &edge{
				child:      plan.name,
				parent:     parent.name,
				childCols:  fk.ChildColumns,
				parentCols: fk.ParentColumns,
				table:      fmt.Sprintf("db_slice_keys_%d", index),
			}
			ex.edges = append(ex.edges, e)
			parent.incoming = append(parent.incoming, index)

			// The key table holds the included parent rows. A parent with a
			// fixed row set fills it when it is read; a parent pulled up from
			// below fills it from the child, and is read afterwards.
			if hasFixedRows(parent) {
				parent.populate = append(parent.populate, index)
				plan.entry = append(plan.entry, index)
			} else {
				plan.populate = append(plan.populate, index)
			}
		}
	}

	return nil
}

// hasFixedRows reports whether a table's rows come from its role rather than
// from the rows that reference it: roots, reference tables, and children
// pulled down from a root.
func hasFixedRows(plan *tablePlan) bool {
	return plan.role == closure.RoleRoot ||
		plan.role == closure.RoleReference ||
		plan.role == closure.RoleChild
}

// readGraph is the read order constraint: an edge from a to b means a must be
// read before b.
type readGraph struct {
	names   []string
	edges   map[string]map[string]bool
	degrees map[string]int
}

func (g *readGraph) add(from, to string) {
	if g.edges[from] == nil {
		g.edges[from] = make(map[string]bool)
	}
	if g.edges[from][to] {
		return
	}

	g.edges[from][to] = true
	g.degrees[to]++
}

// take removes and returns the first ready table in name order.
func (g *readGraph) take() (string, bool) {
	for _, name := range g.names {
		if g.degrees[name] == 0 {
			g.degrees[name] = -1

			return name, true
		}
	}

	return "", false
}

// readOrder orders the reads so every key table is filled before it is joined:
// a parent with fixed rows is read before its children, a parent pulled up from
// below is read after them.
func (ex *exporter) readOrder() ([]int, error) {
	graph := ex.readGraph()

	order := make([]int, 0, len(graph.names))
	for len(order) < len(graph.names) {
		next, ok := graph.take()
		if !ok {
			return nil, fmt.Errorf("the slice has a foreign key cycle; exporting one is not supported yet")
		}

		order = append(order, ex.indexOf(next))

		for to := range graph.edges[next] {
			graph.degrees[to]--
		}
	}

	return order, nil
}

func (ex *exporter) readGraph() *readGraph {
	graph := &readGraph{
		edges:   make(map[string]map[string]bool, len(ex.tables)),
		degrees: make(map[string]int, len(ex.tables)),
	}

	for name := range ex.byName {
		graph.names = append(graph.names, name)
	}
	sort.Strings(graph.names)

	for _, name := range graph.names {
		graph.degrees[name] = 0
	}

	for _, e := range ex.edges {
		if hasFixedRows(ex.byName[e.parent]) {
			graph.add(e.parent, e.child)
		} else {
			graph.add(e.child, e.parent)
		}
	}

	return graph
}

func (ex *exporter) indexOf(name string) int {
	for i, plan := range ex.tables {
		if plan.name == name {
			return i
		}
	}

	return -1
}

// buildReadColumns is the union of the columns written, the cursor, and the
// foreign keys needed to fill and join the key tables.
func (ex *exporter) buildReadColumns() {
	for _, plan := range ex.tables {
		needed := ex.keptReadColumns(plan)
		ex.addJoinColumns(plan, needed)

		plan.read = make([]string, 0, len(needed))
		for _, column := range plan.columns {
			if needed[column.Name] {
				plan.read = append(plan.read, column.Name)
			}
		}
	}
}

func (ex *exporter) keptReadColumns(plan *tablePlan) map[string]bool {
	needed := make(map[string]bool, len(plan.kept))

	for _, column := range plan.columns {
		if !plan.kept[column.Name] {
			continue
		}

		needed[column.Name] = true
		if column.Generation == schema.GenerationNone {
			plan.data = append(plan.data, column.Name)
		}
	}

	for _, name := range plan.cursor {
		needed[name] = true
	}

	return needed
}

func (ex *exporter) addJoinColumns(plan *tablePlan, needed map[string]bool) {
	for _, index := range plan.populate {
		for _, name := range ex.keyColumns(plan, ex.edges[index]) {
			needed[name] = true
		}
	}

	for _, index := range plan.entry {
		for _, name := range ex.edges[index].childCols {
			needed[name] = true
		}
	}

	if plan.role != closure.RoleParent {
		return
	}

	for _, index := range plan.incoming {
		for _, name := range ex.edges[index].parentCols {
			needed[name] = true
		}
	}
}

// prepare starts the session state the read relies on: the key tables and the
// sampling seed.
func (ex *exporter) prepare(ctx context.Context) error {
	for _, e := range ex.edges {
		if err := ex.createKeyTable(ctx, e); err != nil {
			return err
		}
	}

	if ex.spec.Sample < slice.FullSample {
		seed := float64(ex.seed%sampleSeedRange)/sampleSeedSpan - sampleSeedOffset
		if _, err := ex.conn.ExecContext(ctx, "SELECT setseed($1)", seed); err != nil {
			return fmt.Errorf("set sample seed: %w", err)
		}
	}

	return nil
}

func (ex *exporter) createKeyTable(ctx context.Context, e *edge) error {
	parent := ex.byName[e.parent]
	columns := make([]string, 0, len(e.parentCols)+1)

	for _, name := range e.parentCols {
		column := findColumn(parent, name)
		if column == nil {
			return fmt.Errorf("foreign key on %q names unknown column %q", parent.name, name)
		}

		columns = append(columns, fmt.Sprintf("%s %s", pq.QuoteIdentifier(name), column.Type))
	}

	columns = append(columns, "PRIMARY KEY ("+quotedList(e.parentCols)+")")

	query := fmt.Sprintf("CREATE TEMP TABLE %s (%s)",
		pq.QuoteIdentifier(e.table), strings.Join(columns, ", "))

	if _, err := ex.conn.ExecContext(ctx, query); err != nil {
		return fmt.Errorf("create key table for %q: %w", e.parent, err)
	}

	return nil
}

func (ex *exporter) exportTable(ctx context.Context, index int) error {
	plan := ex.tables[index]

	table, err := ex.writer.TableWriter(index)
	if err != nil {
		return err
	}

	rows, bytes, checksum, err := ex.readTable(ctx, plan, table)
	if err != nil {
		_, _, _, _ = table.Close()

		return err
	}

	if err := ex.writer.CompleteTable(index, rows, bytes, checksum); err != nil {
		return err
	}

	plan.rows, plan.bytes = rows, bytes

	return nil
}

// readTable pages through one table in a repeatable read transaction, so a
// concurrent write cannot make a page repeat or skip a row.
func (ex *exporter) readTable(ctx context.Context, plan *tablePlan,
	table *bundle.TableWriter,
) (rows, bytes int64, checksum string, err error) {
	tx, err := ex.conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return 0, 0, "", fmt.Errorf("start transaction for %q: %w", plan.name, err)
	}
	defer func() { _ = tx.Rollback() }()

	var cursor []string

	for {
		query, args, names := ex.readQuery(plan, cursor)

		result, err := tx.QueryContext(ctx, query, args...)
		if err != nil {
			return 0, 0, "", fmt.Errorf("read %q: %w", plan.name, err)
		}

		count, last, err := ex.writeChunk(plan, table, names, result)
		_ = result.Close()

		if err != nil {
			return 0, 0, "", err
		}

		if err := ex.flushKeys(ctx, tx, plan); err != nil {
			return 0, 0, "", err
		}

		if count < ex.opts.Chunk {
			break
		}
		if len(last) == 0 {
			return 0, 0, "", fmt.Errorf("read %q: pagination made no progress", plan.name)
		}

		cursor = last
	}

	rows, bytes, checksum, err = table.Close()
	if err != nil {
		return 0, 0, "", err
	}

	if err := tx.Commit(); err != nil {
		return 0, 0, "", fmt.Errorf("commit %q: %w", plan.name, err)
	}

	return rows, bytes, checksum, nil
}

// readQuery builds one page of a table read, and returns the name of every
// selected column in select order.
func (ex *exporter) readQuery(plan *tablePlan, cursor []string) (string, []any, []string) {
	selected := make([]string, 0, len(plan.read)+len(plan.cursor))
	names := make([]string, 0, len(plan.read)+len(plan.cursor))
	seen := make(map[string]bool, len(plan.read)+len(plan.cursor))

	for _, name := range plan.cursor {
		selected = append(selected, cursorExpr(name))
		names = append(names, name)
		seen[name] = true
	}

	for _, name := range plan.read {
		if seen[name] {
			continue
		}

		selected = append(selected, fmt.Sprintf("t.%s::text", pq.QuoteIdentifier(name)))
		names = append(names, name)
	}

	where, args := ex.readFilter(plan)
	if len(cursor) > 0 {
		clause, cursorArgs := cursorFilter(plan, len(args), cursor)
		where = append(where, clause)
		args = append(args, cursorArgs...)
	}

	if ex.spec.Sample < 100 && plan.role == closure.RoleRoot {
		args = append(args, float64(ex.spec.Sample)/float64(slice.FullSample))
		where = append(where, fmt.Sprintf("random() < $%d", len(args)))
	}

	query := "SELECT " + strings.Join(selected, ", ") +
		" FROM " + quoteTable(plan.name) + " AS t"
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}

	query += " ORDER BY " + orderBy(plan)
	query += fmt.Sprintf(" LIMIT %d", ex.opts.Chunk)

	return query, args, names
}

// readFilter is the part of the where clause that does not move between pages.
func (ex *exporter) readFilter(plan *tablePlan) ([]string, []any) {
	switch plan.role {
	case closure.RoleRoot:
		if predicate := ex.rootPredicate(plan.name); predicate != "" {
			return []string{"(" + predicate + ")"}, nil
		}

		return nil, nil
	case closure.RoleReference:
		return nil, nil
	}

	clauses := ex.edgeClauses(plan)
	if len(clauses) == 0 {
		return nil, nil
	}

	return []string{"(" + strings.Join(clauses, " OR ") + ")"}, nil
}

func (ex *exporter) rootPredicate(name string) string {
	for _, root := range ex.spec.Roots {
		if root.Predicate == "" {
			continue
		}

		if table, err := ex.cat.Lookup(root.Table); err == nil && table.Key() == name {
			return root.Predicate
		}
	}

	return ""
}

func (ex *exporter) edgeClauses(plan *tablePlan) []string {
	edges := plan.entry
	target := func(e *edge) []string { return e.childCols }

	if plan.role == closure.RoleParent {
		edges = plan.incoming
		target = func(e *edge) []string { return e.parentCols }
	}

	clauses := make([]string, 0, len(edges))
	for _, index := range edges {
		e := ex.edges[index]
		clauses = append(clauses, existsClause(e, target(e)))
	}

	return clauses
}

func existsClause(e *edge, target []string) string {
	conditions := make([]string, 0, len(target))
	for i, name := range target {
		conditions = append(conditions, fmt.Sprintf("k.%s = t.%s",
			pq.QuoteIdentifier(e.parentCols[i]), pq.QuoteIdentifier(name)))
	}

	return fmt.Sprintf("EXISTS (SELECT 1 FROM %s AS k WHERE %s)",
		pq.QuoteIdentifier(e.table), strings.Join(conditions, " AND "))
}

func cursorExpr(name string) string {
	if name == "ctid" {
		return "t.ctid::text"
	}

	return fmt.Sprintf("t.%s::text", pq.QuoteIdentifier(name))
}

func orderBy(plan *tablePlan) string {
	if len(plan.pk) == 0 {
		return "t.ctid"
	}

	columns := make([]string, len(plan.pk))
	for i, name := range plan.pk {
		columns[i] = "t." + pq.QuoteIdentifier(name)
	}

	return strings.Join(columns, ", ")
}

func cursorFilter(plan *tablePlan, offset int, cursor []string) (string, []any) {
	if len(plan.pk) == 0 {
		return fmt.Sprintf("t.ctid > CAST($%d AS tid)", offset+1), []any{cursor[0]}
	}

	placeholders := make([]string, len(plan.pk))

	args := make([]any, len(plan.pk))
	for i, name := range plan.pk {
		column := findColumn(plan, name)
		placeholders[i] = fmt.Sprintf("CAST($%d AS %s)", offset+i+1, column.Type)
		args[i] = cursor[i]
	}

	if len(plan.pk) == 1 {
		return fmt.Sprintf("t.%s > %s", pq.QuoteIdentifier(plan.pk[0]), placeholders[0]), args
	}

	return fmt.Sprintf("(t.%s) > (%s)", quotedList(plan.pk), strings.Join(placeholders, ", ")), args
}

// writeChunk streams the rows of one page into the bundle and the key tables.
func (ex *exporter) writeChunk(plan *tablePlan, table *bundle.TableWriter,
	names []string, rows *sql.Rows,
) (int, []string, error) {
	destinations := make([]sql.NullString, len(names))

	pointers := make([]any, len(destinations))
	for i := range destinations {
		pointers[i] = &destinations[i]
	}

	count := 0
	cursor := make([]string, len(plan.cursor))

	for rows.Next() {
		if err := rows.Scan(pointers...); err != nil {
			return 0, nil, fmt.Errorf("scan %q: %w", plan.name, err)
		}

		for i := range plan.cursor {
			cursor[i] = destinations[i].String
		}

		if err := ex.writeRow(plan, table, scanValues(names, destinations)); err != nil {
			return 0, nil, err
		}

		count++
	}

	if err := rows.Err(); err != nil {
		return 0, nil, fmt.Errorf("read %q: %w", plan.name, err)
	}

	if count == 0 {
		return 0, nil, nil
	}

	return count, cursor, nil
}

func scanValues(names []string, destinations []sql.NullString) map[string]*string {
	values := make(map[string]*string, len(destinations))
	for i, destination := range destinations {
		if destination.Valid {
			value := destination.String
			values[names[i]] = &value

			continue
		}

		values[names[i]] = nil
	}

	return values
}

func (ex *exporter) writeRow(plan *tablePlan, table *bundle.TableWriter, values map[string]*string) error {
	line, err := json.Marshal(rowValues(plan, values))
	if err != nil {
		return fmt.Errorf("encode %q: %w", plan.name, err)
	}

	if err := table.WriteLine(line); err != nil {
		return err
	}

	for _, index := range plan.populate {
		ex.collectKey(plan, ex.edges[index], values)
	}

	return nil
}

func rowValues(plan *tablePlan, values map[string]*string) map[string]*string {
	row := make(map[string]*string, len(plan.data))
	for _, name := range plan.data {
		row[name] = values[name]
	}

	return row
}

// keyColumns is the side of an edge the key table is filled from.
func (ex *exporter) keyColumns(plan *tablePlan, e *edge) []string {
	if e.parent == plan.name && hasFixedRows(plan) {
		return e.parentCols
	}

	return e.childCols
}

func (ex *exporter) collectKey(plan *tablePlan, e *edge, values map[string]*string) {
	columns := ex.keyColumns(plan, e)

	key := make([]string, len(columns))
	for i, name := range columns {
		value := values[name]
		if value == nil {
			return
		}

		key[i] = *value
	}

	e.rows = append(e.rows, key)
}

// flushKeys inserts this table's collected key rows into their tables.
func (ex *exporter) flushKeys(ctx context.Context, tx *sql.Tx, plan *tablePlan) error {
	for _, index := range plan.populate {
		if err := ex.insertKeys(ctx, tx, ex.edges[index]); err != nil {
			return err
		}
	}

	return nil
}

func (ex *exporter) insertKeys(ctx context.Context, tx *sql.Tx, e *edge) error {
	for len(e.rows) > 0 {
		size := min(len(e.rows), keyBatch)
		if err := ex.insertKeyBatch(ctx, tx, e, e.rows[:size]); err != nil {
			return err
		}

		e.rows = e.rows[size:]
	}

	return nil
}

func (ex *exporter) insertKeyBatch(ctx context.Context, tx *sql.Tx, e *edge, rows [][]string) error {
	parent := ex.byName[e.parent]
	columns := make([]string, len(e.parentCols))
	casts := make([]string, len(e.parentCols))

	for i, name := range e.parentCols {
		column := findColumn(parent, name)
		if column == nil {
			return fmt.Errorf("key table for %q names unknown column %q", parent.name, name)
		}

		columns[i] = pq.QuoteIdentifier(name)
		casts[i] = column.Type
	}

	query := fmt.Sprintf("INSERT INTO %s (%s) VALUES ",
		pq.QuoteIdentifier(e.table), strings.Join(columns, ", "))

	args := make([]any, 0, len(rows)*len(columns))
	values := make([]string, 0, len(rows))

	for _, key := range rows {
		placeholders := make([]string, len(key))
		for i, value := range key {
			args = append(args, value)
			placeholders[i] = fmt.Sprintf("CAST($%d AS %s)", len(args), casts[i])
		}

		values = append(values, "("+strings.Join(placeholders, ", ")+")")
	}

	query += strings.Join(values, ", ") + " ON CONFLICT DO NOTHING"

	if _, err := tx.ExecContext(ctx, query, args...); err != nil {
		return fmt.Errorf("fill keys for %q: %w", e.parent, err)
	}

	return nil
}

// manifest is the bundle description written before any row.
func (ex *exporter) manifest() bundle.Manifest {
	tables := make([]bundle.Table, len(ex.tables))
	for i, plan := range ex.tables {
		tables[i] = bundle.Table{
			Name:        plan.name,
			Role:        plan.role.String(),
			Depth:       plan.depth,
			File:        bundle.FileName(i, plan.name),
			Columns:     ex.manifestColumns(plan),
			Constraints: ex.manifestConstraints(plan),
		}
	}

	return bundle.Manifest{
		SliceID: sliceID(),
		Engine:  "postgres",
		Seed:    ex.seed,
		Spec:    ex.manifestSpec(),
		Tables:  tables,
	}
}

func (ex *exporter) manifestColumns(plan *tablePlan) []bundle.Column {
	columns := make([]bundle.Column, 0, len(plan.kept))
	for _, column := range plan.columns {
		if !plan.kept[column.Name] {
			continue
		}

		entry := bundle.Column{
			Name:      column.Name,
			Type:      column.Type,
			Nullable:  column.Nullable,
			Identity:  identityCode(column.Identity),
			Serial:    column.Sequence != "",
			Generated: generationCode(column.Generation),
		}
		if entry.Identity == "" && !entry.Serial {
			entry.Default = column.Default
			if column.Generation != schema.GenerationNone {
				entry.Default = column.Generated
			}
		}

		columns = append(columns, entry)
	}

	return columns
}

// manifestConstraints keeps only the constraints whose columns all survive the
// column selection. A foreign key also needs the parent columns to survive.
func (ex *exporter) manifestConstraints(plan *tablePlan) []bundle.Constraint {
	table := ex.systemTableOrEmpty(plan.name)
	constraints := make([]bundle.Constraint, 0, len(table.Constraints))

	for _, constraint := range table.Constraints {
		if constraint.Kind == schema.ConstraintExclude {
			continue
		}
		if !allKept(plan.kept, constraint.Columns) {
			continue
		}
		if constraint.Kind == schema.ConstraintForeign {
			parent, ok := ex.byName[constraint.ParentKey()]
			if !ok || !allKept(parent.kept, constraint.ParentColumns) {
				continue
			}
		}

		constraints = append(constraints, bundle.Constraint{
			Name:          constraint.Name,
			Type:          constraintType(constraint.Kind),
			Definition:    constraint.Definition,
			Columns:       constraint.Columns,
			ParentTable:   constraint.ParentKey(),
			ParentColumns: constraint.ParentColumns,
		})
	}

	return constraints
}

func (ex *exporter) systemTableOrEmpty(name string) *schema.Table {
	if table := ex.cat.Table(name); table != nil {
		return table
	}

	return &schema.Table{Name: name}
}

func identityCode(identity schema.Identity) string {
	switch identity {
	case schema.IdentityAlways:
		return "a"
	case schema.IdentityByDefault:
		return "d"
	default:
		return ""
	}
}

func generationCode(generation schema.Generation) string {
	switch generation {
	case schema.GenerationStored:
		return "s"
	case schema.GenerationVirtual:
		return "v"
	default:
		return ""
	}
}

func constraintType(kind schema.ConstraintKind) string {
	switch kind {
	case schema.ConstraintPrimary:
		return "p"
	case schema.ConstraintUnique:
		return "u"
	case schema.ConstraintCheck:
		return "c"
	case schema.ConstraintForeign:
		return "f"
	case schema.ConstraintExclude:
		return "x"
	default:
		return string(kind)
	}
}

func (ex *exporter) manifestSpec() bundle.Spec {
	spec := bundle.Spec{
		Children:  ex.spec.Children,
		Parents:   ex.spec.Parents,
		Sample:    ex.spec.Sample,
		Reference: ex.spec.ReferenceTables,
		Excluded:  ex.spec.ExcludeTables,
	}

	for _, root := range ex.spec.Roots {
		spec.Roots = append(spec.Roots, bundle.Root{Table: root.Table, Predicate: root.Predicate})
	}

	if len(ex.spec.Columns) > 0 {
		spec.Columns = make(map[string]bundle.ColumnSet, len(ex.spec.Columns))
		for table, set := range ex.spec.Columns {
			spec.Columns[table] = bundle.ColumnSet{Include: set.Include, Exclude: set.Exclude}
		}
	}

	return spec
}

// keptColumns applies a column selection to a table.
func keptColumns(table *schema.Table, set slice.ColumnSet) (map[string]bool, error) {
	kept := make(map[string]bool, len(table.Columns))

	for _, column := range table.Columns {
		kept[column.Name] = true
	}

	if len(set.Include) > 0 {
		kept = make(map[string]bool, len(set.Include))
		for _, name := range set.Include {
			if !hasColumn(table, name) {
				return nil, fmt.Errorf("table %q has no column %q", table.Key(), name)
			}

			kept[name] = true
		}

		if len(kept) == 0 {
			return nil, fmt.Errorf("table %q has no columns left", table.Key())
		}

		return kept, nil
	}

	for _, name := range set.Exclude {
		if !hasColumn(table, name) {
			return nil, fmt.Errorf("table %q has no column %q", table.Key(), name)
		}

		delete(kept, name)
	}

	return kept, nil
}

func hasColumn(table *schema.Table, name string) bool {
	for _, column := range table.Columns {
		if column.Name == name {
			return true
		}
	}

	return false
}

func allKept(kept map[string]bool, columns []string) bool {
	for _, name := range columns {
		if !kept[name] {
			return false
		}
	}

	return true
}

func findColumn(plan *tablePlan, name string) *schema.Column {
	for i := range plan.columns {
		if plan.columns[i].Name == name {
			return &plan.columns[i]
		}
	}

	return nil
}

func quotedList(names []string) string {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = pq.QuoteIdentifier(name)
	}

	return strings.Join(quoted, ", ")
}

func quoteTable(name string) string {
	parts := strings.SplitN(name, ".", qualifiedParts)
	if len(parts) == 1 {
		return pq.QuoteIdentifier(parts[0])
	}

	return pq.QuoteIdentifier(parts[0]) + "." + pq.QuoteIdentifier(parts[1])
}

func sliceID() string {
	buffer := make([]byte, sliceIDBytes)
	if _, err := rand.Read(buffer); err != nil {
		return "slice"
	}

	return hex.EncodeToString(buffer)
}
