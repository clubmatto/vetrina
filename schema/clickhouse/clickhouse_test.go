package clickhouse

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"matto.club/vetrina/schema"
)

func TestEnumValues(t *testing.T) {
	assert.Equal(t, []string{"a", "b"}, enumValues("Enum8('a' = 1, 'b' = 2)"))
	assert.Equal(t, []string{"a", "b"}, enumValues("Enum16('a'=1,'b'=2)"))
	assert.Equal(t, []string{"a"}, enumValues("Nullable(Enum8('a' = 1))"))
	assert.Nil(t, enumValues("String"))
}

func TestTypeShape(t *testing.T) {
	assert.True(t, isNullable("Nullable(String)"))
	assert.True(t, isNullable("LowCardinality(Nullable(String))"))
	assert.False(t, isNullable("String"))

	assert.True(t, isArray("Array(String)"))
	assert.True(t, isArray("Nullable(Array(String))"))
	assert.False(t, isArray("String"))
}

func TestDefaultMode(t *testing.T) {
	mode, defaultValue, generated := defaultMode("DEFAULT", "now()")
	assert.Equal(t, schema.GenerationNone, mode)
	assert.Equal(t, "now()", defaultValue)
	assert.Empty(t, generated)

	mode, defaultValue, generated = defaultMode("MATERIALIZED", "a + 1")
	assert.Equal(t, schema.GenerationStored, mode)
	assert.Empty(t, defaultValue)
	assert.Equal(t, "a + 1", generated)

	mode, _, generated = defaultMode("ALIAS", "a + 1")
	assert.Equal(t, schema.GenerationVirtual, mode)
	assert.Equal(t, "a + 1", generated)
}

func TestSplitKey(t *testing.T) {
	assert.Equal(t, []string{"tenant_id", "id"}, splitKey("(tenant_id, id)"))
	assert.Nil(t, splitKey(""))
}
