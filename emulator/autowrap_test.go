package emulator

import (
	"fmt"
	"reflect"
	"testing"
)

func TestPipeAutoWrap(t *testing.T) {
	const (
		cols = 5
		rows = 2
	)
	for _, test := range []struct {
		name   string
		output string
		rows   []string
		cursor Pos
	}{
		{
			name:   "right margin delays wrap until next character",
			output: "ABCDE",
			rows:   []string{"ABCDE", "     "},
			cursor: Pos{X: 4, Y: 0},
		},
		{
			name:   "next character wraps to following row",
			output: "ABCDEF",
			rows:   []string{"ABCDE", "F    "},
			cursor: Pos{X: 1, Y: 1},
		},
		{
			name:   "disabled wrap overwrites rightmost cell",
			output: "\x1b[?7lABCDEFG",
			rows:   []string{"ABCDG", "     "},
			cursor: Pos{X: 4, Y: 0},
		},
		{
			name:   "reenabled wrap advances again",
			output: "\x1b[?7lABCDEFG\x1b[?7hHI",
			rows:   []string{"ABCDH", "I    "},
			cursor: Pos{X: 1, Y: 1},
		},
		{
			name:   "wrapping at bottom scrolls screen",
			output: "ABCDEFGHIJK",
			rows:   []string{"FGHIJ", "K    "},
			cursor: Pos{X: 1, Y: 1},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			terminal, output := newPipeTestEmulator(t, cols, rows)
			writePipeOutput(t, output, test.output)

			// Both cursor and cells must reflect the final byte, not an
			// intermediate state from the asynchronous output reader.
			var screenRows []string
			var cursor Pos
			waitForEmulator(t, terminal, func() bool {
				screenRows = cellRowText(terminal.GetCells())
				cursor, _ = terminal.Cursor()
				return reflect.DeepEqual(screenRows, test.rows) && cursor == test.cursor
			}, func() string {
				return fmt.Sprintf("rows = %q, cursor = %+v; want %q, %+v", screenRows, cursor, test.rows, test.cursor)
			})
		})
	}
}
