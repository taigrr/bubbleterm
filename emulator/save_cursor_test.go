package emulator

import (
	"fmt"
	"testing"
)

func TestPipeSaveRestoreCursor(t *testing.T) {
	const (
		cols = 12
		rows = 4
	)
	for _, sequence := range []struct {
		name    string
		save    string
		restore string
	}{
		{name: "DEC", save: "\x1b7", restore: "\x1b8"},
		{name: "private_mode", save: "\x1b[?1048h", restore: "\x1b[?1048l"},
	} {
		t.Run(sequence.name, func(t *testing.T) {
			terminal, output := newPipeTestEmulator(t, cols, rows)

			// Each marker confirms that the read loop processed the preceding control
			// sequence, rather than relying on a delay after the pipe write returns.
			writeAndWait := func(data string, column, row int, content string) {
				t.Helper()
				writePipeOutput(t, output, data)
				var got string
				waitForEmulator(t, terminal, func() bool {
					got = terminal.GetCells()[row][column].Content
					return got == content
				}, func() string {
					return fmt.Sprintf("cell (%d,%d) = %q, want %q", column, row, got, content)
				})
			}

			// Save after A at row 2, column 5, then move elsewhere and print B.
			writeAndWait("\x1b[2;4HA"+sequence.save+"\x1b[4;9HB", 8, 3, "B")
			// Restoring must put C next to A, without erasing either existing marker.
			writeAndWait(sequence.restore+"C", 4, 1, "C")
			cells := terminal.GetCells()
			if cell := cells[1][3]; cell.Content != "A" {
				t.Fatalf("saved row was altered: %v", cell)
			}
			if cell := cells[3][8]; cell.Content != "B" {
				t.Fatalf("temporary row was altered: %v", cell)
			}
			if position, _ := terminal.Cursor(); position != (Pos{X: 5, Y: 1}) {
				t.Fatalf("cursor = %v, want (5,1)", position)
			}

			// Restoring again uses the original saved position, not the position
			// reached after C. This also verifies that restore does not consume it.
			writeAndWait("\x1b[3;1H"+sequence.restore+"D", 4, 1, "D")
		})
	}
}
