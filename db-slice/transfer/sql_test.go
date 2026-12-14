package transfer

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTableOptionsFromCreate(t *testing.T) {
	tests := []struct {
		name      string
		statement string
		want      string
	}{
		{
			name: "mysql options",
			statement: "CREATE TABLE `orders` (" +
				"`id` bigint NOT NULL, " +
				"`status` enum('new','paid') NOT NULL DEFAULT 'new', " +
				"PRIMARY KEY (`id`)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4",
			want: "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4",
		},
		{
			name: "clickhouse options",
			statement: "CREATE TABLE dbslice.orders (" +
				"`id` UInt64, " +
				"`name` String DEFAULT 'a, b', " +
				"`when` DateTime64(6, 'UTC')" +
				") ENGINE = MergeTree PARTITION BY toYYYYMM(`when`) ORDER BY id SETTINGS index_granularity = 8192",
			want: "ENGINE = MergeTree PARTITION BY toYYYYMM(`when`) ORDER BY id SETTINGS index_granularity = 8192",
		},
		{
			name:      "quoted opening parenthesis",
			statement: "CREATE TABLE `weird (name` (`id` Int64) ENGINE=Memory",
			want:      "ENGINE=Memory",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := TableOptionsFromCreate(test.statement)
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}

	_, err := TableOptionsFromCreate("CREATE TABLE orders")
	require.Error(t, err)
}
