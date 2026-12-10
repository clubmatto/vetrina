// Package output writes the command line's messages. It strips colour when the
// destination is not a terminal, so a piped run stays plain text.
package output

import (
	"fmt"
	"io"
	"os"
)

// Writer is where a command writes its results and its errors.
type Writer struct {
	stdout io.Writer
	stderr io.Writer
	tty    bool
}

// New builds a writer. tty says whether stdout is a terminal.
func New(stdout, stderr io.Writer, tty bool) *Writer {
	return &Writer{stdout: stdout, stderr: stderr, tty: tty}
}

// Init builds a writer over the process streams.
func Init(tty bool) *Writer {
	return New(os.Stdout, os.Stderr, tty)
}

// Printf writes to stdout.
func (w *Writer) Printf(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	if !w.tty {
		line = stripANSI(line)
	}

	fmt.Fprint(w.stdout, line)
}

// Println writes a line to stdout.
func (w *Writer) Println(args ...any) {
	line := fmt.Sprintln(args...)
	if !w.tty {
		line = stripANSI(line)
	}

	fmt.Fprint(w.stdout, line)
}

// Eprintf writes to stderr.
func (w *Writer) Eprintf(format string, args ...any) {
	s := fmt.Sprintf(format, args...)
	if !w.tty {
		s = stripANSI(s)
	}

	fmt.Fprint(w.stderr, s)
}

// IsTTY reports whether the writer is colour capable.
func (w *Writer) IsTTY() bool {
	return w.tty
}

// Stdout is the plain stdout stream, for flag sets and raw output.
func (w *Writer) Stdout() io.Writer {
	return w.stdout
}

// Stderr is the plain stderr stream, for flag sets and usage.
func (w *Writer) Stderr() io.Writer {
	return w.stderr
}

func stripANSI(s string) string {
	result := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\x1b' && i+1 < len(s) && s[i+1] == '[' {
			i += 2
			for i < len(s) && s[i] >= 0x20 && s[i] <= 0x3F {
				i++
			}
			if i < len(s) {
				i++
			}

			i--

			continue
		}
		result = append(result, s[i])
	}

	return string(result)
}
