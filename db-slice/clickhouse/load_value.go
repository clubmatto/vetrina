package clickhouse

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"matto.club/vetrina/db-slice/bundle"
)

const (
	microsecondsPerSecond = 1_000_000
	secondsPerMinute      = 60
	secondsPerHour        = 3600
)

// clickhouseLoadValue turns a format 2 value into the string parameter of the
// CAST expression the loader builds for the source type.
//
//nolint:cyclop,funlen // The switch mirrors the canonical type table.
func clickhouseLoadValue(column bundle.Column, value any) (any, error) {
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
			return "1", nil
		}

		return "0", nil

	case bundle.CanonicalInt:
		switch v := value.(type) {
		case int64:
			return strconv.FormatInt(v, 10), nil
		case uint64:
			return strconv.FormatUint(v, 10), nil
		default:
			return nil, fmt.Errorf("expected integer, got %T", value)
		}

	case bundle.CanonicalFloat:
		v, ok := value.(float64)
		if !ok {
			return nil, fmt.Errorf("expected float64, got %T", value)
		}

		return clickhouseFloatString(v), nil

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

		return string(v), nil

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

		return formatTimeOfDay(micros), nil

	case bundle.CanonicalTimestamp:
		micros, ok := value.(int64)
		if !ok {
			return nil, fmt.Errorf("expected int64 timestamp, got %T", value)
		}

		return time.UnixMicro(micros).UTC().Format("2006-01-02 15:04:05.000000"), nil

	case bundle.CanonicalTimestampTZ:
		micros, ok := value.(int64)
		if !ok {
			return nil, fmt.Errorf("expected int64 timestamp, got %T", value)
		}

		return clickhouseTimestampString(column, micros)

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

func clickhouseFloatString(value float64) string {
	switch {
	case math.IsNaN(value):
		return "nan"
	case math.IsInf(value, 1):
		return "inf"
	case math.IsInf(value, -1):
		return "-inf"
	default:
		return strconv.FormatFloat(value, 'g', -1, 64)
	}
}

func clickhouseTimestampString(column bundle.Column, micros int64) (string, error) {
	zone := clickhouseTypeTimezone(column.SourceType)
	location := time.UTC
	if zone != "" && !strings.EqualFold(zone, "UTC") && !strings.EqualFold(zone, "Etc/UTC") {
		loaded, err := time.LoadLocation(zone)
		if err != nil {
			return "", fmt.Errorf("load time zone %q: %w", zone, err)
		}
		location = loaded
	}

	return time.UnixMicro(micros).In(location).Format("2006-01-02 15:04:05.000000"), nil
}

func formatTimeOfDay(micros int64) string {
	sign := ""
	if micros < 0 {
		sign = "-"
		micros = -micros
	}

	seconds := micros / microsecondsPerSecond
	fraction := micros % microsecondsPerSecond

	return fmt.Sprintf("%s%02d:%02d:%02d.%06d",
		sign, seconds/secondsPerHour, (seconds/secondsPerMinute)%secondsPerMinute,
		seconds%secondsPerMinute, fraction)
}
