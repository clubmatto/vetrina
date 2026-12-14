// Package v1 defines the legacy slice bundle on disk: a manifest describing
// the schema and the rows, and one NDJSON file per table.
//
// The manifest is written before any row, so an interrupted export is
// recognizable instead of looking like a slice. A bundle is only opened for
// loading when it is marked complete.
package v1

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// FormatVersion is the bundle layout this build writes and reads.
const FormatVersion = 1

// Permissions the bundle writes with.
const (
	dirPerm  = 0o755
	filePerm = 0o644
)

// Statuses a manifest can carry.
const (
	// StatusIncomplete means the export did not finish; the data is not a slice.
	StatusIncomplete = "incomplete"
	// StatusComplete means every table was written and checksummed.
	StatusComplete = "complete"
)

// Manifest describes one bundle.
type Manifest struct {
	Format    int       `json:"format"`
	SliceID   string    `json:"slice_id"`
	CreatedAt time.Time `json:"created_at"`
	Status    string    `json:"status"`
	Engine    string    `json:"engine"`
	Seed      int64     `json:"seed"`
	Spec      Spec      `json:"spec"`
	Tables    []Table   `json:"tables"`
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
	Name        string       `json:"name"`
	Role        string       `json:"role"`
	Depth       int          `json:"depth,omitempty"`
	File        string       `json:"file"`
	Columns     []Column     `json:"columns"`
	Constraints []Constraint `json:"constraints,omitempty"`
	Rows        int64        `json:"rows"`
	Bytes       int64        `json:"bytes"`
	Checksum    string       `json:"checksum"`
}

// Column is one column the bundle will recreate on the target.
type Column struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Nullable  bool   `json:"nullable"`
	Default   string `json:"default,omitempty"`
	Identity  string `json:"identity,omitempty"`
	Serial    bool   `json:"serial,omitempty"`
	Generated string `json:"generated,omitempty"`
}

// Constraint is one constraint replayed on the target.
type Constraint struct {
	Name          string   `json:"name"`
	Type          string   `json:"type"`
	Definition    string   `json:"definition"`
	Columns       []string `json:"columns"`
	ParentTable   string   `json:"parent_table,omitempty"`
	ParentColumns []string `json:"parent_columns,omitempty"`
}

// ManifestPath is where the manifest lives inside a bundle.
func ManifestPath(dir string) string {
	return filepath.Join(dir, "manifest.json")
}

// DataPath resolves a table's file inside a bundle.
func DataPath(dir, file string) string {
	return filepath.Join(dir, file)
}

// FileName is the NDJSON file name for a table, safe for any table name.
func FileName(index int, table string) string {
	safe := make([]rune, 0, len(table))
	for _, r := range table {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			safe = append(safe, r)
		default:
			safe = append(safe, '_')
		}
	}

	return fmt.Sprintf("data/%03d-%s.ndjson", index, string(safe))
}

// ReadManifest reads and decodes a manifest.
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

	return manifest, nil
}

// open checks that a directory holds a complete bundle.
func open(dir string) (Manifest, error) {
	manifest, err := ReadManifest(dir)
	if err != nil {
		return manifest, err
	}

	if manifest.Status != StatusComplete {
		return manifest, fmt.Errorf("bundle %s is %s; export it again", dir, manifest.Status)
	}

	for _, table := range manifest.Tables {
		if table.Checksum == "" {
			return manifest, fmt.Errorf("bundle table %q has no checksum", table.Name)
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
