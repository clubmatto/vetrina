package clickhouse

import (
	"strings"

	"matto.club/vetrina/db-slice/transfer"
)

// qualifiedParts is the database and table split of a catalog key.
const qualifiedParts = 2

func quoteIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func quoteTable(name string) string {
	parts := strings.SplitN(name, ".", qualifiedParts)
	if len(parts) == 1 {
		return quoteIdentifier(parts[0])
	}

	return quoteIdentifier(parts[0]) + "." + quoteIdentifier(parts[1])
}

func quotedList(names []string) string {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = quoteIdentifier(name)
	}

	return strings.Join(quoted, ", ")
}

func tableOptions(create string) (string, error) {
	return transfer.TableOptionsFromCreate(create)
}
