package closure_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"matto.club/vetrina/db-slice/closure"
	"matto.club/vetrina/db-slice/slice"
	"matto.club/vetrina/schema"
)

func table(name string, columns ...string) schema.Table {
	cols := make([]schema.Column, len(columns))
	for i, column := range columns {
		cols[i] = schema.Column{Name: column}
	}

	schemaName, tableName := splitTable(name)

	return schema.Table{Schema: schemaName, Name: tableName, Columns: cols}
}

func foreignKey(child string, childColumns []string, parent string, parentColumns []string) schema.ForeignKey {
	childSchema, childTable := splitTable(child)
	parentSchema, parentTable := splitTable(parent)

	return schema.ForeignKey{
		ChildSchema:   childSchema,
		ChildTable:    childTable,
		ChildColumns:  childColumns,
		ParentSchema:  parentSchema,
		ParentTable:   parentTable,
		ParentColumns: parentColumns,
	}
}

func splitTable(name string) (string, string) {
	schemaName, tableName, ok := strings.Cut(name, ".")
	if !ok {
		return "", name
	}

	return schemaName, tableName
}

// shop is the fixture every test reads: a parent chain, a child chain, a
// self-reference, and a two table cycle.
func shop(t *testing.T) *schema.Catalog {
	t.Helper()

	tables := []schema.Table{
		table("users", "id", "email"),
		table("orders", "id", "user_id", "status"),
		table("order_items", "id", "order_id", "product_id", "quantity"),
		table("order_item_notes", "id", "order_item_id", "note"),
		table("products", "id", "name"),
		table("plans", "id", "name"),
		table("employees", "id", "manager_id", "department_id"),
		table("departments", "id", "name"),
		table("a", "id", "b_id"),
		table("b", "id", "a_id"),
	}

	keys := []schema.ForeignKey{
		foreignKey("orders", []string{"user_id"}, "users", []string{"id"}),
		foreignKey("order_items", []string{"order_id"}, "orders", []string{"id"}),
		foreignKey("order_items", []string{"product_id"}, "products", []string{"id"}),
		foreignKey("order_item_notes", []string{"order_item_id"}, "order_items", []string{"id"}),
		foreignKey("employees", []string{"manager_id"}, "employees", []string{"id"}),
		foreignKey("employees", []string{"department_id"}, "departments", []string{"id"}),
		foreignKey("a", []string{"b_id"}, "b", []string{"id"}),
		foreignKey("b", []string{"a_id"}, "a", []string{"id"}),
	}

	c, err := schema.New(schema.Postgres, tables, keys)
	require.NoError(t, err)

	return c
}

func spec(roots ...string) slice.Spec {
	tables := make([]slice.Root, len(roots))
	for i, root := range roots {
		tables[i] = slice.Root{Table: root}
	}

	return slice.Spec{Roots: tables, Parents: true, Sample: 100}
}

func TestBuildIncludesParents(t *testing.T) {
	plan, err := closure.Build(spec("orders"), shop(t))
	require.NoError(t, err)

	assert.Equal(t, []closure.Table{
		{Name: "users", Role: closure.RoleParent},
		{Name: "orders", Role: closure.RoleRoot},
	}, plan.Tables)
	assert.Empty(t, plan.Cycles)
}

func TestBuildFollowsChildrenToDepth(t *testing.T) {
	withDepth := func(depth int) slice.Spec {
		s := spec("orders")
		s.Children = depth

		return s
	}

	t.Run("one level", func(t *testing.T) {
		plan, err := closure.Build(withDepth(1), shop(t))
		require.NoError(t, err)

		assert.Equal(t, []closure.Table{
			{Name: "products", Role: closure.RoleParent},
			{Name: "users", Role: closure.RoleParent},
			{Name: "orders", Role: closure.RoleRoot},
			{Name: "order_items", Role: closure.RoleChild, Depth: 1},
		}, plan.Tables)
	})

	t.Run("two levels", func(t *testing.T) {
		plan, err := closure.Build(withDepth(2), shop(t))
		require.NoError(t, err)

		assert.Equal(t, []closure.Table{
			{Name: "products", Role: closure.RoleParent},
			{Name: "users", Role: closure.RoleParent},
			{Name: "orders", Role: closure.RoleRoot},
			{Name: "order_items", Role: closure.RoleChild, Depth: 1},
			{Name: "order_item_notes", Role: closure.RoleChild, Depth: 2},
		}, plan.Tables)
	})
}

func TestBuildCopiesReferenceTablesWhole(t *testing.T) {
	s := spec("orders")
	s.ReferenceTables = []string{"plans"}

	plan, err := closure.Build(s, shop(t))
	require.NoError(t, err)

	assert.Equal(t, []closure.Table{
		{Name: "plans", Role: closure.RoleReference},
		{Name: "users", Role: closure.RoleParent},
		{Name: "orders", Role: closure.RoleRoot},
	}, plan.Tables)
}

func TestBuildSkipsAnExcludedChild(t *testing.T) {
	s := spec("orders")
	s.Children = 1
	s.ExcludeTables = []string{"order_items"}

	plan, err := closure.Build(s, shop(t))
	require.NoError(t, err)

	assert.Equal(t, []closure.Table{
		{Name: "users", Role: closure.RoleParent},
		{Name: "orders", Role: closure.RoleRoot},
	}, plan.Tables)
}

func TestBuildRefusesAnExcludedParent(t *testing.T) {
	s := spec("orders")
	s.ExcludeTables = []string{"users"}

	_, err := closure.Build(s, shop(t))

	require.Error(t, err)
	assert.ErrorContains(t, err, `table "users" is needed as a parent of "orders" but is excluded`)
}

func TestBuildReportsASelfReferenceAsACycle(t *testing.T) {
	plan, err := closure.Build(spec("employees"), shop(t))
	require.NoError(t, err)

	assert.Equal(t, []closure.Table{
		{Name: "departments", Role: closure.RoleParent},
		{Name: "employees", Role: closure.RoleRoot},
	}, plan.Tables)
	assert.Equal(t, [][]string{{"employees"}}, plan.Cycles)
}

func TestBuildReportsATwoTableCycle(t *testing.T) {
	plan, err := closure.Build(spec("a"), shop(t))
	require.NoError(t, err)

	assert.Equal(t, []closure.Table{
		{Name: "a", Role: closure.RoleRoot},
		{Name: "b", Role: closure.RoleParent},
	}, plan.Tables)
	assert.Equal(t, [][]string{{"a", "b"}}, plan.Cycles)
}

func TestBuildKeepsARootThatIsAlsoAChild(t *testing.T) {
	plan, err := closure.Build(spec("orders", "order_items"), shop(t))
	require.NoError(t, err)

	assert.Equal(t, []closure.Table{
		{Name: "products", Role: closure.RoleParent},
		{Name: "users", Role: closure.RoleParent},
		{Name: "orders", Role: closure.RoleRoot},
		{Name: "order_items", Role: closure.RoleRoot},
	}, plan.Tables)
}

func TestBuildRejectsAnUnknownRoot(t *testing.T) {
	_, err := closure.Build(spec("nope"), shop(t))

	require.Error(t, err)
	assert.ErrorContains(t, err, `table "nope" is not in the source`)
}

func TestBuildRequiresAReferenceParentToBeAReference(t *testing.T) {
	s := spec("orders")
	s.ReferenceTables = []string{"order_items"}

	_, err := closure.Build(s, shop(t))

	require.Error(t, err)
	assert.ErrorContains(t, err, `reference table "order_items" references "orders"`)
}

func TestBuildRejectsTwoSpellingsOfOneRoot(t *testing.T) {
	c, err := schema.New(schema.Postgres, []schema.Table{table("public.users", "id")}, nil)
	require.NoError(t, err)

	_, err = closure.Build(spec("users", "public.users"), c)

	require.Error(t, err)
	assert.ErrorContains(t, err, `table "public.users" is a root more than once`)
}
