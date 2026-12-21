package emulator

import (
	"io"
	"strings"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
)

// pipeTestTimeout bounds how long pipe-driven tests wait for the asynchronous
// read loop to apply child output.
const pipeTestTimeout = 2 * time.Second

// newPipeTestEmulator returns an emulator fed by the returned pipe writer, so
// tests can stream child output incrementally. Both are closed on cleanup.
func newPipeTestEmulator(t *testing.T, cols, rows int) (*Emulator, *io.PipeWriter) {
	t.Helper()
	outputReader, outputWriter := io.Pipe()
	terminal, err := NewFromPipes(cols, rows, outputReader, &testWriter{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = outputWriter.Close()
		_ = terminal.Close()
		_ = outputReader.Close()
	})
	return terminal, outputWriter
}

// writePipeOutput writes child output to the emulator's pipe.
func writePipeOutput(t *testing.T, output io.Writer, data string) {
	t.Helper()
	if _, err := io.WriteString(output, data); err != nil {
		t.Fatal(err)
	}
}

// waitForEmulator blocks until ready reports true, re-checking after every
// change notification instead of sleeping. describe explains the last observed
// state when the wait times out.
func waitForEmulator(t *testing.T, terminal *Emulator, ready func() bool, describe func() string) {
	t.Helper()
	deadline := time.NewTimer(pipeTestTimeout)
	defer deadline.Stop()
	for !ready() {
		select {
		case <-terminal.NotifyChanged():
		case <-deadline.C:
			t.Fatalf("timed out waiting for emulator: %s", describe())
		}
	}
}

// cellRowText renders each row of copied cells as plain text, using a space
// for empty cells so column positions are preserved.
func cellRowText(cells [][]uv.Cell) []string {
	rows := make([]string, len(cells))
	for rowIndex, row := range cells {
		var text strings.Builder
		for _, cell := range row {
			if cell.Content == "" {
				text.WriteByte(' ')
			} else {
				text.WriteString(cell.Content)
			}
		}
		rows[rowIndex] = text.String()
	}
	return rows
}
