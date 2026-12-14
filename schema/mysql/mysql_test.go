package mysql

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"matto.club/vetrina/schema"
)

func TestEnumValues(t *testing.T) {
	assert.Equal(t, []string{"a", "b", "it's"}, enumValues("enum('a','b','it''s')"))
	assert.Equal(t, []string{"a", "b"}, enumValues("set('a','b')"))
	assert.Equal(t, []string{"a", "b"}, enumValues("ENUM('a', 'b')"))
	assert.Nil(t, enumValues("varchar(20)"))
	assert.Nil(t, enumValues("enum('unterminated)"))
}

func TestRenderConstraint(t *testing.T) {
	assert.Equal(t, "PRIMARY KEY (`a`, `b`)", renderConstraint(schema.Constraint{
		Kind:    schema.ConstraintPrimary,
		Columns: []string{"a", "b"},
	}))
	assert.Equal(t, "UNIQUE KEY `u` (`a`)", renderConstraint(schema.Constraint{
		Kind:    schema.ConstraintUnique,
		Name:    "u",
		Columns: []string{"a"},
	}))
	assert.Equal(t,
		"CONSTRAINT `f` FOREIGN KEY (`user_id`) REFERENCES `public`.`users` (`id`) "+
			"ON DELETE CASCADE ON UPDATE NO ACTION",
		renderConstraint(schema.Constraint{
			Kind:          schema.ConstraintForeign,
			Name:          "f",
			Columns:       []string{"user_id"},
			ParentSchema:  "public",
			ParentTable:   "users",
			ParentColumns: []string{"id"},
			OnDelete:      "CASCADE",
			OnUpdate:      "NO ACTION",
		}))
}

func TestRenderDefault(t *testing.T) {
	tests := []struct {
		name       string
		columnType string
		value      string
		extra      string
		want       string
	}{
		{
			name:       "string literal",
			columnType: "varchar(20)",
			value:      "abc",
			want:       "'abc'",
		},
		{
			name:       "literal with quote and backslash",
			columnType: "varchar(20)",
			value:      `it's a \ path`,
			want:       `'it''s a \\ path'`,
		},
		{
			name:       "numeric literal",
			columnType: "int",
			value:      "7",
			want:       "'7'",
		},
		{
			name:       "generated expression",
			columnType: "varchar(36)",
			value:      "uuid()",
			extra:      "DEFAULT_GENERATED",
			want:       "(uuid())",
		},
		{
			name:       "current timestamp is not parenthesized",
			columnType: "datetime",
			value:      "CURRENT_TIMESTAMP",
			extra:      "DEFAULT_GENERATED",
			want:       "CURRENT_TIMESTAMP",
		},
		{
			name:       "current timestamp on an older server",
			columnType: "timestamp",
			value:      "CURRENT_TIMESTAMP",
			want:       "CURRENT_TIMESTAMP",
		},
		{
			name:       "bit literal",
			columnType: "bit(1)",
			value:      "b'0'",
			want:       "b'0'",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want,
				renderDefault(test.columnType, test.value, test.extra))
		})
	}
}
