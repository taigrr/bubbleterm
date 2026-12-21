package emulator

import (
	"fmt"
	"strings"
	"testing"
)

// Mode toggles are followed by explicit CUP where homing is needed: xterm homes
// the cursor when DECOM changes, but the upstream cvt emulator does not.
func TestPipeOriginMode(t *testing.T) {
	const (
		cols   = 10
		rows   = 5
		marker = "X"
		// margins sets the scrolling region to rows 2 through 4 (one-based).
		margins = "\x1b[2;4r"
	)
	tests := []struct {
		name        string
		output      string
		column, row int
	}{
		{"absolute addressing ignores margins by default", margins + "\x1b[1;3H", 2, 0},
		{"explicit home in origin mode uses top margin", margins + "\x1b[5;8H\x1b[?6h\x1b[H", 0, 1},
		{"CUP is relative to top margin", margins + "\x1b[?6h\x1b[2;3H", 2, 2},
		{"CUP clamps to bottom margin", margins + "\x1b[?6h\x1b[99;3H", 2, 3},
		{"cursor up clamps to top margin", margins + "\x1b[?6h\x1b[2;3H\x1b[99A", 2, 1},
		{"cursor down clamps to bottom margin", margins + "\x1b[?6h\x1b[2;3H\x1b[99B", 2, 3},
		{"explicit home after disabling mode uses screen origin", margins + "\x1b[?6h\x1b[2;3H\x1b[?6l\x1b[H", 0, 0},
		{"disabled mode restores absolute addressing", margins + "\x1b[?6h\x1b[?6l\x1b[5;3H", 2, 4},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			terminal, output := newPipeTestEmulator(t, cols, rows)
			// A visible marker verifies both cursor addressing and rendered output,
			// and waiting for it synchronizes with the asynchronous read loop.
			writePipeOutput(t, output, test.output+marker)
			wantRows := make([]string, rows)
			for row := range wantRows {
				wantRows[row] = strings.Repeat(" ", cols)
			}
			wantRows[test.row] = wantRows[test.row][:test.column] + marker + wantRows[test.row][test.column+len(marker):]

			var screenRows []string
			waitForEmulator(t, terminal, func() bool {
				screenRows = cellRowText(terminal.GetCells())
				return strings.Contains(strings.Join(screenRows, ""), marker)
			}, func() string { return fmt.Sprintf("rows = %q", screenRows) })

			for row := range wantRows {
				if screenRows[row] != wantRows[row] {
					t.Errorf("row %d = %q, want %q", row, screenRows[row], wantRows[row])
				}
			}
			wantCursor := Pos{X: test.column + len(marker), Y: test.row}
			if position, visible := terminal.Cursor(); position != wantCursor || !visible {
				t.Errorf("cursor = %v, visible=%v; want %v, visible=true", position, visible, wantCursor)
			}
		})
	}
}
