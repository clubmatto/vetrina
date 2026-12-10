package integration_test

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// update rewrites the golden files instead of comparing them.
var update = flag.Bool("update", false, "update golden files")

// binaryName is the coverage build the Makefile prepares before these tests.
const binaryName = "bin/db-slice-with-cover"

var binaryPath string

func TestMain(m *testing.M) {
	if err := os.Chdir(".."); err != nil {
		fmt.Printf("could not change dir: %v\n", err)
		os.Exit(1)
	}

	abs, err := filepath.Abs(binaryName)
	if err != nil {
		fmt.Printf("could not get abs path for %s: %v\n", binaryName, err)
		os.Exit(1)
	}

	binaryPath = abs

	if _, err := os.Stat(binaryPath); err != nil {
		fmt.Printf("%s is missing; run make integration\n", binaryPath)
		os.Exit(1)
	}

	os.Exit(m.Run())
}

// runBinary runs db-slice and returns its combined output and exit code.
func runBinary(t *testing.T, args ...string) (string, int) {
	t.Helper()

	cmd := exec.Command(binaryPath, args...)
	cmd.Env = append(os.Environ(), "GOCOVERDIR=.coverdata")

	output, err := cmd.CombinedOutput()

	code := 0
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			require.NoErrorf(t, err, "running %v", args)
		}

		code = exitErr.ExitCode()
	}

	return string(output), code
}

// assertGolden compares got with a golden file, writing it when -update is set.
func assertGolden(t *testing.T, name, got string) {
	t.Helper()

	path := filepath.Join("integration", "testdata", name)

	expected, err := os.ReadFile(path)
	if *update || errors.Is(err, os.ErrNotExist) {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(got), 0o644))

		return
	}
	require.NoError(t, err)

	assert.Equal(t, string(expected), got)
}
