package transfer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"matto.club/vetrina/db-slice/bundle"
)

type stubLoadDriver struct{}

func (stubLoadDriver) Name() string        { return "postgres" }
func (stubLoadDriver) Transactional() bool { return true }
func (stubLoadDriver) CheckTargetFree(context.Context, Runner, bundle.Manifest) ([]string, error) {
	return nil, nil
}
func (stubLoadDriver) CreateSchemas(context.Context, Runner, bundle.Manifest) error  { return nil }
func (stubLoadDriver) CreateTable(context.Context, Runner, bundle.Table, bool) error { return nil }
func (stubLoadDriver) InsertColumns(bundle.Table, bool) []bundle.Column              { return nil }
func (stubLoadDriver) LoadValue(bundle.Column, any) (any, error)                     { return nil, nil }
func (stubLoadDriver) InsertRows(context.Context, Runner, bundle.Table, []bundle.Column, [][]any) error {
	return nil
}
func (stubLoadDriver) AddConstraints(context.Context, Runner, bundle.Manifest, bool, bool) error {
	return nil
}
func (stubLoadDriver) Finish(context.Context, Runner, bundle.Manifest, bool) error { return nil }

func TestLoadRefusesCrossEngineWithoutTheSeam(t *testing.T) {
	dir := t.TempDir()
	manifest := `{
		"format": 2,
		"slice_id": "test",
		"status": "complete",
		"source_engine": "mysql",
		"tables": [{
			"name": "t",
			"file": "data/000-t.parquet",
			"columns": [{"name":"id","canonical":"int","source_type":"bigint"}],
			"rows": 0,
			"bytes": 0,
			"digest": "x"
		}]
	}`
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "data"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o644))

	_, err := Load(context.Background(), nil, dir, stubLoadDriver{}, LoadOptions{})
	require.Error(t, err)

	var cross *CrossEngineError
	require.ErrorAs(t, err, &cross)
	require.Equal(t, "mysql", cross.Source)
	require.Equal(t, "postgres", cross.Target)
}
