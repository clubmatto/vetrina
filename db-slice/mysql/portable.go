package mysql

import (
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"matto.club/vetrina/db-slice/bundle"
	"matto.club/vetrina/schema"
)

const (
	secondsPerDay         = 86400
	microsecondDigits     = 6
	microsecondsPerSecond = 1_000_000
	clockParts            = 3
)

//nolint:cyclop // The switch mirrors the MySQL type table.
func mysqlPortableColumn(column schema.Column) (bundle.Column, error) {
	entry := bundle.Column{
		Name:       column.Name,
		SourceType: column.Type,
		Nullable:   column.Nullable,
		Identity:   portableIdentity(column.Identity),
		Default:    column.Default,
		Generated:  column.Generated,
		Generation: portableGeneration(column.Generation),
	}

	native := strings.ToLower(strings.TrimSpace(column.Type))
	base := mysqlBaseType(native)
	unsigned := strings.Contains(native, "unsigned")

	switch base {
	case "tinyint":
		if native == "tinyint(1)" {
			entry.Canonical = bundle.CanonicalBool
		} else {
			entry.Canonical = bundle.CanonicalInt
			entry.Unsigned = unsigned
		}
	case "smallint", "mediumint", "int", "integer", "bigint":
		entry.Canonical = bundle.CanonicalInt
		entry.Unsigned = unsigned
	case "float", "double", "real":
		entry.Canonical = bundle.CanonicalFloat
	case "decimal", "numeric", "dec", "fixed":
		if column.Precision > 0 && column.Scale >= 0 && column.Scale <= column.Precision {
			entry.Canonical = bundle.CanonicalDecimal
			entry.Precision = column.Precision
			entry.Scale = column.Scale
		}
	case "char", "varchar", "tinytext", "text", "mediumtext", "longtext":
		entry.Canonical = bundle.CanonicalText
	case "binary", "varbinary", "tinyblob", "blob", "mediumblob", "longblob":
		entry.Canonical = bundle.CanonicalBytes
	case "date":
		entry.Canonical = bundle.CanonicalDate
	case "time":
		entry.Canonical = bundle.CanonicalTime
	case "datetime":
		entry.Canonical = bundle.CanonicalTimestamp
	case "timestamp":
		entry.Canonical = bundle.CanonicalTimestampTZ
	case "json", "enum", "set", "year", "bit":
		// Source-native types. A same-engine load replays them; a cross-engine
		// load refuses them.
	case "geometry", "point", "linestring", "polygon", "multipoint",
		"multilinestring", "multipolygon", "geometrycollection":
		return bundle.Column{}, fmt.Errorf(
			"mysql column %q has type %q, which db-slice does not export", column.Name, column.Type)
	default:
		return bundle.Column{}, fmt.Errorf(
			"mysql column %q has type %q, which db-slice does not know how to export", column.Name, column.Type)
	}

	return entry, nil
}

func mysqlBaseType(native string) string {
	if at := strings.IndexAny(native, "( "); at >= 0 {
		native = native[:at]
	}

	return strings.TrimSpace(native)
}

func portableIdentity(identity schema.Identity) string {
	switch identity {
	case schema.IdentityAlways:
		return "always"
	case schema.IdentityByDefault:
		return "by_default"
	default:
		return ""
	}
}

func portableGeneration(generation schema.Generation) string {
	switch generation {
	case schema.GenerationStored:
		return "stored"
	case schema.GenerationVirtual:
		return "virtual"
	default:
		return ""
	}
}

//nolint:cyclop,funlen // The switch mirrors the canonical type table.
func mysqlPortableValue(column bundle.Column, value any) (any, error) {
	if value == nil {
		return nil, nil
	}

	switch column.Canonical {
	case bundle.CanonicalBool:
		return mysqlBool(value)

	case bundle.CanonicalInt:
		if column.Unsigned {
			return mysqlUint64(value)
		}

		return mysqlInt64(value)

	case bundle.CanonicalFloat:
		return mysqlFloat(value)

	case bundle.CanonicalDecimal:
		text, err := mysqlText(value)
		if err != nil {
			return nil, err
		}

		unscaled, err := bundle.ParseDecimal(text, column.Scale)
		if err != nil {
			return nil, err
		}
		if err := bundle.CheckDecimalPrecision(unscaled, column.Precision); err != nil {
			return nil, err
		}

		return bundle.FormatDecimal(unscaled, column.Scale), nil

	case bundle.CanonicalText:
		return mysqlText(value)

	case bundle.CanonicalBytes:
		return mysqlBytes(value)

	case bundle.CanonicalDate:
		return mysqlDate(value)

	case bundle.CanonicalTime:
		return mysqlTimeOfDay(value)

	case bundle.CanonicalTimestamp:
		return mysqlTimestamp(value, false)

	case bundle.CanonicalTimestampTZ:
		return mysqlTimestamp(value, true)

	case bundle.CanonicalUUID:
		return mysqlUUID(value)

	case "":
		return mysqlOpaque(value)

	default:
		return nil, fmt.Errorf("unknown canonical type %q", column.Canonical)
	}
}

func mysqlBool(value any) (bool, error) {
	switch v := value.(type) {
	case bool:
		return v, nil
	default:
		n, err := mysqlInt64(value)
		if err != nil {
			return false, err
		}

		return n != 0, nil
	}
}

func mysqlInt64(value any) (int64, error) {
	switch v := value.(type) {
	case int64:
		return v, nil
	case uint64:
		if v > uint64(^uint64(0)>>1) {
			return 0, fmt.Errorf("unsigned value %d does not fit a signed integer", v)
		}

		return int64(v), nil
	case int:
		return int64(v), nil
	case []byte:
		n, err := strconv.ParseInt(strings.TrimSpace(string(v)), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("integer %q: %w", v, err)
		}

		return n, nil
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("integer %q: %w", v, err)
		}

		return n, nil
	default:
		return 0, fmt.Errorf("want an integer value, got %T", value)
	}
}

func mysqlUint64(value any) (uint64, error) {
	switch v := value.(type) {
	case uint64:
		return v, nil
	case int64:
		if v < 0 {
			return 0, fmt.Errorf("negative value %d for an unsigned column", v)
		}

		return uint64(v), nil
	case []byte:
		n, err := strconv.ParseUint(strings.TrimSpace(string(v)), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("unsigned integer %q: %w", v, err)
		}

		return n, nil
	case string:
		n, err := strconv.ParseUint(strings.TrimSpace(v), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("unsigned integer %q: %w", v, err)
		}

		return n, nil
	default:
		return 0, fmt.Errorf("want an unsigned integer value, got %T", value)
	}
}

func mysqlFloat(value any) (float64, error) {
	switch v := value.(type) {
	case float64:
		return v, nil
	case float32:
		return float64(v), nil
	case int64:
		return float64(v), nil
	case uint64:
		return float64(v), nil
	case []byte:
		f, err := strconv.ParseFloat(strings.TrimSpace(string(v)), 64)
		if err != nil {
			return 0, fmt.Errorf("float %q: %w", v, err)
		}

		return f, nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return 0, fmt.Errorf("float %q: %w", v, err)
		}

		return f, nil
	default:
		return 0, fmt.Errorf("want a float value, got %T", value)
	}
}

func mysqlText(value any) (string, error) {
	switch v := value.(type) {
	case []byte:
		return string(v), nil
	case string:
		return v, nil
	default:
		return "", fmt.Errorf("want a text value, got %T", value)
	}
}

func mysqlBytes(value any) ([]byte, error) {
	switch v := value.(type) {
	case []byte:
		return append([]byte(nil), v...), nil
	case string:
		return []byte(v), nil
	default:
		return nil, fmt.Errorf("want a bytes value, got %T", value)
	}
}

func mysqlDate(value any) (int32, error) {
	switch v := value.(type) {
	case time.Time:
		days := time.Date(v.Year(), v.Month(), v.Day(), 0, 0, 0, 0, time.UTC).Unix() / secondsPerDay
		if days < -1<<31 || days > 1<<31-1 {
			return 0, fmt.Errorf("date %s is outside the format's range", v.Format("2006-01-02"))
		}

		return int32(days), nil
	default:
		text, err := mysqlText(value)
		if err != nil {
			return 0, err
		}

		parsed, err := time.Parse("2006-01-02", strings.TrimSpace(text))
		if err != nil {
			return 0, fmt.Errorf("date %q: %w", text, err)
		}

		return int32(parsed.UTC().Unix() / secondsPerDay), nil
	}
}

func mysqlTimeOfDay(value any) (int64, error) {
	if v, ok := value.(time.Time); ok {
		return ((int64(v.Hour())*60+int64(v.Minute()))*60+int64(v.Second()))*microsecondsPerSecond +
			int64(v.Nanosecond())/1000, nil
	}

	text, err := mysqlText(value)
	if err != nil {
		return 0, err
	}

	return parseMySQLTime(strings.TrimSpace(text))
}

// parseMySQLTime reads MySQL's TIME grammar, which includes negative values
// and hours beyond a day.
//
//nolint:cyclop // The parser validates the whole MySQL TIME grammar.
func parseMySQLTime(text string) (int64, error) {
	negative := false
	if strings.HasPrefix(text, "-") {
		negative = true
		text = text[1:]
	} else if strings.HasPrefix(text, "+") {
		text = text[1:]
	}

	parts := strings.Split(text, ":")
	if len(parts) != clockParts {
		return 0, fmt.Errorf("time %q is not HH:MM:SS", text)
	}

	hours, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("time %q: %w", text, err)
	}
	minutes, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("time %q: %w", text, err)
	}

	secondsText := parts[2]
	secondsPart, fraction, _ := strings.Cut(secondsText, ".")
	seconds, err := strconv.ParseInt(secondsPart, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("time %q: %w", text, err)
	}
	if len(fraction) > microsecondDigits {
		fraction = fraction[:microsecondDigits]
	}
	for len(fraction) < microsecondDigits {
		fraction += "0"
	}

	micros, err := strconv.ParseInt(fraction, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("time %q: %w", text, err)
	}

	total := ((hours*60+minutes)*60+seconds)*microsecondsPerSecond + micros
	if negative {
		total = -total
	}

	return total, nil
}

func mysqlTimestamp(value any, withZone bool) (int64, error) {
	if v, ok := value.(time.Time); ok {
		if withZone {
			return v.UnixMicro(), nil
		}

		wall := time.Date(v.Year(), v.Month(), v.Day(),
			v.Hour(), v.Minute(), v.Second(), v.Nanosecond(), time.UTC)

		return wall.UnixMicro(), nil
	}

	text, err := mysqlText(value)
	if err != nil {
		return 0, err
	}

	parsed, err := parseMySQLTimestamp(strings.TrimSpace(text))
	if err != nil {
		return 0, err
	}

	if withZone {
		return parsed.UnixMicro(), nil
	}

	wall := time.Date(parsed.Year(), parsed.Month(), parsed.Day(),
		parsed.Hour(), parsed.Minute(), parsed.Second(), parsed.Nanosecond(), time.UTC)

	return wall.UnixMicro(), nil
}

func parseMySQLTimestamp(text string) (time.Time, error) {
	layouts := []string{
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05.999999999Z07:00",
		"2006-01-02T15:04:05Z07:00",
	}

	for _, layout := range layouts {
		parsed, err := time.Parse(layout, text)
		if err == nil {
			return parsed, nil
		}
	}

	return time.Time{}, fmt.Errorf("timestamp %q is not a MySQL timestamp", text)
}

func mysqlUUID(value any) ([16]byte, error) {
	var uuid [16]byte

	text, err := mysqlText(value)
	if err != nil {
		return uuid, err
	}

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

func mysqlOpaque(value any) ([]byte, error) {
	switch v := value.(type) {
	case []byte:
		return append([]byte(nil), v...), nil
	case string:
		return []byte(v), nil
	default:
		return nil, fmt.Errorf("want a source-native text value, got %T", value)
	}
}
