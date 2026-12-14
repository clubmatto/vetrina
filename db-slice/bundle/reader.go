package bundle

import (
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/parquet-go/parquet-go"
)

const readBatchRows = 256

// Bundle is a complete format 2 slice on disk.
type Bundle struct {
	Dir      string
	Manifest Manifest
}

// Open reads a bundle and refuses one that did not finish.
func Open(dir string) (*Bundle, error) {
	manifest, err := open(dir)
	if err != nil {
		return nil, err
	}

	return &Bundle{Dir: dir, Manifest: manifest}, nil
}

// Rows streams the rows of one table and verifies the logical digest at the
// end. The values of a row are in manifest column order.
func (b *Bundle) Rows(table Table) (*Rows, error) {
	codec, err := newRowCodec(table)
	if err != nil {
		return nil, err
	}

	path := DataPath(b.Dir, table.File)
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open rows of %s: %w", table.Key(), err)
	}

	stat, err := file.Stat()
	if err != nil {
		_ = file.Close()

		return nil, fmt.Errorf("stat %s: %w", path, err)
	}
	if table.Bytes != 0 && stat.Size() != table.Bytes {
		_ = file.Close()

		return nil, fmt.Errorf("bundle table %q has %d bytes, manifest says %d",
			table.Key(), stat.Size(), table.Bytes)
	}

	info, err := parquet.OpenFile(file, stat.Size())
	if err != nil {
		_ = file.Close()

		return nil, fmt.Errorf("open parquet file for %s: %w", table.Key(), err)
	}
	if !parquet.EqualNodes(codec.schema, info.Schema()) {
		_ = file.Close()

		return nil, fmt.Errorf("bundle table %q has a parquet schema that does not match its manifest", table.Key())
	}
	if info.NumRows() != table.Rows {
		_ = file.Close()

		return nil, fmt.Errorf("bundle table %q has %d rows, manifest says %d",
			table.Key(), info.NumRows(), table.Rows)
	}

	reader := parquet.NewReader(file, codec.schema)

	return &Rows{
		file:      file,
		reader:    reader,
		codec:     codec,
		table:     table,
		digest:    newTableDigest(table),
		batch:     make([]parquet.Row, readBatchRows),
		readerErr: nil,
	}, nil
}

// Rows streams one table's rows.
type Rows struct {
	file      *os.File
	reader    *parquet.Reader
	codec     *rowCodec
	table     Table
	digest    *tableDigest
	batch     []parquet.Row
	batchLen  int
	next      int
	readerErr error
	rowCount  int64
	done      bool
	closed    bool
	failure   error
}

// Next returns the next row, or io.EOF after verifying the row count and
// logical digest.
//
//nolint:cyclop // Streaming, decoding, and verification share one loop.
func (r *Rows) Next() ([]any, error) {
	if r.closed {
		return nil, errors.New("rows reader is closed")
	}
	if r.failure != nil {
		return nil, r.failure
	}

	for {
		if r.next < r.batchLen {
			row := r.batch[r.next]
			r.next++

			values, err := r.codec.decode(row)
			if err != nil {
				r.failure = fmt.Errorf("decode %s: %w", r.table.Key(), err)

				return nil, r.failure
			}
			if err := r.digest.addRow(values); err != nil {
				r.failure = fmt.Errorf("hash %s: %w", r.table.Key(), err)

				return nil, r.failure
			}
			r.rowCount++

			return values, nil
		}

		if r.done {
			return nil, io.EOF
		}
		if r.readerErr != nil {
			if errors.Is(r.readerErr, io.EOF) {
				if err := r.verify(); err != nil {
					r.failure = err

					return nil, err
				}
				r.done = true

				return nil, io.EOF
			}
			r.failure = fmt.Errorf("read %s: %w", r.table.Key(), r.readerErr)

			return nil, r.failure
		}

		n, err := r.reader.ReadRows(r.batch)
		r.batchLen = n
		r.next = 0
		r.readerErr = err

		if n == 0 && err == nil {
			r.failure = fmt.Errorf("read %s: %w", r.table.Key(), io.ErrNoProgress)

			return nil, r.failure
		}
	}
}

// Close releases the file. It is safe to call after EOF.
func (r *Rows) Close() error {
	if r.closed {
		return nil
	}
	r.closed = true

	readerErr := r.reader.Close()
	fileErr := r.file.Close()
	if readerErr != nil {
		return fmt.Errorf("close parquet reader: %w", readerErr)
	}
	if fileErr != nil {
		return fmt.Errorf("close rows file: %w", fileErr)
	}

	return nil
}

func (r *Rows) verify() error {
	if r.digest.err != nil {
		return fmt.Errorf("hash %s: %w", r.table.Key(), r.digest.err)
	}
	if r.rowCount != r.table.Rows {
		return fmt.Errorf("bundle table %q has %d rows, manifest says %d",
			r.table.Key(), r.rowCount, r.table.Rows)
	}
	if r.digest.sum() != r.table.Digest {
		return fmt.Errorf("bundle table %q has a digest mismatch", r.table.Key())
	}

	return nil
}
