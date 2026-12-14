package v1_test

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"matto.club/vetrina/db-slice/bundle/v1"
)

func TestBundleRoundTrip(t *testing.T) {
	dir := t.TempDir()

	manifest := v1.Manifest{
		SliceID:   "slice-1",
		CreatedAt: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC),
		Engine:    "postgres",
		Seed:      42,
		Tables: []v1.Table{
			{
				Name: "public.users",
				Role: "root",
				File: v1.FileName(0, "public.users"),
				Columns: []v1.Column{
					{Name: "id", Type: "bigint"},
					{Name: "email", Type: "text"},
				},
			},
			{
				Name:  "public.orders",
				Role:  "child",
				Depth: 1,
				File:  v1.FileName(1, "public.orders"),
				Columns: []v1.Column{
					{Name: "id", Type: "bigint"},
					{Name: "user_id", Type: "bigint", Nullable: true},
				},
			},
		},
	}

	writer, err := v1.Create(dir, manifest)
	require.NoError(t, err)

	users, err := writer.TableWriter(0)
	require.NoError(t, err)
	require.NoError(t, users.WriteLine([]byte(`{"email":"a@example.com","id":"1"}`)))
	rows, bytes, checksum, err := users.Close()
	require.NoError(t, err)
	require.NoError(t, writer.CompleteTable(0, rows, bytes, checksum))

	orders, err := writer.TableWriter(1)
	require.NoError(t, err)
	require.NoError(t, orders.WriteLine([]byte(`{"id":"10","user_id":null}`)))
	rows, bytes, checksum, err = orders.Close()
	require.NoError(t, err)
	require.NoError(t, writer.CompleteTable(1, rows, bytes, checksum))

	require.NoError(t, writer.Finish())

	b, err := v1.Open(dir)
	require.NoError(t, err)
	assert.Equal(t, v1.StatusComplete, b.Manifest.Status)
	require.Len(t, b.Manifest.Tables, 2)
	assert.Equal(t, int64(1), b.Manifest.Tables[0].Rows)

	stream, err := b.Rows(b.Manifest.Tables[0])
	require.NoError(t, err)

	row, err := stream.Next()
	require.NoError(t, err)
	assert.Equal(t, "1", *row["id"])
	assert.Equal(t, "a@example.com", *row["email"])

	_, err = stream.Next()
	require.ErrorIs(t, err, io.EOF)
	require.NoError(t, stream.Close())

	stream, err = b.Rows(b.Manifest.Tables[1])
	require.NoError(t, err)

	row, err = stream.Next()
	require.NoError(t, err)
	assert.Nil(t, row["user_id"])

	_, err = stream.Next()
	require.ErrorIs(t, err, io.EOF)
	require.NoError(t, stream.Close())
}

func TestCreateRefusesAnExistingBundle(t *testing.T) {
	dir := t.TempDir()

	_, err := v1.Create(dir, v1.Manifest{})
	require.NoError(t, err)

	_, err = v1.Create(dir, v1.Manifest{})
	require.ErrorIs(t, err, v1.ErrExists)
}

func TestOpenRefusesAnIncompleteBundle(t *testing.T) {
	dir := t.TempDir()

	_, err := v1.Create(dir, v1.Manifest{})
	require.NoError(t, err)

	_, err = v1.Open(dir)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "incomplete")
}

func TestOpenRefusesTamperedData(t *testing.T) {
	dir := t.TempDir()

	writer, err := v1.Create(dir, v1.Manifest{
		Tables: []v1.Table{{
			Name:    "public.users",
			File:    v1.FileName(0, "public.users"),
			Columns: []v1.Column{{Name: "id", Type: "bigint"}},
		}},
	})
	require.NoError(t, err)

	table, err := writer.TableWriter(0)
	require.NoError(t, err)
	require.NoError(t, table.WriteLine([]byte(`{"id":"1"}`)))
	rows, bytes, checksum, err := table.Close()
	require.NoError(t, err)
	require.NoError(t, writer.CompleteTable(0, rows, bytes, checksum))
	require.NoError(t, writer.Finish())

	path := filepath.Join(dir, v1.FileName(0, "public.users"))
	require.NoError(t, os.WriteFile(path, []byte(`{"id":"2"}`+"\n"), 0o644))

	b, err := v1.Open(dir)
	require.NoError(t, err)

	stream, err := b.Rows(b.Manifest.Tables[0])
	require.NoError(t, err)

	_, err = stream.Next()
	require.NoError(t, err)

	_, err = stream.Next()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "checksum mismatch")
}

func TestFileNameIsSafe(t *testing.T) {
	assert.Equal(t, "data/000-public.orders.ndjson", v1.FileName(0, "public.orders"))
	assert.Equal(t, "data/001-a_b_c.ndjson", v1.FileName(1, "a/b:c"))
}
