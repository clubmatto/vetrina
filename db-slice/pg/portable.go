package pg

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
	secondsPerDay         = 86400
	clockParts            = 3
	microsecondDigits     = 6
	microsecondsPerSecond = 1_000_000
	uuidHexDigits         = 32
	uuidStringLength      = 36
)

// portableColumns converts the source catalog's columns into the format 2
// manifest description. Unsupported types stay source-native: they can be
// replayed into the same engine, and a cross-engine load must refuse them.
func portableColumns(columns []schema.Column, kept map[string]bool) []bundle.Column {
	portable := make([]bundle.Column, 0, len(columns))
	for _, column := range columns {
		if !kept[column.Name] {
			continue
		}
		portable = append(portable, portableColumn(column))
	}

	return portable
}

//nolint:cyclop // The switch mirrors the canonical type table.
func portableColumn(column schema.Column) bundle.Column {
	entry := bundle.Column{
		Name:       column.Name,
		SourceType: column.Type,
		Nullable:   column.Nullable,
		Identity:   portableIdentity(column.Identity),
		Serial:     column.Sequence != "",
		Default:    column.Default,
		Generated:  column.Generated,
		Generation: portableGeneration(column.Generation),
	}

	if column.Array {
		return entry
	}

	switch baseTypeName(column.Type) {
	case "smallint", "integer", "bigint", "smallserial", "serial", "bigserial":
		entry.Canonical = bundle.CanonicalInt
	case "bool", "boolean":
		entry.Canonical = bundle.CanonicalBool
	case "real", "double precision":
		entry.Canonical = bundle.CanonicalFloat
	case "numeric", "decimal":
		if column.Precision > 0 && column.Scale >= 0 && column.Scale <= column.Precision {
			entry.Canonical = bundle.CanonicalDecimal
			entry.Precision = column.Precision
			entry.Scale = column.Scale
		}
	case "text", "character varying", "character", "name", "citext":
		entry.Canonical = bundle.CanonicalText
	case "bytea":
		entry.Canonical = bundle.CanonicalBytes
	case "date":
		entry.Canonical = bundle.CanonicalDate
	case "time without time zone":
		entry.Canonical = bundle.CanonicalTime
	case "timestamp without time zone":
		entry.Canonical = bundle.CanonicalTimestamp
	case "timestamp with time zone":
		entry.Canonical = bundle.CanonicalTimestampTZ
	case "uuid":
		entry.Canonical = bundle.CanonicalUUID
	}

	return entry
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

// baseTypeName removes type modifiers and lowercases the result, so
// `timestamp(3) with time zone` becomes `timestamp with time zone`.
func baseTypeName(native string) string {
	for {
		open := strings.Index(native, "(")
		if open < 0 {
			break
		}
		close := strings.Index(native[open:], ")")
		if close < 0 {
			break
		}
		native = native[:open] + native[open+close+1:]
	}

	return strings.ToLower(strings.TrimSpace(native))
}

// portableValue converts one source text value into the format's Go value for
// its canonical type.
//
//nolint:cyclop,funlen // The switch mirrors the canonical type table.
func portableValue(column bundle.Column, value any) (any, error) {
	if value == nil {
		return nil, nil
	}

	text, ok := value.(string)
	if !ok {
		return nil, fmt.Errorf("want string value, got %T", value)
	}

	switch column.Canonical {
	case bundle.CanonicalBool:
		return parsePostgresBool(text)

	case bundle.CanonicalInt:
		if column.Unsigned {
			n, err := strconv.ParseUint(strings.TrimSpace(text), 10, 64)
			if err != nil {
				return nil, fmt.Errorf("integer %q: %w", text, err)
			}

			return n, nil
		}
		n, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("integer %q: %w", text, err)
		}

		return n, nil

	case bundle.CanonicalFloat:
		return parsePostgresFloat(text)

	case bundle.CanonicalDecimal:
		if _, err := bundle.ParseDecimal(text, column.Scale); err != nil {
			return nil, err
		}

		return text, nil

	case bundle.CanonicalText:
		return text, nil

	case bundle.CanonicalBytes:
		return parsePostgresBytea(text)

	case bundle.CanonicalDate:
		return parsePostgresDate(text)

	case bundle.CanonicalTime:
		return parsePostgresTime(text)

	case bundle.CanonicalTimestamp:
		return parsePostgresTimestamp(text, false)

	case bundle.CanonicalTimestampTZ:
		return parsePostgresTimestamp(text, true)

	case bundle.CanonicalUUID:
		return parsePostgresUUID(text)

	case "":
		return []byte(text), nil

	default:
		return nil, fmt.Errorf("unknown canonical type %q", column.Canonical)
	}
}

func parsePostgresBool(text string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "t", "true", "1", "yes", "on":
		return true, nil
	case "f", "false", "0", "no", "off":
		return false, nil
	default:
		return false, fmt.Errorf("boolean %q is not recognized", text)
	}
}

func parsePostgresFloat(text string) (float64, error) {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "nan":
		return math.NaN(), nil
	case "infinity", "inf", "+infinity", "+inf":
		return math.Inf(1), nil
	case "-infinity", "-inf":
		return math.Inf(-1), nil
	}

	value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil {
		return 0, fmt.Errorf("float %q: %w", text, err)
	}

	return value, nil
}

func parsePostgresBytea(text string) ([]byte, error) {
	s := strings.TrimSpace(text)
	if strings.HasPrefix(s, `\x`) || strings.HasPrefix(s, `\X`) {
		s = s[2:]
	}
	if len(s)%2 != 0 {
		return nil, fmt.Errorf("bytea %q has an odd number of hex digits", text)
	}

	value, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("bytea %q: %w", text, err)
	}

	return value, nil
}

func parsePostgresDate(text string) (int32, error) {
	s := strings.TrimSpace(text)
	value, err := time.Parse("2006-01-02", s)
	if err != nil {
		return 0, fmt.Errorf("date %q: %w", text, err)
	}

	days := value.UTC().Unix() / secondsPerDay
	if days < math.MinInt32 || days > math.MaxInt32 {
		return 0, fmt.Errorf("date %q is outside the Parquet date range", text)
	}

	return int32(days), nil
}

func parsePostgresTime(text string) (int64, error) {
	s := strings.TrimSpace(text)

	parts := strings.Split(s, ":")
	if len(parts) != clockParts {
		return 0, fmt.Errorf("time %q is not HH:MM:SS", text)
	}

	hours, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, fmt.Errorf("time %q: %w", text, err)
	}
	minutes, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, fmt.Errorf("time %q: %w", text, err)
	}

	secondsText := parts[2]
	secondsPart, fraction, _ := strings.Cut(secondsText, ".")
	seconds, err := strconv.Atoi(secondsPart)
	if err != nil {
		return 0, fmt.Errorf("time %q: %w", text, err)
	}
	if len(fraction) > microsecondDigits {
		return 0, fmt.Errorf("time %q has more than microsecond precision", text)
	}
	for len(fraction) < microsecondDigits {
		fraction += "0"
	}
	micros, err := strconv.Atoi(fraction)
	if err != nil {
		return 0, fmt.Errorf("time %q: %w", text, err)
	}

	total := ((int64(hours)*60+int64(minutes))*60+int64(seconds))*microsecondsPerSecond + int64(micros)
	if total < 0 || total > 86_400_000_000 {
		return 0, fmt.Errorf("time %q is outside a day", text)
	}

	return total, nil
}

func parsePostgresTimestamp(text string, withZone bool) (int64, error) {
	value, err := parseTimestampText(strings.TrimSpace(text), withZone)
	if err != nil {
		return 0, fmt.Errorf("timestamp %q: %w", text, err)
	}

	if withZone {
		return value.UTC().UnixMicro(), nil
	}

	wall := time.Date(value.Year(), value.Month(), value.Day(),
		value.Hour(), value.Minute(), value.Second(), value.Nanosecond(), time.UTC)

	return wall.UnixMicro(), nil
}

func parseTimestampText(text string, withZone bool) (time.Time, error) {
	layouts := []string{
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
	}
	if withZone {
		layouts = []string{
			"2006-01-02 15:04:05.999999999-07",
			"2006-01-02 15:04:05.999999999-07:00",
			"2006-01-02 15:04:05-07",
			"2006-01-02 15:04:05-07:00",
			"2006-01-02 15:04:05.999999999Z07:00",
			"2006-01-02 15:04:05Z07:00",
		}
	}

	for _, layout := range layouts {
		value, err := time.Parse(layout, text)
		if err == nil {
			return value, nil
		}
	}

	return time.Time{}, fmt.Errorf("not an ISO timestamp")
}

func parsePostgresUUID(text string) ([16]byte, error) {
	var uuid [16]byte

	s := strings.ReplaceAll(strings.TrimSpace(text), "-", "")
	if len(s) != uuidHexDigits {
		return uuid, fmt.Errorf("uuid %q is not 32 hex digits", text)
	}

	raw, err := hex.DecodeString(s)
	if err != nil {
		return uuid, fmt.Errorf("uuid %q: %w", text, err)
	}
	copy(uuid[:], raw)

	return uuid, nil
}
