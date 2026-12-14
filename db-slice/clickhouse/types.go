package clickhouse

import (
	"strings"
)

const minQuotedLength = 2

// unwrapType removes the Nullable and LowCardinality wrappers and returns the
// base type, its top-level parameters, and whether any wrapper was nullable.
func unwrapType(native string) (string, []string, bool) {
	native = strings.TrimSpace(native)
	nullable := false

	for {
		lower := strings.ToLower(native)
		switch {
		case strings.HasPrefix(lower, "nullable(") && strings.HasSuffix(native, ")"):
			nullable = true
			native = strings.TrimSpace(native[len("nullable(") : len(native)-1])
		case strings.HasPrefix(lower, "lowcardinality(") && strings.HasSuffix(native, ")"):
			native = strings.TrimSpace(native[len("lowcardinality(") : len(native)-1])
		default:
			return splitType(native, nullable)
		}
	}
}

func splitType(native string, nullable bool) (string, []string, bool) {
	open := strings.Index(native, "(")
	if open < 0 || !strings.HasSuffix(native, ")") {
		return strings.ToLower(strings.TrimSpace(native)), nil, nullable
	}

	base := strings.ToLower(strings.TrimSpace(native[:open]))
	body := native[open+1 : len(native)-1]

	return base, splitTopLevel(body), nullable
}

// splitTopLevel splits a parameter list on commas that are not inside quotes
// or nested parentheses.
//
//nolint:cyclop // The state machine handles quotes, escapes, and nested parentheses.
func splitTopLevel(body string) []string {
	var (
		parts   []string
		current strings.Builder
		depth   int
		quote   byte
	)

	for i := 0; i < len(body); i++ {
		c := body[i]
		if quote != 0 {
			current.WriteByte(c)
			if c == '\\' && quote != '`' && i+1 < len(body) {
				current.WriteByte(body[i+1])
				i++
			} else if c == quote {
				quote = 0
			}

			continue
		}
		switch c {
		case '\'', '"', '`':
			quote = c
			current.WriteByte(c)
		case '(':
			depth++
			current.WriteByte(c)
		case ')':
			depth--
			current.WriteByte(c)
		case ',':
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(current.String()))
				current.Reset()
			} else {
				current.WriteByte(c)
			}
		default:
			current.WriteByte(c)
		}
	}

	parts = append(parts, strings.TrimSpace(current.String()))

	return parts
}

func unquoteParam(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= minQuotedLength {
		if (value[0] == '\'' && value[len(value)-1] == '\'') ||
			(value[0] == '"' && value[len(value)-1] == '"') {
			return value[1 : len(value)-1]
		}
	}

	return value
}
