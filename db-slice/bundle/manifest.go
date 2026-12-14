// Package bundle defines format 2 of a slice on disk: a portable manifest and
// one Parquet file per table.
//
// The manifest is written before any row, so an interrupted export is
// recognizable instead of looking like a slice. A bundle is only opened for
// loading when it is marked complete.
package bundle

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// FormatVersion is the portable bundle layout this build writes and reads.
const FormatVersion = 2

// Permissions the bundle writes with.
const (
	dirPerm  = 0o755
	filePerm = 0o644
)

// Statuses a manifest can carry.
const (
	// StatusIncomplete means the export did not finish; the data is not a slice.
	StatusIncomplete = "incomplete"
	// StatusComplete means every table was written and verified.
	StatusComplete = "complete"
)

// Manifest describes one format 2 bundle.
type Manifest struct {
	Format       int       `json:"format"`
	SliceID      string    `json:"slice_id"`
	CreatedAt    time.Time `json:"created_at"`
	Status       string    `json:"status"`
	SourceEngine string    `json:"source_engine"`
	Seed         int64     `json:"seed"`
	Spec         Spec      `json:"spec"`
	Tables       []Table   `json:"tables"`
}

// Spec is the selection the bundle was cut with, recorded so a load can explain
// where the data came from.
type Spec struct {
	Roots     []Root               `json:"roots"`
	Children  int                  `json:"children"`
	Parents   bool                 `json:"parents"`
	Sample    int                  `json:"sample"`
	Reference []string             `json:"reference,omitempty"`
	Excluded  []string             `json:"excluded,omitempty"`
	Columns   map[string]ColumnSet `json:"columns,omitempty"`
}

// Root is one table and the predicate that cut it.
type Root struct {
	Table     string `json:"table"`
	Predicate string `json:"predicate,omitempty"`
}

// ColumnSet is a per-table column selection.
type ColumnSet struct {
	Include []string `json:"include,omitempty"`
	Exclude []string `json:"exclude,omitempty"`
}

// Table is one table in the bundle, in load order.
type Table struct {
	Schema      string       `json:"schema,omitempty"`
	Name        string       `json:"name"`
	Role        string       `json:"role"`
	Depth       int          `json:"depth,omitempty"`
	File        string       `json:"file"`
	Columns     []Column     `json:"columns"`
	Constraints []Constraint `json:"constraints,omitempty"`
	// Options is the source engine's table-level DDL options, kept for a
	// same-engine load. A cross-engine load ignores it.
	Options string `json:"options,omitempty"`
	Rows    int64  `json:"rows"`
	Bytes   int64  `json:"bytes"`
	Digest  string `json:"digest"`
}

// Column is one column of a table.
//
// Canonical names a portable type from the format's canonical set. An empty
// canonical type means the column is source-native only: its Parquet values are
// the source engine's text rendering as bytes, and a cross-engine load must
// refuse the table.
type Column struct {
	Name       string `json:"name"`
	Canonical  string `json:"canonical,omitempty"`
	SourceType string `json:"source_type"`
	Nullable   bool   `json:"nullable"`
	Unsigned   bool   `json:"unsigned,omitempty"`
	Precision  int    `json:"precision,omitempty"`
	Scale      int    `json:"scale,omitempty"`
	Identity   string `json:"identity,omitempty"`
	Serial     bool   `json:"serial,omitempty"`
	Default    string `json:"default,omitempty"`
	Generated  string `json:"generated,omitempty"`
	Generation string `json:"generation,omitempty"`
}

// Constraint is one constraint of a table.
//
// Kind is the portable constraint kind. Definition is the source engine's SQL
// rendering, when the source provided one, and is used only by a same-engine
// load. A cross-engine load rebuilds primary, unique, and foreign keys from the
// structured fields.
type Constraint struct {
	Name          string   `json:"name"`
	Kind          string   `json:"kind"`
	Definition    string   `json:"definition,omitempty"`
	Columns       []string `json:"columns,omitempty"`
	ParentSchema  string   `json:"parent_schema,omitempty"`
	ParentTable   string   `json:"parent_table,omitempty"`
	ParentColumns []string `json:"parent_columns,omitempty"`
	OnDelete      string   `json:"on_delete,omitempty"`
	OnUpdate      string   `json:"on_update,omitempty"`
}

// ManifestPath is where the manifest lives inside a bundle.
func ManifestPath(dir string) string {
	return filepath.Join(dir, "manifest.json")
}

// DataPath resolves a table's file inside a bundle.
func DataPath(dir, file string) string {
	return filepath.Join(dir, filepath.FromSlash(file))
}

// FileName is the Parquet file name for a table.
func FileName(index int, schema, table string) string {
	name := table
	if schema != "" {
		name = schema + "." + table
	}

	safe := make([]rune, 0, len(name))
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			safe = append(safe, r)
		default:
			safe = append(safe, '_')
		}
	}

	return fmt.Sprintf("data/%03d-%s.parquet", index, string(safe))
}

// Format reports the on-disk format version of a bundle.
func Format(dir string) (int, error) {
	data, err := os.ReadFile(ManifestPath(dir))
	if err != nil {
		return 0, fmt.Errorf("read manifest: %w", err)
	}

	var header struct {
		Format int `json:"format"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return 0, fmt.Errorf("decode manifest: %w", err)
	}
	if header.Format == 0 {
		return 0, errors.New("manifest does not name a format")
	}

	return header.Format, nil
}

// ReadManifest reads and decodes a format 2 manifest.
func ReadManifest(dir string) (Manifest, error) {
	var manifest Manifest

	data, err := os.ReadFile(ManifestPath(dir))
	if err != nil {
		return manifest, fmt.Errorf("read manifest: %w", err)
	}

	if err := json.Unmarshal(data, &manifest); err != nil {
		return manifest, fmt.Errorf("decode manifest: %w", err)
	}

	if manifest.Format != FormatVersion {
		return manifest, fmt.Errorf("bundle format %d is not supported (expected %d)",
			manifest.Format, FormatVersion)
	}

	if err := manifest.Validate(); err != nil {
		return manifest, err
	}

	return manifest, nil
}

// Validate checks the manifest's structural invariants.
func (m Manifest) Validate() error {
	if m.Format != FormatVersion {
		return fmt.Errorf("bundle format %d is not supported (expected %d)", m.Format, FormatVersion)
	}
	if strings.TrimSpace(m.SourceEngine) == "" {
		return errors.New("manifest has no source engine")
	}
	if len(m.Tables) == 0 {
		return errors.New("manifest has no tables")
	}

	seenTables := make(map[string]bool, len(m.Tables))
	for i, table := range m.Tables {
		if err := table.Validate(); err != nil {
			return fmt.Errorf("table %d: %w", i, err)
		}

		key := table.Schema + "\x00" + table.Name
		if seenTables[key] {
			return fmt.Errorf("table %q appears more than once", table.Key())
		}
		seenTables[key] = true
	}

	return nil
}

// Key is the display name of a table.
func (t Table) Key() string {
	if t.Schema == "" {
		return t.Name
	}

	return t.Schema + "." + t.Name
}

// Validate checks a table's structural invariants.
//
//nolint:cyclop // Each branch is one manifest invariant.
func (t Table) Validate() error {
	if strings.TrimSpace(t.Name) == "" {
		return errors.New("table has no name")
	}
	if strings.TrimSpace(t.File) == "" {
		return fmt.Errorf("table %q has no file", t.Key())
	}
	if !validDataPath(t.File) {
		return fmt.Errorf("table %q has an invalid file path %q", t.Key(), t.File)
	}
	if len(t.Columns) == 0 {
		return fmt.Errorf("table %q has no columns", t.Key())
	}

	columns := make(map[string]bool, len(t.Columns))
	for _, column := range t.Columns {
		if err := column.Validate(); err != nil {
			return fmt.Errorf("table %q: %w", t.Key(), err)
		}
		if columns[column.Name] {
			return fmt.Errorf("table %q has column %q more than once", t.Key(), column.Name)
		}
		columns[column.Name] = true
	}

	for _, constraint := range t.Constraints {
		if err := constraint.Validate(columns); err != nil {
			return fmt.Errorf("table %q: %w", t.Key(), err)
		}
	}

	if t.Rows < 0 {
		return fmt.Errorf("table %q has a negative row count", t.Key())
	}
	if t.Bytes < 0 {
		return fmt.Errorf("table %q has a negative size", t.Key())
	}

	return nil
}

// Validate checks a column's structural invariants.
//
//nolint:cyclop // Each branch is one manifest invariant.
func (c Column) Validate() error {
	if strings.TrimSpace(c.Name) == "" {
		return errors.New("column has no name")
	}
	if strings.TrimSpace(c.SourceType) == "" {
		return fmt.Errorf("column %q has no source type", c.Name)
	}
	if c.Canonical == "" {
		return nil
	}
	if !ValidCanonical(c.Canonical) {
		return fmt.Errorf("column %q has unknown canonical type %q", c.Name, c.Canonical)
	}
	if c.Canonical == CanonicalDecimal {
		if c.Precision < 1 {
			return fmt.Errorf("column %q is a decimal without a precision", c.Name)
		}
		if c.Scale < 0 || c.Scale > c.Precision {
			return fmt.Errorf("column %q has decimal scale %d outside precision %d",
				c.Name, c.Scale, c.Precision)
		}
	}
	if c.Canonical != CanonicalInt && c.Unsigned {
		return fmt.Errorf("column %q is unsigned but is not an integer", c.Name)
	}

	return nil
}

// Validate checks a constraint's structural invariants.
func (c Constraint) Validate(columns map[string]bool) error {
	if strings.TrimSpace(c.Name) == "" {
		return errors.New("constraint has no name")
	}
	if !ValidConstraintKind(c.Kind) {
		return fmt.Errorf("constraint %q has unknown kind %q", c.Name, c.Kind)
	}
	if len(c.Columns) == 0 && c.Kind != "check" {
		return fmt.Errorf("constraint %q has no columns", c.Name)
	}
	for _, column := range c.Columns {
		if !columns[column] {
			return fmt.Errorf("constraint %q names unknown column %q", c.Name, column)
		}
	}
	if c.Kind == "foreign" {
		if c.ParentTable == "" {
			return fmt.Errorf("foreign key %q has no parent table", c.Name)
		}
		if len(c.ParentColumns) == 0 {
			return fmt.Errorf("foreign key %q has no parent columns", c.Name)
		}
	}

	return nil
}

func validDataPath(file string) bool {
	if file == "" || path.IsAbs(file) || strings.Contains(file, "\\") {
		return false
	}
	clean := path.Clean(file)
	if clean != file || clean == "." || clean == ".." {
		return false
	}

	return strings.HasPrefix(clean, "data/")
}

// open checks that a directory holds a complete format 2 bundle.
func open(dir string) (Manifest, error) {
	manifest, err := ReadManifest(dir)
	if err != nil {
		return manifest, err
	}

	if manifest.Status != StatusComplete {
		return manifest, fmt.Errorf("bundle %s is %s; export it again", dir, manifest.Status)
	}
	for _, table := range manifest.Tables {
		if table.Digest == "" {
			return manifest, fmt.Errorf("bundle table %q has no digest", table.Key())
		}
	}

	return manifest, nil
}

// writeManifest writes the manifest through a temporary file, so a crash
// cannot leave a half written manifest behind.
func writeManifest(dir string, manifest Manifest) error {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("encode manifest: %w", err)
	}

	temp := ManifestPath(dir) + ".tmp"
	if err := os.WriteFile(temp, append(data, '\n'), filePerm); err != nil {
		return fmt.Errorf("write manifest: %w", err)
	}

	if err := os.Rename(temp, ManifestPath(dir)); err != nil {
		return fmt.Errorf("replace manifest: %w", err)
	}

	return nil
}

// ErrExists means the output directory already holds a bundle.
var ErrExists = errors.New("bundle already exists")
