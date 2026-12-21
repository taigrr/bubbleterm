package emulator

import (
	"fmt"
	"strings"
	"testing"
)

func TestEmulatorTabStops(t *testing.T) {
	const (
		cols       = 32
		rows       = 2
		lastColumn = cols - 1
	)
	tests := []struct {
		name   string
		output string
		column int
	}{
		{"default horizontal tab", "A\t", 8},
		{"forward two stops", "\x1b[2I", 16},
		{"backward two stops", "\x1b[1;25H\x1b[2Z", 8},
		{"backward clamps at first column", "\x1b[9Z", 0},
		{"forward clamps at last column", "\x1b[9I", lastColumn},
		{"custom stop", "\x1b[3g\x1b[1;6H\x1bH\r\t", 5},
		{"clear current stop", "\x1b[1;9H\x1b[g\r\t", 16},
		{"clear all stops", "\x1b[3g\t", lastColumn},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			terminal, output := newPipeTestEmulator(t, cols, rows)

			// VPA moves to the second row while keeping the column, so the marker
			// shows where the tab landed; a last-column tab stays distinguishable
			// from autowrap. The marker also synchronizes with the read loop.
			writePipeOutput(t, output, test.output+"\x1b[2d!")
			var markerRow string
			waitForEmulator(t, terminal, func() bool {
				markerRow = cellRowText(terminal.GetCells())[1]
				return strings.Contains(markerRow, "!")
			}, func() string { return fmt.Sprintf("row 1 = %q", markerRow) })

			want := strings.Repeat(" ", test.column) + "!" + strings.Repeat(" ", lastColumn-test.column)
			if markerRow != want {
				t.Fatalf("row = %q, want %q", markerRow, want)
			}
			position, _ := terminal.Cursor()
			wantColumn := min(test.column+1, lastColumn)
			if position.X != wantColumn || position.Y != 1 {
				t.Fatalf("cursor = %+v, want (%d, 1)", position, wantColumn)
			}
		})
	}
}
