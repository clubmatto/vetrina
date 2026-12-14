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
