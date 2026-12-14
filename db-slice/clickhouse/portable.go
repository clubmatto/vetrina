package clickhouse

import (
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"matto.club/vetrina/db-slice/bundle"
	"matto.club/vetrina/schema"
)

const (
	secondsPerDay          = 86400
	decimal32MaxPrecision  = 9
	decimal64MaxPrecision  = 18
	decimal128MaxPrecision = 38
	maxCanonicalPrecision  = 38
	maxCanonicalTimestamp  = 6
	decimalParameterCount  = 2
	floatBitPatternLength  = 16
)

//nolint:cyclop,funlen // The switch mirrors the ClickHouse type table.
func clickhousePortableColumn(column schema.Column) (bundle.Column, error) {
	entry := bundle.Column{
		Name:       column.Name,
		SourceType: column.Type,
		Nullable:   column.Nullable,
		Identity:   string(column.Identity),
		Default:    column.Default,
		Generated:  column.Generated,
		Generation: string(column.Generation),
	}

	base, params, nullable := unwrapType(column.Type)
	entry.Nullable = entry.Nullable || nullable

	switch base {
	case "bool", "boolean":
		entry.Canonical = bundle.CanonicalBool
	case "int8", "int16", "int32", "int64":
		entry.Canonical = bundle.CanonicalInt
	case "uint8", "uint16", "uint32", "uint64":
		entry.Canonical = bundle.CanonicalInt
		entry.Unsigned = true
	case "float32", "float64":
		entry.Canonical = bundle.CanonicalFloat
	case "decimal":
		precision, scale, ok := parseDecimalParams(params)
		if ok && precision <= maxCanonicalPrecision {
			entry.Canonical = bundle.CanonicalDecimal
			entry.Precision = precision
			entry.Scale = scale
		} else if !ok {
			return bundle.Column{}, fmt.Errorf("clickhouse column %q has an invalid decimal type %q",
				column.Name, column.Type)
		}
	case "decimal32", "decimal64", "decimal128":
		precision := map[string]int{
			"decimal32": decimal32MaxPrecision, "decimal64": decimal64MaxPrecision,
			"decimal128": decimal128MaxPrecision,
		}[base]
		if scale, ok := parseScaleParams(params); ok && scale <= precision {
			entry.Canonical = bundle.CanonicalDecimal
			entry.Precision = precision
			entry.Scale = scale
		} else {
			return bundle.Column{}, fmt.Errorf("clickhouse column %q has an invalid decimal type %q",
				column.Name, column.Type)
		}
	case "string":
		entry.Canonical = bundle.CanonicalText
	case "date", "date32":
		entry.Canonical = bundle.CanonicalDate
	case "datetime":
		entry.Canonical = bundle.CanonicalTimestampTZ
	case "datetime64":
		precision := 0
		if len(params) > 0 {
			parsed, err := strconv.Atoi(strings.TrimSpace(params[0]))
			if err != nil {
				return bundle.Column{}, fmt.Errorf("clickhouse column %q has an invalid DateTime64 precision: %w",
					column.Name, err)
			}
			precision = parsed
		}
		if precision <= maxCanonicalTimestamp {
			entry.Canonical = bundle.CanonicalTimestampTZ
		}
	case "uuid":
		entry.Canonical = bundle.CanonicalUUID
	case "decimal256", "int128", "int256", "uint128", "uint256",
		"fixedstring", "enum8", "enum16", "array", "tuple", "ipv4", "ipv6":
		// Source-native types. A same-engine load replays them; a cross-engine
		// load refuses them.
	default:
		return bundle.Column{}, fmt.Errorf(
			"clickhouse column %q has type %q, which db-slice does not know how to export",
			column.Name, column.Type)
	}

	return entry, nil
}

func parseDecimalParams(params []string) (int, int, bool) {
	if len(params) != decimalParameterCount {
		return 0, 0, false
	}

	precision, err := strconv.Atoi(strings.TrimSpace(params[0]))
	if err != nil || precision < 1 {
		return 0, 0, false
	}
	scale, err := strconv.Atoi(strings.TrimSpace(params[1]))
	if err != nil || scale < 0 || scale > precision {
		return 0, 0, false
	}

	return precision, scale, true
}

func parseScaleParams(params []string) (int, bool) {
	if len(params) != 1 {
		return 0, false
	}

	scale, err := strconv.Atoi(strings.TrimSpace(params[0]))

	return scale, err == nil
}

//nolint:cyclop,funlen // The switch mirrors the canonical type table.
func clickhousePortableValue(column bundle.Column, value any) (any, error) {
	if value == nil {
		return nil, nil
	}

	text, err := clickhouseText(value)
	if err != nil {
		return nil, err
	}

	switch column.Canonical {
	case bundle.CanonicalBool:
		return clickhouseBool(text)
	case bundle.CanonicalInt:
		if column.Unsigned {
			parsed, err := strconv.ParseUint(strings.TrimSpace(text), 10, 64)
			if err != nil {
				return nil, fmt.Errorf("unsigned integer %q: %w", text, err)
			}

			return parsed, nil
		}
		parsed, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("integer %q: %w", text, err)
		}

		return parsed, nil
	case bundle.CanonicalFloat:
		return clickhouseFloat(text)
	case bundle.CanonicalDecimal:
		unscaled, err := bundle.ParseDecimal(text, column.Scale)
		if err != nil {
			return nil, err
		}
		if err := bundle.CheckDecimalPrecision(unscaled, column.Precision); err != nil {
			return nil, err
		}

		return bundle.FormatDecimal(unscaled, column.Scale), nil
	case bundle.CanonicalText:
		return text, nil
	case bundle.CanonicalBytes:
		return []byte(text), nil
	case bundle.CanonicalDate:
		return clickhouseDate(text)
	case bundle.CanonicalTimestampTZ:
		micros, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("timestamp %q: %w", text, err)
		}

		return micros, nil
	case bundle.CanonicalUUID:
		return clickhouseUUID(text)
	case "":
		return []byte(text), nil
	default:
		return nil, fmt.Errorf("clickhouse cannot read canonical type %q", column.Canonical)
	}
}

func clickhouseText(value any) (string, error) {
	switch v := value.(type) {
	case string:
		return v, nil
	case []byte:
		return string(v), nil
	default:
		return "", fmt.Errorf("want a text value, got %T", value)
	}
}

func clickhouseBool(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "1", "true", "t":
		return true, nil
	case "0", "false", "f":
		return false, nil
	default:
		return false, fmt.Errorf("boolean %q is not recognized", text)
	}
}

func clickhouseFloat(text string) (float64, error) {
	trimmed := strings.TrimSpace(strings.ToLower(text))
	if trimmed == "nan" {
		return math.NaN(), nil
	}
	if len(trimmed) != floatBitPatternLength {
		return 0, fmt.Errorf("float %q is not a 16 digit IEEE bit pattern", text)
	}

	bits, err := strconv.ParseUint(trimmed, 16, 64)
	if err != nil {
		return 0, fmt.Errorf("float %q: %w", text, err)
	}

	return math.Float64frombits(bits), nil
}

func clickhouseDate(text string) (int32, error) {
	parsed, err := time.Parse("2006-01-02", strings.TrimSpace(text))
	if err != nil {
		return 0, fmt.Errorf("date %q: %w", text, err)
	}

	days := parsed.UTC().Unix() / secondsPerDay
	if days < math.MinInt32 || days > math.MaxInt32 {
		return 0, fmt.Errorf("date %q is outside the format's range", text)
	}

	return int32(days), nil
}

func clickhouseUUID(text string) ([16]byte, error) {
	var uuid [16]byte

	raw, err := hex.DecodeString(strings.ReplaceAll(strings.TrimSpace(text), "-", ""))
	if err != nil {
		return uuid, fmt.Errorf("uuid %q: %w", text, err)
	}
	if len(raw) != len(uuid) {
		return uuid, fmt.Errorf("uuid %q is not 32 hex digits", text)
	}
	copy(uuid[:], raw)

	return uuid, nil
}

// clickhouseSelectExpr renders the SQL expression that returns one column in
// the text form clickhousePortableValue reads.
//
//nolint:cyclop // The switch mirrors the canonical type table.
func clickhouseSelectExpr(column schema.Column, reference string) (string, error) {
	portable, err := clickhousePortableColumn(column)
	if err != nil {
		return "", err
	}

	var inner string
	switch portable.Canonical {
	case bundle.CanonicalBool:
		inner = fmt.Sprintf("if(%s, '1', '0')", reference)
	case bundle.CanonicalInt:
		inner = fmt.Sprintf("toString(%s)", reference)
	case bundle.CanonicalFloat:
		inner = fmt.Sprintf("if(isNaN(%s), 'nan', lower(lpad(hex("+
			"reinterpretAsUInt64(reinterpretAsString(toFloat64(%s)))), 16, '0')))", reference, reference)
	case bundle.CanonicalDecimal:
		inner = fmt.Sprintf("toString(%s)", reference)
	case bundle.CanonicalText:
		inner = fmt.Sprintf("toString(%s)", reference)
	case bundle.CanonicalDate:
		inner = fmt.Sprintf("formatDateTime(%s, '%%Y-%%m-%%d')", reference)
	case bundle.CanonicalTimestampTZ:
		inner = fmt.Sprintf("toString(toUnixTimestamp64Micro(toDateTime64(%s, 6)))", reference)
	case bundle.CanonicalUUID:
		inner = fmt.Sprintf("toString(%s)", reference)
	case "":
		inner = fmt.Sprintf("toString(%s)", reference)
	default:
		return "", fmt.Errorf("clickhouse cannot select canonical type %q", portable.Canonical)
	}

	if portable.Nullable {
		inner = fmt.Sprintf("if(isNull(%s), NULL, %s)", reference, inner)
	}

	return inner, nil
}

// clickhouseTypeTimezone returns the explicit timezone a DateTime or DateTime64
// type carries, or "UTC" for a type without one.
func clickhouseTypeTimezone(sourceType string) string {
	base, params, _ := unwrapType(sourceType)

	switch base {
	case "datetime":
		if len(params) > 0 {
			return unquoteParam(params[0])
		}
	case "datetime64":
		if len(params) > 1 {
			return unquoteParam(params[1])
		}
	}

	return "UTC"
}
