package emulator

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestEmulatorTabStops(t *testing.T) {
	tests := []struct {
		name   string
		output string
		column int
	}{
		{"default horizontal tab", "A\t", 8},
		{"forward two stops", "\x1b[2I", 16},
		{"backward two stops", "\x1b[1;25H\x1b[2Z", 8},
		{"backward clamps at first column", "\x1b[9Z", 0},
		{"forward clamps at last column", "\x1b[9I", 31},
		{"custom stop", "\x1b[3g\x1b[1;6H\x1bH\r\t", 5},
		{"clear current stop", "\x1b[1;9H\x1b[g\r\t", 16},
		{"clear all stops", "\x1b[3g\t", 31},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			outputReader, outputWriter := io.Pipe()
			t.Cleanup(func() { _ = outputReader.Close(); _ = outputWriter.Close() })
			inputWriter := &captureWriteCloser{writes: make(chan []byte, 1)}
			terminal, err := NewFromPipes(32, 2, outputReader, inputWriter)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = terminal.Close() })

			// Move to the second row before writing a marker so even a last-column
			// tab is distinguishable from autowrap. The marker also synchronizes
			// assertions with the asynchronous output reader without fixed sleeps.
			if _, err := io.WriteString(outputWriter, test.output+"\x1b[2d!"); err != nil {
				t.Fatal(err)
			}
			deadline := time.NewTimer(2 * time.Second)
			defer deadline.Stop()
			for {
				frame := terminal.GetScreen()
				if strings.Contains(ansi.Strip(frame.Rows[1]), "!") {
					want := strings.Repeat(" ", test.column) + "!" + strings.Repeat(" ", 31-test.column)
					if got := ansi.Strip(frame.Rows[1]); got != want {
						t.Fatalf("row = %q, want %q", got, want)
					}
					position, _ := terminal.Cursor()
					wantColumn := min(test.column+1, 31)
					if position.X != wantColumn || position.Y != 1 {
						t.Fatalf("cursor = %+v, want (%d, 1)", position, wantColumn)
					}
					break
				}
				select {
				case <-terminal.NotifyChanged():
				case <-deadline.C:
					t.Fatal("timed out waiting for tab-stop output")
				}
			}
		})
	}
}
