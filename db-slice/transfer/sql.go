package transfer

import (
	"fmt"
	"strings"
)

// TableOptionsFromCreate returns the table options that follow the column list
// of a CREATE TABLE statement. MySQL puts its engine, charset, and collation
// there; ClickHouse puts the engine, partition, order, and settings there.
//
//nolint:gocognit,cyclop,funlen // The scanner tracks quotes, escapes, and parentheses.
func TableOptionsFromCreate(statement string) (string, error) {
	open := -1
	var quote byte
	for i := 0; i < len(statement); i++ {
		c := statement[i]
		if quote != 0 {
			if c == '\\' && quote != '`' && i+1 < len(statement) {
				i++

				continue
			}
			if c == quote {
				if i+1 < len(statement) && statement[i+1] == quote {
					i++

					continue
				}
				quote = 0
			}

			continue
		}
		switch c {
		case '\'', '"', '`':
			quote = c
		case '(':
			open = i
			i = len(statement)
		}
	}
	if open < 0 {
		return "", fmt.Errorf("create statement has no column list")
	}

	depth := 0
	quote = 0
	for i := open; i < len(statement); i++ {
		c := statement[i]
		if quote != 0 {
			if c == '\\' && quote != '`' && i+1 < len(statement) {
				i++

				continue
			}
			if c == quote {
				if i+1 < len(statement) && statement[i+1] == quote {
					i++

					continue
				}
				quote = 0
			}

			continue
		}
		switch c {
		case '\'', '"', '`':
			quote = c
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return strings.TrimSpace(statement[i+1:]), nil
			}
		}
	}

	return "", fmt.Errorf("create statement has no closing column list")
}
