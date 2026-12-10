package bundle

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"os"
)

const (
	// readBuffer is the initial scan buffer.
	readBuffer = 64 * 1024
	// maxRowBytes bounds one NDJSON line. A row can hold large values, but not
	// an unbounded one.
	maxRowBytes = 64 << 20
)

// Bundle is a complete slice on disk.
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

// Row is one table row. A nil value is SQL NULL.
type Row map[string]*string

// Rows streams the rows of one table and verifies the file checksum at the end.
type Rows struct {
	scanner  *bufio.Scanner
	hash     hash.Hash
	table    Table
	done     bool
	closed   bool
	file     *os.File
	rowCount int64
}

// Rows opens the data file of a table for reading.
func (b *Bundle) Rows(table Table) (*Rows, error) {
	file, err := os.Open(DataPath(b.Dir, table.File))
	if err != nil {
		return nil, fmt.Errorf("open rows of %s: %w", table.Name, err)
	}

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, readBuffer), maxRowBytes)

	return &Rows{
		scanner: scanner,
		hash:    sha256.New(),
		table:   table,
		file:    file,
	}, nil
}

// Next returns the next row, or io.EOF after checking the checksum.
func (r *Rows) Next() (Row, error) {
	if r.done {
		return nil, io.EOF
	}

	if !r.scanner.Scan() {
		r.done = true
		if err := r.scanner.Err(); err != nil {
			return nil, fmt.Errorf("read %s: %w", r.table.Name, err)
		}

		if err := r.verify(); err != nil {
			return nil, err
		}

		return nil, io.EOF
	}

	line := r.scanner.Bytes()

	if _, err := r.hash.Write(line); err != nil {
		return nil, fmt.Errorf("hash %s: %w", r.table.Name, err)
	}
	if _, err := r.hash.Write([]byte{'\n'}); err != nil {
		return nil, fmt.Errorf("hash %s: %w", r.table.Name, err)
	}

	var row Row
	if err := json.Unmarshal(bytes.Clone(line), &row); err != nil {
		return nil, fmt.Errorf("decode %s: %w", r.table.Name, err)
	}

	r.rowCount++

	return row, nil
}

// Count is the number of rows read so far.
func (r *Rows) Count() int64 {
	return r.rowCount
}

// Close releases the file. It is safe to call after EOF.
func (r *Rows) Close() error {
	if r.closed {
		return nil
	}

	r.closed = true

	return r.file.Close()
}

func (r *Rows) verify() error {
	checksum := hex.EncodeToString(r.hash.Sum(nil))
	if checksum != r.table.Checksum {
		return fmt.Errorf("checksum mismatch for %s: the bundle is corrupt", r.table.Name)
	}

	if r.rowCount != r.table.Rows {
		return fmt.Errorf("row count mismatch for %s: manifest says %d, file has %d",
			r.table.Name, r.table.Rows, r.rowCount)
	}

	return nil
}
