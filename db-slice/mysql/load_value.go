package mysql

import (
	"fmt"
	"time"

	"matto.club/vetrina/db-slice/bundle"
)

const (
	secondsPerHour   = 3600
	secondsPerMinute = 60
)

// mysqlLoadValue turns a format 2 value into the parameter its MySQL column
// parses. Times and dates travel as text so the driver never applies a zone of
// its own; the session time zone is UTC.
//
//nolint:cyclop,funlen // The switch mirrors the canonical type table.
func mysqlLoadValue(column bundle.Column, value any) (any, error) {
	if value == nil {
		return nil, nil
	}

	switch column.Canonical {
	case bundle.CanonicalBool:
		v, ok := value.(bool)
		if !ok {
			return nil, fmt.Errorf("expected bool, got %T", value)
		}
		if v {
			return int64(1), nil
		}

		return int64(0), nil

	case bundle.CanonicalInt:
		switch v := value.(type) {
		case int64, uint64:
			return v, nil
		default:
			return nil, fmt.Errorf("expected integer, got %T", value)
		}

	case bundle.CanonicalFloat:
		v, ok := value.(float64)
		if !ok {
			return nil, fmt.Errorf("expected float64, got %T", value)
		}

		return v, nil

	case bundle.CanonicalDecimal, bundle.CanonicalText:
		v, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("expected string, got %T", value)
		}

		return v, nil

	case bundle.CanonicalBytes:
		v, ok := value.([]byte)
		if !ok {
			return nil, fmt.Errorf("expected []byte, got %T", value)
		}

		return v, nil

	case bundle.CanonicalDate:
		days, ok := value.(int32)
		if !ok {
			return nil, fmt.Errorf("expected int32 date, got %T", value)
		}

		return time.Unix(int64(days)*secondsPerDay, 0).UTC().Format("2006-01-02"), nil

	case bundle.CanonicalTime:
		micros, ok := value.(int64)
		if !ok {
			return nil, fmt.Errorf("expected int64 time, got %T", value)
		}

		return formatMySQLTime(micros), nil

	case bundle.CanonicalTimestamp, bundle.CanonicalTimestampTZ:
		micros, ok := value.(int64)
		if !ok {
			return nil, fmt.Errorf("expected int64 timestamp, got %T", value)
		}

		return time.UnixMicro(micros).UTC().Format("2006-01-02 15:04:05.000000"), nil

	case bundle.CanonicalUUID:
		raw, ok := value.([16]byte)
		if !ok {
			return nil, fmt.Errorf("expected [16]byte uuid, got %T", value)
		}

		return fmt.Sprintf("%x-%x-%x-%x-%x",
			raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16]), nil

	case "":
		switch v := value.(type) {
		case []byte:
			return string(v), nil
		case string:
			return v, nil
		default:
			return nil, fmt.Errorf("expected source-native text, got %T", value)
		}

	default:
		return nil, fmt.Errorf("unknown canonical type %q", column.Canonical)
	}
}

func formatMySQLTime(micros int64) string {
	sign := ""
	if micros < 0 {
		sign = "-"
		micros = -micros
	}

	seconds := micros / microsecondsPerSecond
	fraction := micros % microsecondsPerSecond
	hours := seconds / secondsPerHour
	minutes := (seconds / secondsPerMinute) % secondsPerMinute
	secs := seconds % secondsPerMinute

	return fmt.Sprintf("%s%02d:%02d:%02d.%06d", sign, hours, minutes, secs, fraction)
}
