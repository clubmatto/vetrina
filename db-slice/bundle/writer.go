package bundle

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"os"
	"path/filepath"
	"time"
)

// writeBuffer is how much row data is buffered before it reaches the file.
const writeBuffer = 64 * 1024

// Writer builds a bundle in a directory.
type Writer struct {
	dir      string
	manifest Manifest
}

// Create starts a bundle. It refuses a directory that already has a manifest,
// so an earlier export is never overwritten by accident.
func Create(dir string, manifest Manifest) (*Writer, error) {
	if _, err := os.Stat(ManifestPath(dir)); err == nil {
		return nil, fmt.Errorf("%w: %s", ErrExists, dir)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("inspect bundle directory: %w", err)
	}

	if err := os.MkdirAll(filepath.Join(dir, "data"), dirPerm); err != nil {
		return nil, fmt.Errorf("create bundle directory: %w", err)
	}

	manifest.Format = FormatVersion
	manifest.Status = StatusIncomplete
	if manifest.CreatedAt.IsZero() {
		manifest.CreatedAt = time.Now().UTC()
	}

	w := &Writer{dir: dir, manifest: manifest}
	if err := writeManifest(dir, w.manifest); err != nil {
		return nil, err
	}

	return w, nil
}

// Manifest returns the current manifest, including completed tables.
func (w *Writer) Manifest() Manifest {
	return w.manifest
}

// TableWriter opens the data file of one table for writing.
func (w *Writer) TableWriter(index int) (*TableWriter, error) {
	if index < 0 || index >= len(w.manifest.Tables) {
		return nil, fmt.Errorf("table index %d is out of range", index)
	}

	path := DataPath(w.dir, w.manifest.Tables[index].File)

	file, err := os.Create(path)
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", path, err)
	}

	return &TableWriter{
		file: file,
		buf:  bufio.NewWriterSize(file, writeBuffer),
		hash: sha256.New(),
	}, nil
}

// CompleteTable records what was written and checkpoints the manifest, so an
// interrupted export leaves the rows it already has.
func (w *Writer) CompleteTable(index int, rows, bytes int64, checksum string) error {
	if index < 0 || index >= len(w.manifest.Tables) {
		return fmt.Errorf("table index %d is out of range", index)
	}

	table := &w.manifest.Tables[index]
	table.Rows = rows
	table.Bytes = bytes
	table.Checksum = checksum

	return writeManifest(w.dir, w.manifest)
}

// Finish marks the bundle complete. Only then can it be loaded.
func (w *Writer) Finish() error {
	w.manifest.Status = StatusComplete

	return writeManifest(w.dir, w.manifest)
}

// TableWriter writes one table's NDJSON lines and the checksum of the file.
type TableWriter struct {
	file  *os.File
	buf   *bufio.Writer
	hash  hash.Hash
	rows  int64
	bytes int64
}

// WriteLine writes one JSON object and a newline.
func (w *TableWriter) WriteLine(line []byte) error {
	if _, err := w.buf.Write(line); err != nil {
		return fmt.Errorf("write row: %w", err)
	}
	if err := w.buf.WriteByte('\n'); err != nil {
		return fmt.Errorf("write row: %w", err)
	}

	if _, err := w.hash.Write(line); err != nil {
		return fmt.Errorf("hash row: %w", err)
	}
	if _, err := w.hash.Write([]byte{'\n'}); err != nil {
		return fmt.Errorf("hash row: %w", err)
	}

	w.rows++
	w.bytes += int64(len(line)) + 1

	return nil
}

// Close flushes and closes the file, returning the row count, byte count and
// checksum of what was written.
func (w *TableWriter) Close() (rows, bytes int64, checksum string, err error) {
	if flushErr := w.buf.Flush(); flushErr != nil {
		_ = w.file.Close()

		return 0, 0, "", fmt.Errorf("flush %s: %w", w.file.Name(), flushErr)
	}

	if syncErr := w.file.Sync(); syncErr != nil {
		_ = w.file.Close()

		return 0, 0, "", fmt.Errorf("sync %s: %w", w.file.Name(), syncErr)
	}

	if closeErr := w.file.Close(); closeErr != nil {
		return 0, 0, "", fmt.Errorf("close %s: %w", w.file.Name(), closeErr)
	}

	return w.rows, w.bytes, hex.EncodeToString(w.hash.Sum(nil)), nil
}
