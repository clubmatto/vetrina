package bundle

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/parquet-go/parquet-go"
	parquetcompress "github.com/parquet-go/parquet-go/compress/zstd"
)

// maxRowsPerRowGroup bounds how much the Parquet writer holds in memory before
// starting another row group.
const maxRowsPerRowGroup = 1_000_000

// maxDictionaryBytes bounds the dictionary page a column may build.
const maxDictionaryBytes = 64 << 20

// Writer builds a format 2 bundle in a directory.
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

	manifest.Format = FormatVersion
	manifest.Status = StatusIncomplete
	if manifest.CreatedAt.IsZero() {
		manifest.CreatedAt = time.Now().UTC()
	}
	if err := manifest.Validate(); err != nil {
		return nil, err
	}

	if err := os.MkdirAll(filepath.Join(dir, "data"), dirPerm); err != nil {
		return nil, fmt.Errorf("create bundle directory: %w", err)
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

// TableWriter opens the Parquet file of one table for writing.
func (w *Writer) TableWriter(index int) (*TableWriter, error) {
	if index < 0 || index >= len(w.manifest.Tables) {
		return nil, fmt.Errorf("table index %d is out of range", index)
	}

	table := w.manifest.Tables[index]
	codec, err := newRowCodec(table)
	if err != nil {
		return nil, err
	}

	path := DataPath(w.dir, table.File)
	file, err := os.Create(path)
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", path, err)
	}

	count := &countingWriter{writer: file}
	compression := &parquetcompress.Codec{Level: parquetcompress.SpeedBetterCompression}
	config, err := parquet.NewWriterConfig(
		codec.schema,
		parquet.Compression(compression),
		parquet.MaxRowsPerRowGroup(maxRowsPerRowGroup),
		parquet.DictionaryMaxBytes(maxDictionaryBytes),
	)
	if err != nil {
		_ = file.Close()

		return nil, fmt.Errorf("write %s: %w", path, err)
	}

	return &TableWriter{
		file:   file,
		count:  count,
		writer: parquet.NewWriter(count, config),
		codec:  codec,
		digest: newTableDigest(table),
		path:   path,
	}, nil
}

// CompleteTable records what was written and checkpoints the manifest, so an
// interrupted export leaves the tables it already finished.
func (w *Writer) CompleteTable(index int, rows, bytes int64, digest string) error {
	if index < 0 || index >= len(w.manifest.Tables) {
		return fmt.Errorf("table index %d is out of range", index)
	}

	table := &w.manifest.Tables[index]
	table.Rows = rows
	table.Bytes = bytes
	table.Digest = digest

	return writeManifest(w.dir, w.manifest)
}

// Finish marks the bundle complete. Only then can it be loaded.
func (w *Writer) Finish() error {
	for _, table := range w.manifest.Tables {
		if table.Digest == "" {
			return fmt.Errorf("table %q has no digest", table.Key())
		}
	}

	w.manifest.Status = StatusComplete

	return writeManifest(w.dir, w.manifest)
}

// TableWriter writes one table's Parquet file and its logical digest.
type TableWriter struct {
	file    *os.File
	count   *countingWriter
	writer  *parquet.Writer
	codec   *rowCodec
	digest  *tableDigest
	path    string
	rows    int64
	closed  bool
	result  closeResult
	failure error
}

type closeResult struct {
	rows   int64
	bytes  int64
	digest string
}

// WriteRow writes one row in manifest column order.
func (w *TableWriter) WriteRow(row []any) error {
	if w.closed {
		return errors.New("parquet table writer is closed")
	}
	if w.failure != nil {
		return w.failure
	}

	if err := w.digest.addRow(row); err != nil {
		w.failure = fmt.Errorf("hash row: %w", err)

		return w.failure
	}

	parquetRow, err := w.codec.encode(row)
	if err != nil {
		w.failure = fmt.Errorf("encode row: %w", err)

		return w.failure
	}

	if _, err := w.writer.WriteRows([]parquet.Row{parquetRow}); err != nil {
		w.failure = fmt.Errorf("write %s: %w", w.path, err)

		return w.failure
	}
	w.rows++

	return nil
}

// Close flushes the Parquet file and returns its row count, size, and logical
// digest. Calling Close more than once returns the first result.
func (w *TableWriter) Close() (rows, bytes int64, digest string, err error) {
	if w.closed {
		return w.result.rows, w.result.bytes, w.result.digest, w.failure
	}
	w.closed = true

	if w.digest.err != nil {
		w.failure = fmt.Errorf("hash rows: %w", w.digest.err)
	}

	if w.failure == nil {
		if closeErr := w.writer.Close(); closeErr != nil {
			w.failure = fmt.Errorf("finish %s: %w", w.path, closeErr)
		}
	}

	if syncErr := w.file.Sync(); syncErr != nil && w.failure == nil {
		w.failure = fmt.Errorf("sync %s: %w", w.path, syncErr)
	}
	if closeErr := w.file.Close(); closeErr != nil && w.failure == nil {
		w.failure = fmt.Errorf("close %s: %w", w.path, closeErr)
	}

	if w.failure != nil {
		return 0, 0, "", w.failure
	}

	w.result = closeResult{
		rows:   w.rows,
		bytes:  w.count.bytes,
		digest: w.digest.sum(),
	}

	return w.result.rows, w.result.bytes, w.result.digest, nil
}

type countingWriter struct {
	writer io.Writer
	bytes  int64
}

func (w *countingWriter) Write(p []byte) (int, error) {
	n, err := w.writer.Write(p)
	w.bytes += int64(n)

	return n, err
}
