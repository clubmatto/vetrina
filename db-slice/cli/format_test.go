package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHumanCount(t *testing.T) {
	tests := map[int64]string{
		0:       "0",
		999:     "999",
		1000:    "1,000",
		1200:    "1,200",
		12345:   "12,345",
		1234567: "1,234,567",
	}

	for value, want := range tests {
		assert.Equal(t, want, humanCount(value))
	}
}

func TestHumanBytes(t *testing.T) {
	tests := map[int64]string{
		0:       "0 B",
		1023:    "1023 B",
		1024:    "1.0 KB",
		1536:    "1.5 KB",
		1 << 20: "1.0 MB",
	}

	for value, want := range tests {
		assert.Equal(t, want, humanBytes(value))
	}
}

func TestHumanPlural(t *testing.T) {
	assert.Equal(t, "0 rows", humanPlural(0, "row"))
	assert.Equal(t, "1 row", humanPlural(1, "row"))
	assert.Equal(t, "1,200 rows", humanPlural(1200, "row"))
	assert.Equal(t, "1 table", humanPlural(1, "table"))
	assert.Equal(t, "5 tables", humanPlural(5, "table"))
}
