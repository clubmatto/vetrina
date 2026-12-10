// Command db-slice moves part of a database into another database.
package main

import (
	"os"
	"runtime/debug"
	"strings"

	"matto.club/vetrina/db-slice/cli"
	"matto.club/vetrina/db-slice/output"
)

// devVersion is what a build reports when nothing told it otherwise.
const devVersion = "dev"

// version is stamped at build time with -ldflags.
var version = devVersion

func main() {
	out := output.Init(isTTY(os.Stdout))

	os.Exit(cli.RunFromArgs(currentVersion(), out))
}

// isTTY reports whether the process writes to a terminal, so progress lines
// keep their colour only where someone can see it.
func isTTY(f *os.File) bool {
	stat, err := f.Stat()
	if err != nil {
		return false
	}

	return (stat.Mode() & os.ModeCharDevice) != 0
}

// currentVersion reports the version this build was stamped with, falling back
// to the module version the toolchain recorded.
//
// The fallback exists because `go install matto.club/vetrina/db-slice@latest`
// cannot pass -ldflags, so without it that binary claims to be "dev" and
// support cannot tell one build from another.
func currentVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return version
	}

	return resolveVersion(version, info.Main.Version)
}

// resolveVersion keeps the stamped version when there is one, and otherwise
// uses the module version. A build from a checkout reports "(devel)" there, so
// the stamped value stands rather than replacing one non-version with another.
func resolveVersion(stamped, module string) string {
	if stamped != devVersion {
		return stamped
	}
	if module == "" || module == "(devel)" {
		return stamped
	}

	return strings.TrimPrefix(module, "v")
}
