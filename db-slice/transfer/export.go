// Package transfer holds the engine-independent halves of db-slice: choosing
// what to read, bookkeeping the key tables, and writing the format 2 bundle.
// The engine packages supply the SQL and the value conversion.
package transfer

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"sort"

	"matto.club/vetrina/db-slice/bundle"
	"matto.club/vetrina/db-slice/closure"
	"matto.club/vetrina/db-slice/slice"
	"matto.club/vetrina/schema"
)

const (
	defaultChunk = 1000
	keyBatch     = 500
	sliceIDBytes = 16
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

// Execer is the part of a database connection or transaction the key-table
// writes need.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Driver is the engine-specific half of an export.
type Driver interface {
	// Name is the source engine recorded in the manifest.
	Name() string

	// Session prepares connection state the read depends on, such as time
	// zone, formatting, and the sampling seed.
	Session(ctx context.Context, conn *sql.Conn, opts ExportOptions) error

	// PortableColumn maps one source column to its manifest description.
	PortableColumn(column schema.Column) (bundle.Column, error)

	// PortableValue converts one raw value the engine selected into the format's
	// value contract for the column's canonical type.
	PortableValue(column bundle.Column, value any) (any, error)

	// Cursor returns the columns that make a deterministic page order, or nil
	// when this table must be read in one streaming query.
	Cursor(cat *schema.Catalog, table *schema.Table) ([]string, error)

	// CreateKeyTable creates the temporary table for one foreign-key edge.
	CreateKeyTable(ctx context.Context, conn *sql.Conn, table string, columns []schema.Column) error

	// InsertKeys inserts key rows into one key table, ignoring duplicates.
	InsertKeys(ctx context.Context, exec Execer, table string, columns []schema.Column, rows [][]any) error

	// ReadTable reads one table and hands every row to the sink. It owns the
	// engine's paging, transaction, and sampling. It must call sink.Flush while
	// its read transaction is still open.
	ReadTable(ctx context.Context, conn *sql.Conn, plan *ReadPlan, sink RowSink) error

	// TableOptions returns the source engine's table-level DDL options, kept for
	// a same-engine load. An engine without such options returns "".
	TableOptions(ctx context.Context, conn *sql.Conn, table *schema.Table) (string, error)
}

// TablePlan is one table prepared for reading.
type TablePlan struct {
	Key           string
	Schema        string
	Name          string
	Role          closure.Role
	Depth         int
	Columns       []schema.Column
	Portable      []bundle.Column
	Kept          map[string]bool
	Data          []string
	Read          []string
	Cursor        []string
	RootPredicate string
	Entry         []int
	Incoming      []int
	Populate      []int
	Rows          int64
	Bytes         int64
}

// Edge is one foreign key between two included tables. Its key table holds the
// parent's referenced columns, filled as the child is read.
type Edge struct {
	Child         string
	Parent        string
	ChildColumns  []string
	ParentColumns []string
	// KeyColumns are the parent columns with their types, which is the shape of
	// the temporary key table.
	KeyColumns []schema.Column
	Table      string
}

// ReadPlan is what an engine needs to read one table.
type ReadPlan struct {
	Table  *TablePlan
	Edges  []*Edge
	Sample int
	Seed   int64
	Chunk  int
}

// RowSink receives rows in the engine's raw value form and writes the bundle.
type RowSink interface {
	Write(ctx context.Context, values map[string]any) error
	Flush(ctx context.Context, exec Execer) error
}

// Export reads a slice through driver and writes a format 2 bundle.
//
//nolint:cyclop // Setup, key tables, writing, and reporting are one export.
func Export(ctx context.Context, db *sql.DB, cat *schema.Catalog, driver Driver,
	opts ExportOptions,
) (*bundle.Manifest, error) {
	ex, err := newExporter(cat, driver, opts)
	if err != nil {
		return nil, err
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("hold a connection: %w", err)
	}
	defer func() { _ = conn.Close() }()
	ex.conn = conn

	if err := driver.Session(ctx, conn, opts); err != nil {
		return nil, err
	}

	for _, edge := range ex.edges {
		if err := driver.CreateKeyTable(ctx, conn, edge.Table, edge.KeyColumns); err != nil {
			return nil, err
		}
	}

	manifest, err := ex.manifest(ctx)
	if err != nil {
		return nil, err
	}

	writer, err := bundle.Create(opts.Out, manifest)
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
			opts.Report(Progress{Table: table.Key, Rows: table.Rows, Bytes: table.Bytes})
		}
	}

	if err := writer.Finish(); err != nil {
		return nil, err
	}

	manifest = writer.Manifest()

	return &manifest, nil
}

type exporter struct {
	conn   *sql.Conn
	cat    *schema.Catalog
	driver Driver
	spec   slice.Spec
	opts   ExportOptions
	writer *bundle.Writer
	tables []*TablePlan
	edges  []*Edge
	byName map[string]*TablePlan
	seed   int64
}

func newExporter(cat *schema.Catalog, driver Driver, opts ExportOptions) (*exporter, error) {
	ex := &exporter{cat: cat, driver: driver, spec: opts.Spec, opts: opts, seed: opts.Seed}
	if ex.opts.Chunk <= 0 {
		ex.opts.Chunk = defaultChunk
	}

	if err := ex.buildTables(); err != nil {
		return nil, err
	}

	return ex, nil
}

//nolint:cyclop,funlen // Building plans and their edges is one cohesive pass.
func (ex *exporter) buildTables() error {
	ex.byName = make(map[string]*TablePlan, len(ex.opts.Plan.Tables))
	ex.tables = make([]*TablePlan, 0, len(ex.opts.Plan.Tables))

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

		cursor, err := ex.driver.Cursor(ex.cat, entry)
		if err != nil {
			return err
		}

		plan := &TablePlan{
			Key:           table.Name,
			Schema:        entry.Schema,
			Name:          entry.Name,
			Role:          table.Role,
			Depth:         table.Depth,
			Columns:       entry.Columns,
			Kept:          kept,
			Cursor:        cursor,
			RootPredicate: ex.rootPredicate(table.Name),
		}
		for _, column := range entry.Columns {
			if kept[column.Name] {
				portable, err := ex.driver.PortableColumn(column)
				if err != nil {
					return err
				}

				plan.Portable = append(plan.Portable, portable)
			}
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

	for _, plan := range ex.tables {
		if len(plan.Cursor) == 0 && len(plan.Populate) > 0 {
			return fmt.Errorf(
				"table %q has no primary key or unique key; %s cannot page it while following foreign keys",
				plan.Key, ex.driver.Name())
		}
	}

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

	if table, err := ex.cat.Lookup(name); err == nil {
		if set, ok := ex.spec.Columns[table.Key()]; ok {
			return set
		}
		if set, ok := ex.spec.Columns[table.Name]; ok {
			return set
		}
	}

	return slice.ColumnSet{}
}

func (ex *exporter) validateTraversal() error {
	for _, plan := range ex.tables {
		switch {
		case plan.Role == closure.RoleChild && len(plan.Entry) == 0:
			return fmt.Errorf("table %q has no parent to read it from", plan.Key)
		case plan.Role == closure.RoleParent && len(plan.Incoming) == 0:
			return fmt.Errorf("table %q has no child to read it from", plan.Key)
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
		for _, fk := range ex.cat.Parents(plan.Key) {
			parent, ok := ex.byName[fk.ParentKey()]
			if !ok || parent.Role == closure.RoleReference || plan.Role == closure.RoleReference {
				continue
			}

			keyColumns, err := columnsFor(parent, fk.ParentColumns)
			if err != nil {
				return err
			}

			index := len(ex.edges)
			e := &Edge{
				Child:         plan.Key,
				Parent:        parent.Key,
				ChildColumns:  fk.ChildColumns,
				ParentColumns: fk.ParentColumns,
				KeyColumns:    keyColumns,
				Table:         fmt.Sprintf("db_slice_keys_%d", index),
			}
			ex.edges = append(ex.edges, e)
			parent.Incoming = append(parent.Incoming, index)

			// The key table holds the included parent rows. A parent with a
			// fixed row set fills it when it is read; a parent pulled up from
			// below fills it from the child, and is read afterwards.
			if hasFixedRows(parent) {
				parent.Populate = append(parent.Populate, index)
				plan.Entry = append(plan.Entry, index)
			} else {
				plan.Populate = append(plan.Populate, index)
			}
		}
	}

	return nil
}

func columnsFor(plan *TablePlan, names []string) ([]schema.Column, error) {
	columns := make([]schema.Column, len(names))
	for i, name := range names {
		column := findColumn(plan, name)
		if column == nil {
			return nil, fmt.Errorf("foreign key on %q names unknown column %q", plan.Key, name)
		}

		columns[i] = *column
	}

	return columns, nil
}

// hasFixedRows reports whether a table's rows come from its role rather than
// from the rows that reference it: roots, reference tables, and children
// pulled down from a root.
func hasFixedRows(plan *TablePlan) bool {
	return plan.Role == closure.RoleRoot ||
		plan.Role == closure.RoleReference ||
		plan.Role == closure.RoleChild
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
		if hasFixedRows(ex.byName[e.Parent]) {
			graph.add(e.Parent, e.Child)
		} else {
			graph.add(e.Child, e.Parent)
		}
	}

	return graph
}

func (ex *exporter) indexOf(name string) int {
	for i, plan := range ex.tables {
		if plan.Key == name {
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

		plan.Read = make([]string, 0, len(needed))
		for _, column := range plan.Columns {
			if needed[column.Name] {
				plan.Read = append(plan.Read, column.Name)
			}
		}
	}
}

func (ex *exporter) keptReadColumns(plan *TablePlan) map[string]bool {
	needed := make(map[string]bool, len(plan.Kept))

	for _, column := range plan.Columns {
		if !plan.Kept[column.Name] {
			continue
		}

		needed[column.Name] = true
		plan.Data = append(plan.Data, column.Name)
	}

	for _, name := range plan.Cursor {
		needed[name] = true
	}

	return needed
}

func (ex *exporter) addJoinColumns(plan *TablePlan, needed map[string]bool) {
	for _, index := range plan.Populate {
		for _, name := range keyColumnsFor(plan, ex.edges[index]) {
			needed[name] = true
		}
	}

	for _, index := range plan.Entry {
		for _, name := range ex.edges[index].ChildColumns {
			needed[name] = true
		}
	}

	if plan.Role != closure.RoleParent {
		return
	}

	for _, index := range plan.Incoming {
		for _, name := range ex.edges[index].ParentColumns {
			needed[name] = true
		}
	}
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

func (ex *exporter) exportTable(ctx context.Context, index int) error {
	plan := ex.tables[index]

	writer, err := ex.writer.TableWriter(index)
	if err != nil {
		return err
	}

	sink := newRowSink(ex.driver, plan, ex.edges, writer)
	readPlan := &ReadPlan{
		Table:  plan,
		Edges:  ex.edges,
		Sample: ex.spec.Sample,
		Seed:   ex.seed,
		Chunk:  ex.opts.Chunk,
	}

	if err := ex.driver.ReadTable(ctx, ex.conn, readPlan, sink); err != nil {
		_, _, _, _ = writer.Close()

		return err
	}

	if rows := sink.pendingRows(); rows > 0 {
		_, _, _, _ = writer.Close()

		return fmt.Errorf("table %q left %d key rows unflushed", plan.Key, rows)
	}

	rows, bytes, digest, err := writer.Close()
	if err != nil {
		return err
	}

	if err := ex.writer.CompleteTable(index, rows, bytes, digest); err != nil {
		return err
	}

	plan.Rows, plan.Bytes = rows, bytes

	return nil
}

// manifest is the bundle description written before any row.
func (ex *exporter) manifest(ctx context.Context) (bundle.Manifest, error) {
	tables := make([]bundle.Table, len(ex.tables))
	for i, plan := range ex.tables {
		table, err := ex.systemTable(plan.Key)
		if err != nil {
			return bundle.Manifest{}, err
		}

		options, err := ex.driver.TableOptions(ctx, ex.conn, table)
		if err != nil {
			return bundle.Manifest{}, err
		}

		tables[i] = bundle.Table{
			Schema:      plan.Schema,
			Name:        plan.Name,
			Role:        plan.Role.String(),
			Depth:       plan.Depth,
			File:        bundle.FileName(i, plan.Schema, plan.Name),
			Columns:     plan.Portable,
			Constraints: ex.manifestConstraints(plan),
			Options:     options,
		}
	}

	return bundle.Manifest{
		SliceID:      sliceID(),
		SourceEngine: ex.driver.Name(),
		Seed:         ex.seed,
		Spec:         ex.manifestSpec(),
		Tables:       tables,
	}, nil
}

// manifestConstraints keeps only the constraints whose columns all survive the
// column selection. A foreign key also needs the parent columns to survive.
func (ex *exporter) manifestConstraints(plan *TablePlan) []bundle.Constraint {
	table := ex.systemTableOrEmpty(plan.Key)
	constraints := make([]bundle.Constraint, 0, len(table.Constraints))

	for _, constraint := range table.Constraints {
		if constraint.Kind == schema.ConstraintExclude {
			continue
		}
		if !allKept(plan.Kept, constraint.Columns) {
			continue
		}
		if constraint.Kind == schema.ConstraintForeign {
			parent, ok := ex.byName[constraint.ParentKey()]
			if !ok || !allKept(parent.Kept, constraint.ParentColumns) {
				continue
			}
		}

		constraints = append(constraints, bundle.Constraint{
			Name:          constraint.Name,
			Kind:          string(constraint.Kind),
			Definition:    constraint.Definition,
			Columns:       constraint.Columns,
			ParentSchema:  constraint.ParentSchema,
			ParentTable:   constraint.ParentTable,
			ParentColumns: constraint.ParentColumns,
			OnDelete:      constraint.OnDelete,
			OnUpdate:      constraint.OnUpdate,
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

func findColumn(plan *TablePlan, name string) *schema.Column {
	for i := range plan.Columns {
		if plan.Columns[i].Name == name {
			return &plan.Columns[i]
		}
	}

	return nil
}

// keyColumnsFor is the side of an edge the key table is filled from.
func keyColumnsFor(plan *TablePlan, e *Edge) []string {
	if e.Parent == plan.Key && hasFixedRows(plan) {
		return e.ParentColumns
	}

	return e.ChildColumns
}

func sliceID() string {
	buffer := make([]byte, sliceIDBytes)
	if _, err := rand.Read(buffer); err != nil {
		return "slice"
	}

	return hex.EncodeToString(buffer)
}

type rowSink struct {
	driver  Driver
	plan    *TablePlan
	edges   []*Edge
	writer  *bundle.TableWriter
	pending map[int][][]any
}

func newRowSink(driver Driver, plan *TablePlan, edges []*Edge, writer *bundle.TableWriter) *rowSink {
	return &rowSink{
		driver:  driver,
		plan:    plan,
		edges:   edges,
		writer:  writer,
		pending: make(map[int][][]any),
	}
}

func (s *rowSink) Write(ctx context.Context, values map[string]any) error {
	row := make([]any, len(s.plan.Portable))
	for i, column := range s.plan.Portable {
		raw, ok := values[column.Name]
		if !ok {
			return fmt.Errorf("table %q row is missing column %q", s.plan.Key, column.Name)
		}

		converted, err := s.driver.PortableValue(column, raw)
		if err != nil {
			return fmt.Errorf("encode %q column %q: %w", s.plan.Key, column.Name, err)
		}

		row[i] = converted
	}

	if err := s.writer.WriteRow(row); err != nil {
		return err
	}

	for _, index := range s.plan.Populate {
		e := s.edges[index]
		names := keyColumnsFor(s.plan, e)
		key := make([]any, len(names))
		complete := true

		for i, name := range names {
			raw, ok := values[name]
			if !ok {
				return fmt.Errorf("table %q row is missing key column %q", s.plan.Key, name)
			}
			if raw == nil {
				complete = false

				break
			}

			key[i] = raw
		}
		if !complete {
			continue
		}

		s.pending[index] = append(s.pending[index], key)
	}

	return nil
}

func (s *rowSink) Flush(ctx context.Context, exec Execer) error {
	for index, rows := range s.pending {
		e := s.edges[index]
		for len(rows) > 0 {
			size := min(len(rows), keyBatch)
			if err := s.driver.InsertKeys(ctx, exec, e.Table, e.KeyColumns, rows[:size]); err != nil {
				return err
			}

			rows = rows[size:]
		}

		delete(s.pending, index)
	}

	return nil
}

func (s *rowSink) pendingRows() int {
	total := 0
	for _, rows := range s.pending {
		total += len(rows)
	}

	return total
}
