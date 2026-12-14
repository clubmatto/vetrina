package sqlite

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCheckExpressions(t *testing.T) {
	sql := `CREATE TABLE items (
		id INTEGER PRIMARY KEY,
		price INTEGER CHECK (price > 0),
		name TEXT CHECK (name <> 'CHECK (not this)'),
		CONSTRAINT many CHECK (quantity >= 0)
	)`

	assert.Equal(t, []string{"price > 0", "name <> 'CHECK (not this)'", "quantity >= 0"},
		checkExpressions(sql))
}

func TestTypeModifiers(t *testing.T) {
	precision, scale, maxLength := typeModifiers("DECIMAL(10,2)")
	assert.Equal(t, 10, precision)
	assert.Equal(t, 2, scale)
	assert.Equal(t, 0, maxLength)

	precision, scale, maxLength = typeModifiers("VARCHAR(20)")
	assert.Equal(t, 0, precision)
	assert.Equal(t, 0, scale)
	assert.Equal(t, 20, maxLength)
}

func TestBaseType(t *testing.T) {
	assert.Equal(t, "INTEGER", baseType("INTEGER"))
	assert.Equal(t, "DECIMAL", baseType("DECIMAL(10,2)"))
}
