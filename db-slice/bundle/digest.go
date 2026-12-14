package bundle

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash"
	"math"
)

// tableDigest hashes the portable schema and every portable row of one table.
//
// The digest is a format-level value, not a hash of the Parquet bytes. A
// reader that decodes the same rows gets the same digest regardless of the
// writer's library, compression codec, or columnar encoding.
type tableDigest struct {
	hash    hash.Hash
	columns []Column
	err     error
}

func newTableDigest(table Table) *tableDigest {
	d := &tableDigest{hash: sha256.New(), columns: table.Columns}

	d.string(digestMagic)
	d.uint32(digestVersion)
	d.string(table.Schema)
	d.string(table.Name)
	d.uint32(uint32(len(table.Columns)))
	for _, column := range table.Columns {
		d.string(column.Name)
		d.string(column.Canonical)
		d.string(column.SourceType)
		d.bool(column.Nullable)
		d.bool(column.Unsigned)
		d.uint32(uint32(column.Precision))
		d.uint32(uint32(column.Scale))
	}

	return d
}

// addRow hashes one row in manifest column order.
func (d *tableDigest) addRow(row []any) error {
	if d.err != nil {
		return d.err
	}
	if len(row) != len(d.columns) {
		return fmt.Errorf("row has %d values, want %d", len(row), len(d.columns))
	}

	for i, column := range d.columns {
		value := row[i]
		if value == nil {
			if !column.Nullable {
				return fmt.Errorf("column %q is not nullable but the row is null", column.Name)
			}
			d.write([]byte{0})

			continue
		}

		encoded, err := columnValueBytes(column, value)
		if err != nil {
			return fmt.Errorf("column %q: %w", column.Name, err)
		}
		d.write([]byte{1})
		d.uint64(uint64(len(encoded)))
		d.write(encoded)
	}

	return d.err
}

func (d *tableDigest) sum() string {
	return hex.EncodeToString(d.hash.Sum(nil))
}

func (d *tableDigest) string(value string) {
	d.uint32(uint32(len(value)))
	d.write([]byte(value))
}

func (d *tableDigest) bool(value bool) {
	if value {
		d.write([]byte{1})
	} else {
		d.write([]byte{0})
	}
}

func (d *tableDigest) write(value []byte) {
	if d.err != nil {
		return
	}
	_, d.err = d.hash.Write(value)
}

func (d *tableDigest) uint32(value uint32) {
	var buffer [4]byte
	binary.BigEndian.PutUint32(buffer[:], value)
	d.write(buffer[:])
}

func (d *tableDigest) uint64(value uint64) {
	var buffer [8]byte
	binary.BigEndian.PutUint64(buffer[:], value)
	d.write(buffer[:])
}

//nolint:gocognit,cyclop,funlen // The switch mirrors the canonical type table.
func columnValueBytes(column Column, value any) ([]byte, error) {
	switch column.Canonical {
	case CanonicalBool:
		v, ok := value.(bool)
		if !ok {
			return nil, fmt.Errorf("want bool, got %T", value)
		}
		if v {
			return []byte{1}, nil
		}

		return []byte{0}, nil

	case CanonicalInt:
		var buffer [8]byte
		if column.Unsigned {
			v, ok := value.(uint64)
			if !ok {
				return nil, fmt.Errorf("want uint64, got %T", value)
			}
			binary.BigEndian.PutUint64(buffer[:], v)
		} else {
			v, ok := value.(int64)
			if !ok {
				return nil, fmt.Errorf("want int64, got %T", value)
			}
			binary.BigEndian.PutUint64(buffer[:], uint64(v))
		}

		return buffer[:], nil

	case CanonicalFloat:
		v, ok := value.(float64)
		if !ok {
			return nil, fmt.Errorf("want float64, got %T", value)
		}
		var buffer [8]byte
		binary.BigEndian.PutUint64(buffer[:], math.Float64bits(v))

		return buffer[:], nil

	case CanonicalDecimal:
		v, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("want decimal string, got %T", value)
		}
		normalized, err := NormalizeDecimal(v, column.Scale)
		if err != nil {
			return nil, err
		}

		return []byte(normalized), nil

	case CanonicalText:
		v, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("want string, got %T", value)
		}

		return []byte(v), nil

	case CanonicalBytes:
		v, ok := value.([]byte)
		if !ok {
			return nil, fmt.Errorf("want []byte, got %T", value)
		}

		return v, nil

	case CanonicalDate:
		v, ok := value.(int32)
		if !ok {
			return nil, fmt.Errorf("want date days as int32, got %T", value)
		}
		var buffer [4]byte
		binary.BigEndian.PutUint32(buffer[:], uint32(v))

		return buffer[:], nil

	case CanonicalTime, CanonicalTimestamp, CanonicalTimestampTZ:
		v, ok := value.(int64)
		if !ok {
			return nil, fmt.Errorf("want microseconds as int64, got %T", value)
		}
		var buffer [8]byte
		binary.BigEndian.PutUint64(buffer[:], uint64(v))

		return buffer[:], nil

	case CanonicalUUID:
		v, ok := value.([16]byte)
		if !ok {
			return nil, fmt.Errorf("want [16]byte, got %T", value)
		}

		return v[:], nil

	case "":
		v, ok := value.([]byte)
		if !ok {
			return nil, fmt.Errorf("want source-native text as []byte, got %T", value)
		}

		return v, nil

	default:
		return nil, fmt.Errorf("unknown canonical type %q", column.Canonical)
	}
}
