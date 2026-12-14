package dialect

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestQuoting(t *testing.T) {
	assert.Equal(t, `"a""b"`, Identifier(`a"b`))
	assert.Equal(t, "`a``b`", MySQLIdentifier("a`b"))
	assert.Equal(t, "'it''s'", Literal("it's"))
}
