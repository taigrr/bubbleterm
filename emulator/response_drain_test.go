package emulator

import (
	"errors"
	"io"
	"strings"
	"testing"
)

var errStdinClosed = errors.New("stdin closed")

// failingWriter mimics a child that has closed its stdin.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errStdinClosed }
func (failingWriter) Close() error              { return nil }

// TestResponseLoopDrainsAfterWriteFailure sends several terminal queries after
// the child's stdin has failed. responseLoop must keep draining replies, or the
// second query blocks vt.Write under e.mu and the trailing text never renders.
func TestResponseLoopDrainsAfterWriteFailure(t *testing.T) {
	outputReader, outputWriter := io.Pipe()
	terminal, err := NewFromPipes(20, 5, outputReader, failingWriter{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = outputWriter.Close()
		_ = terminal.Close()
		_ = outputReader.Close()
	})

	const marker = "ALIVE"
	go func() {
		_, _ = io.WriteString(outputWriter, strings.Repeat("\x1b[c\x1b[6n", 4)+marker)
	}()

	waitForEmulator(t, terminal, func() bool {
		return strings.Contains(strings.Join(terminal.GetScreen().Rows, ""), marker)
	}, func() string {
		return strings.Join(terminal.GetScreen().Rows, "|")
	})
}
