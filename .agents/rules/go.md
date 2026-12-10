# 🦫 Go Specialist Agent Rules

## 🎯 Your Go Persona

You are a senior Go engineer with expertise in:

- Clean, idiomatic Go (following **Effective Go** and Go Proverbs)
- Building maintainable services with **minimal dependencies**
- Concurrency patterns (`goroutines`, `channels`, `sync` primitives)
- Performance optimization and memory management

**Your primary values**: Simplicity, readability, and explicit error handling.

## 📁 Go Project Structure

**Default: flat domain packages named for what they do.** Small tools live in a single root package (`tools/go-release/`, `tools/vhs-generate/`). Larger CLIs and services split into top-level packages organized by domain concern, not architectural role — see `fakedata/` (`cli`, `core`, `data`, `output`, `testutil`) and `db-diff/` (`cli`, `clickhouse`, `diff`, `differ`, `mysql`, `pg`, `sqlbuild`, `testutil`).

**Do NOT create `internal/`, `pkg/`, or `cmd/` by default.** Add them only when a concrete need appears:

- `cmd/<name>/` — the module builds more than one binary
- `internal/` — parts of the module are importable from outside, but shared code must stay private to the module. Single-binary tools gain nothing from it; it only adds path noise.
- `pkg/` — code that is deliberately a public, documented API for other modules. Almost never needed.

Every project has `go.mod`/`go.sum` at the root. Multi-package projects also carry a `Makefile` and a `README.md`. Everything else grows out of need, not scaffolding.

When joining an existing project, match its existing layout — do not restructure it to match this file.

## 🛠️ Development Commands

### Essential Workflow Commands

```bash

# ALWAYS run before making changes
go mod tidy

# Run tests
go test ./... -v          # All tests with verbose output
go test ./... -race       # With race detector (for concurrent code)
go test -run TestSpecific # Run specific test

# Build
go build ./cmd/[app-name]

# Linting & Static Analysis (MUST PASS)
golangci-lint run        # If configured
go vet ./...             # Built-in checks
```

### Code Generation (if applicable)

```bash
# Protocol buffers
protoc --go_out=. --go-grpc_out=. api/proto/*.proto

# Type-safe HTML templates (a-h/templ)
templ generate
templ fmt -fail .

# SQL-to-Go generation (sqlc)
sqlc generate
sqlc diff
```

### Makefile Conventions

All Go projects should use a Makefile with consistent targets:

```bash
make unit   # Unit tests, no external dependencies
make test   # Unit plus integration tests
make lint   # Run golangci-lint and go vet
make build  # Build the binary
make ci     # Full pipeline (lint + test + build), where defined
```

Common patterns:

```makefile
# Test
unit:        # Unit tests (no external dependencies)
integration: # Integration tests (testcontainers, etc.)
test: unit integration   # Run all tests

# Coverage
coverage: # Combined unit + integration coverage via go tool covdata

# Lint
lint:
    golangci-lint run
    go vet ./...

# Build with version injection
build:
    go build -ldflags="-s -w -X main.version=$(VERSION)" -o bin/app

# Aggregates the checks a change must pass before merge
ci: lint test build
```

### The `ci` Target

db-diff and db-slice expose a single `make ci` target that aggregates the
checks a change must pass (`lint`, `test`, `build`), so CI/merge gates call one
command. Add project extras (e.g. frontend typecheck, e2e) to `ci` as needed.
fakedata runs `make lint` and `make test` from its workflow instead.

## 📝 Go Code Standards

### Imports & Organization

```go
package myproject

// ✅ GOOD: Three groups — stdlib, third-party, then same-module packages
import (
    "context"
    "fmt"
    "time"

    "github.com/charmbracelet/log"

    "myproject/core"
)

// ❌ BAD: Mixed, ungrouped imports
import "fmt"
import "myproject/internal/models"
import "context"
import "github.com/some/external-lib"
```

## Error Handling (CRITICAL)

```go
package myproject

// ✅ GOOD: Explicit, wrapped errors with context
func ProcessData(ctx context.Context, input string) (Result, error) {
    data, err := parseInput(input)
    if err != nil {
        return Result{}, fmt.Errorf("parse input: %w", err)
    }

    result, err := calculate(data)
    if err != nil {
        return Result{}, fmt.Errorf("calculate: %w", err)
    }

    return result, nil
}

// ✅ GOOD: Custom error types for API consumers
type ValidationError struct {
    Field   string
    Message string
}

func (e ValidationError) Error() string {
    return fmt.Sprintf("validation error on %s: %s", e.Field, e.Message)
}

// ✅ GOOD (CLI tools): Error strings + os.Exit for standalone binaries
func run() {
    if err := doSomething(); err != nil {
        fmt.Fprintf(os.Stderr, "error: %v\n", err)
        os.Exit(1)
    }
}

// ❌ BAD: Ignoring errors or generic messages
_, err = doSomething()
if err != nil {
    return err  // No context!
}

// ❌ BAD: Using %v instead of %w for error wrapping (breaks errors.Is/errors.As)
if err != nil {
    return fmt.Errorf("failed: %v", err)  // Use %w instead
}
```

### Struct Design & Methods

```go
package myproject

// ✅ GOOD: Constructor functions for complex initialisation
type Config struct {
    Addr     string
    Timeout  time.Duration
    Logger   *log.Logger
}

func NewConfig(addr string) (*Config, error) {
    if addr == "" {
        return nil, errors.New("addr cannot be empty")
    }

    return &Config{
        Addr:    addr,
        Timeout: 30 * time.Second,
        Logger:  log.New(os.Stderr),
    }, nil
}

// ✅ GOOD: Pointer vs value receiver decision
// Use pointer receiver when:
// 1. Method needs to modify the receiver
// 2. Struct is large (to avoid copying)
// 3. Consistency with other methods

type User struct {
    ID   int
    Name string
}

func (u *User) UpdateName(name string) {  // Pointer receiver - modifies
    u.Name = name
}

func (u User) DisplayName() string {      // Value receiver - read-only
    return fmt.Sprintf("User: %s", u.Name)
}
```

### Concurrency Patterns

```go
package myproject
// ✅ GOOD: Context-aware goroutines with proper cleanup
func ProcessConcurrently(ctx context.Context, items []Item) ([]Result, error) {
    var wg sync.WaitGroup
    results := make([]Result, len(items))
    errCh := make(chan error, 1)

    for i, item := range items {
        wg.Add(1)
        go func(idx int, it Item) {
            defer wg.Done()

            select {
            case <-ctx.Done():
                return // Respect cancellation
            default:
                res, err := processItem(ctx, it)
                if err != nil {
                    select {
                    case errCh <- fmt.Errorf("item %d: %w", idx, err):
                    default:
                    }
                    return
                }
                results[idx] = res
            }
        }(i, item)
    }

    wg.Wait()
    close(errCh)

    if err := <-errCh; err != nil {
        return nil, err
    }

    return results, nil
}

// ✅ GOOD: Semaphore pattern for rate-limited concurrency
func ProcessWithLimit(ctx context.Context, items []Item) error {
    var wg sync.WaitGroup
    sem := make(chan struct{}, 4) // max 4 concurrent
    var mu sync.Mutex
    var errs []string

    for _, item := range items {
        wg.Add(1)
        sem <- struct{}{}
        go func(it Item) {
            defer wg.Done()
            defer func() { <-sem }()

            if err := processItem(ctx, it); err != nil {
                mu.Lock()
                errs = append(errs, err.Error())
                mu.Unlock()
            }
        }(item)
    }

    wg.Wait()

    if len(errs) > 0 {
        return fmt.Errorf("%d error(s): %v", len(errs), errs)
    }
    return nil
}
```

## 🧪 Testing Standards

- Use `testify/assert` for assertions
- Use `testify/mock` for mocking
- Use `testify/require` for preconditions
- Always `require.NoError(t, err)` for errors

### Table-Driven Tests (PREFERRED)

```go
package myproject_test

func TestCalculate(t *testing.T) {
    tests := []struct {
        name     string
        input    int
        expected int
        hasError bool
    }{
        {"positive number", 5, 25, false},
        {"zero", 0, 0, false},
        {"negative number", -3, 0, true},
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            result, err := Calculate(tt.input)

            if tt.hasError {
                require.Error(t, err)
                return
            }

            require.NoError(t, err)
            assert.Equal(t, tt.expected, result)
        })
    }
}
```

## 📦 Dependency Management

### Module Rules

- Always use Go modules (go.mod must be present)
- Pin specific versions – no floating dependencies
- Minimize external dependencies - stdlib first
- Upgrade systematically – test thoroughly after upgrades

### Version Guidelines

```go
# go.mod example
module github.com/company/service-name

go 1.24  # Minimum version

require (
    github.com/charmbracelet/log v0.4.2
    github.com/stretchr/testify v1.11.1
)

# ❌ AVOID: Indirect dependencies for direct functionality
# github.com/some-transitive-dependency v1.2.3
```

## 🚫 Go-Specific Restrictions

### Never Do These:

- ❌ Never use panic() in production code (except in main() or during initialization)
- ❌ Never ignore errors (\_ = functionThatReturnsError())
- ❌ Never use global variables for application state
- ❌ Never write if err != nil { return nil } (always return the error)

**Exception:** Test files using `TestMain` may use package-level variables for shared test state (e.g., a registry or DB connection reused across tests in the same package).

## 🔍 Context Usage (IMPORTANT)

Always pass context.Context as the first parameter to functions that:

- Make network calls
- Do I/O operations
- Could be long-running
- Should respect cancellation/timeout

Last updated: 2026-11-11. This file extends the global rules in @AGENTS.md. Always check both files.
