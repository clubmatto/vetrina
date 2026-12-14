package bundle

import (
	"bytes"
	"fmt"
	"math"
	"math/big"

	"github.com/parquet-go/parquet-go"
	parquetencoding "github.com/parquet-go/parquet-go/encoding"
)

const parquetTableName = "db_slice_table"

const (
	integerBitWidth          = 64
	decimalInt32MaxPrecision = 9
	decimalInt64MaxPrecision = 18
	uuidByteLength           = 16
)

// rowCodec converts between the manifest's logical rows and Parquet rows.
// Parquet sorts a schema's fields by name, so the codec also remembers how the
// manifest's column order maps onto the file's field order.
type rowCodec struct {
	schema  *parquet.Schema
	columns []Column
	fields  []int
}

func newRowCodec(table Table) (*rowCodec, error) {
	schema, err := parquetSchema(table.Columns)
	if err != nil {
		return nil, err
	}

	fields := schema.Fields()
	if len(fields) != len(table.Columns) {
		return nil, fmt.Errorf("built %d parquet fields for %d columns", len(fields), len(table.Columns))
	}

	columns := make(map[string]int, len(table.Columns))
	for i, column := range table.Columns {
		columns[column.Name] = i
	}

	order := make([]int, len(fields))
	for i, field := range fields {
		index, ok := columns[field.Name()]
		if !ok {
			return nil, fmt.Errorf("parquet field %q has no manifest column", field.Name())
		}
		order[i] = index
	}

	return &rowCodec{schema: schema, columns: table.Columns, fields: order}, nil
}

func parquetSchema(columns []Column) (*parquet.Schema, error) {
	fields := make(parquet.Group, len(columns))
	for _, column := range columns {
		if _, exists := fields[column.Name]; exists {
			return nil, fmt.Errorf("column %q appears more than once", column.Name)
		}

		node, err := parquetNode(column)
		if err != nil {
			return nil, fmt.Errorf("column %q: %w", column.Name, err)
		}
		fields[column.Name] = node
	}

	return parquet.NewSchema(parquetTableName, fields), nil
}

//nolint:cyclop,funlen // The switch mirrors the canonical type table.
func parquetNode(column Column) (parquet.Node, error) {
	var (
		node parquet.Node
		enc  parquetencoding.Encoding
	)

	switch column.Canonical {
	case "":
		node = parquet.Leaf(parquet.ByteArrayType)
		enc = &parquet.RLEDictionary

	case CanonicalBool:
		node = parquet.Leaf(parquet.BooleanType)

	case CanonicalInt:
		if column.Unsigned {
			node = parquet.Uint(integerBitWidth)
		} else {
			node = parquet.Int(integerBitWidth)
		}
		enc = &parquet.DeltaBinaryPacked

	case CanonicalFloat:
		node = parquet.Leaf(parquet.DoubleType)
		enc = &parquet.ByteStreamSplit

	case CanonicalDecimal:
		switch {
		case column.Precision <= decimalInt32MaxPrecision:
			node = parquet.Decimal(column.Scale, column.Precision, parquet.Int32Type)
		case column.Precision <= decimalInt64MaxPrecision:
			node = parquet.Decimal(column.Scale, column.Precision, parquet.Int64Type)
		default:
			node = parquet.Decimal(column.Scale, column.Precision, parquet.ByteArrayType)
		}
		enc = &parquet.RLEDictionary

	case CanonicalText:
		node = parquet.String()
		enc = &parquet.RLEDictionary

	case CanonicalBytes:
		node = parquet.Leaf(parquet.ByteArrayType)
		enc = &parquet.RLEDictionary

	case CanonicalDate:
		node = parquet.Date()
		enc = &parquet.DeltaBinaryPacked

	case CanonicalTime:
		node = parquet.TimeAdjusted(parquet.Microsecond, false)
		enc = &parquet.DeltaBinaryPacked

	case CanonicalTimestamp:
		node = parquet.TimestampAdjusted(parquet.Microsecond, false)
		enc = &parquet.DeltaBinaryPacked

	case CanonicalTimestampTZ:
		node = parquet.TimestampAdjusted(parquet.Microsecond, true)
		enc = &parquet.DeltaBinaryPacked

	case CanonicalUUID:
		node = parquet.UUID()
		enc = &parquet.RLEDictionary

	default:
		return nil, fmt.Errorf("unknown canonical type %q", column.Canonical)
	}

	if enc != nil {
		node = parquet.Encoded(node, enc)
	}
	if column.Nullable {
		node = parquet.Optional(node)
	}

	return node, nil
}

func (c *rowCodec) encode(row []any) (parquet.Row, error) {
	if len(row) != len(c.columns) {
		return nil, fmt.Errorf("row has %d values, want %d", len(row), len(c.columns))
	}

	values := make(parquet.Row, len(c.fields))
	for fieldIndex, columnIndex := range c.fields {
		column := c.columns[columnIndex]
		value := row[columnIndex]

		var parquetValue parquet.Value
		if value == nil {
			if !column.Nullable {
				return nil, fmt.Errorf("column %q is not nullable but the row is null", column.Name)
			}
			parquetValue = parquet.NullValue()
		} else {
			var err error
			parquetValue, err = encodeParquetValue(column, value)
			if err != nil {
				return nil, fmt.Errorf("column %q: %w", column.Name, err)
			}
			if column.Nullable {
				parquetValue.SetDefinitionLevel(1)
			}
		}
		parquetValue.SetColumnIndex(fieldIndex)
		values[fieldIndex] = parquetValue
	}

	return values, nil
}

func (c *rowCodec) decode(row parquet.Row) ([]any, error) {
	if len(row) != len(c.fields) {
		return nil, fmt.Errorf("row has %d values, want %d", len(row), len(c.fields))
	}

	values := make([]any, len(c.columns))
	for fieldIndex, parquetValue := range row {
		if parquetValue.Column() != fieldIndex {
			return nil, fmt.Errorf("row value at position %d names column %d", fieldIndex, parquetValue.Column())
		}
		column := c.columns[c.fields[fieldIndex]]
		value, err := decodeParquetValue(column, parquetValue)
		if err != nil {
			return nil, fmt.Errorf("column %q: %w", column.Name, err)
		}
		values[c.fields[fieldIndex]] = value
	}

	return values, nil
}

//nolint:cyclop,funlen // The switch mirrors the canonical type table.
func encodeParquetValue(column Column, value any) (parquet.Value, error) {
	switch column.Canonical {
	case CanonicalBool:
		v, ok := value.(bool)
		if !ok {
			return parquet.Value{}, fmt.Errorf("want bool, got %T", value)
		}

		return parquet.BooleanValue(v), nil

	case CanonicalInt:
		if column.Unsigned {
			v, ok := value.(uint64)
			if !ok {
				return parquet.Value{}, fmt.Errorf("want uint64, got %T", value)
			}

			return parquet.Int64Value(int64(v)), nil
		}
		v, ok := value.(int64)
		if !ok {
			return parquet.Value{}, fmt.Errorf("want int64, got %T", value)
		}

		return parquet.Int64Value(v), nil

	case CanonicalFloat:
		v, ok := value.(float64)
		if !ok {
			return parquet.Value{}, fmt.Errorf("want float64, got %T", value)
		}

		return parquet.DoubleValue(v), nil

	case CanonicalDecimal:
		v, ok := value.(string)
		if !ok {
			return parquet.Value{}, fmt.Errorf("want decimal string, got %T", value)
		}

		return encodeParquetDecimal(column, v)

	case CanonicalText:
		v, ok := value.(string)
		if !ok {
			return parquet.Value{}, fmt.Errorf("want string, got %T", value)
		}

		return parquet.ByteArrayValue([]byte(v)), nil

	case CanonicalBytes:
		v, ok := value.([]byte)
		if !ok {
			return parquet.Value{}, fmt.Errorf("want []byte, got %T", value)
		}

		return parquet.ByteArrayValue(v), nil

	case CanonicalDate:
		v, ok := value.(int32)
		if !ok {
			return parquet.Value{}, fmt.Errorf("want date as int32 days, got %T", value)
		}

		return parquet.Int32Value(v), nil

	case CanonicalTime, CanonicalTimestamp, CanonicalTimestampTZ:
		v, ok := value.(int64)
		if !ok {
			return parquet.Value{}, fmt.Errorf("want microseconds as int64, got %T", value)
		}

		return parquet.Int64Value(v), nil

	case CanonicalUUID:
		v, ok := value.([16]byte)
		if !ok {
			return parquet.Value{}, fmt.Errorf("want [16]byte, got %T", value)
		}

		return parquet.FixedLenByteArrayValue(v[:]), nil

	case "":
		v, ok := value.([]byte)
		if !ok {
			return parquet.Value{}, fmt.Errorf("want source-native text as []byte, got %T", value)
		}

		return parquet.ByteArrayValue(v), nil

	default:
		return parquet.Value{}, fmt.Errorf("unknown canonical type %q", column.Canonical)
	}
}

func encodeParquetDecimal(column Column, value string) (parquet.Value, error) {
	unscaled, err := ParseDecimal(value, column.Scale)
	if err != nil {
		return parquet.Value{}, err
	}
	if err := CheckDecimalPrecision(unscaled, column.Precision); err != nil {
		return parquet.Value{}, err
	}

	switch {
	case column.Precision <= decimalInt32MaxPrecision:
		if !unscaled.IsInt64() {
			return parquet.Value{}, fmt.Errorf("decimal %q does not fit int32", value)
		}
		number := unscaled.Int64()
		if number < math.MinInt32 || number > math.MaxInt32 {
			return parquet.Value{}, fmt.Errorf("decimal %q does not fit int32", value)
		}

		return parquet.Int32Value(int32(number)), nil

	case column.Precision <= decimalInt64MaxPrecision:
		if !unscaled.IsInt64() {
			return parquet.Value{}, fmt.Errorf("decimal %q does not fit int64", value)
		}

		return parquet.Int64Value(unscaled.Int64()), nil

	default:
		return parquet.ByteArrayValue(DecimalBytes(unscaled)), nil
	}
}

//nolint:cyclop,funlen // The switch mirrors the canonical type table.
func decodeParquetValue(column Column, value parquet.Value) (any, error) {
	if value.IsNull() {
		if !column.Nullable {
			return nil, fmt.Errorf("not-nullable column has a null value")
		}

		return nil, nil
	}

	switch column.Canonical {
	case CanonicalBool:
		if value.Kind() != parquet.Boolean {
			return nil, fmt.Errorf("want boolean, got %s", value.Kind())
		}

		return value.Boolean(), nil

	case CanonicalInt:
		if value.Kind() != parquet.Int64 {
			return nil, fmt.Errorf("want int64, got %s", value.Kind())
		}
		if column.Unsigned {
			return uint64(value.Int64()), nil
		}

		return value.Int64(), nil

	case CanonicalFloat:
		if value.Kind() != parquet.Double {
			return nil, fmt.Errorf("want double, got %s", value.Kind())
		}

		return value.Double(), nil

	case CanonicalDecimal:
		return decodeParquetDecimal(column, value)

	case CanonicalText:
		if value.Kind() != parquet.ByteArray {
			return nil, fmt.Errorf("want byte array, got %s", value.Kind())
		}

		return string(value.ByteArray()), nil

	case CanonicalBytes, "":
		if value.Kind() != parquet.ByteArray {
			return nil, fmt.Errorf("want byte array, got %s", value.Kind())
		}

		return bytes.Clone(value.ByteArray()), nil

	case CanonicalDate:
		if value.Kind() != parquet.Int32 {
			return nil, fmt.Errorf("want date as int32, got %s", value.Kind())
		}

		return value.Int32(), nil

	case CanonicalTime, CanonicalTimestamp, CanonicalTimestampTZ:
		if value.Kind() != parquet.Int64 {
			return nil, fmt.Errorf("want microseconds as int64, got %s", value.Kind())
		}

		return value.Int64(), nil

	case CanonicalUUID:
		if value.Kind() != parquet.FixedLenByteArray {
			return nil, fmt.Errorf("want fixed-length byte array, got %s", value.Kind())
		}
		data := value.ByteArray()
		if len(data) != uuidByteLength {
			return nil, fmt.Errorf("uuid has %d bytes, want 16", len(data))
		}
		var uuid [uuidByteLength]byte
		copy(uuid[:], data)

		return uuid, nil

	default:
		return nil, fmt.Errorf("unknown canonical type %q", column.Canonical)
	}
}

func decodeParquetDecimal(column Column, value parquet.Value) (string, error) {
	var unscaled *big.Int

	switch {
	case column.Precision <= decimalInt32MaxPrecision:
		if value.Kind() != parquet.Int32 {
			return "", fmt.Errorf("want int32 decimal, got %s", value.Kind())
		}
		unscaled = big.NewInt(int64(value.Int32()))

	case column.Precision <= decimalInt64MaxPrecision:
		if value.Kind() != parquet.Int64 {
			return "", fmt.Errorf("want int64 decimal, got %s", value.Kind())
		}
		unscaled = big.NewInt(value.Int64())

	default:
		if value.Kind() != parquet.ByteArray {
			return "", fmt.Errorf("want byte array decimal, got %s", value.Kind())
		}
		var err error
		unscaled, err = DecimalFromBytes(value.ByteArray())
		if err != nil {
			return "", err
		}
	}

	return FormatDecimal(unscaled, column.Scale), nil
}
