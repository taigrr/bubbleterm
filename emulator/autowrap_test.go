package emulator

import (
	"strings"
	"testing"
	"time"
)

func TestPipeAutoWrap(t *testing.T) {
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
			emulator, err := NewFromPipes(5, 2, strings.NewReader(test.output), &testWriter{})
			if err != nil {
				t.Fatalf("NewFromPipes: %v", err)
			}
			defer emulator.Close()

			// Both cursor and cells must reflect the final byte, not an
			// intermediate state from the asynchronous output reader.
			deadline := time.Now().Add(2 * time.Second)
			for {
				cells := emulator.GetCells()
				rows := make([]string, len(cells))
				for row := range cells {
					for _, cell := range cells[row] {
						if cell.Content == "" {
							rows[row] += " "
						} else {
							rows[row] += cell.Content
						}
					}
				}
				cursor, _ := emulator.Cursor()
				if strings.Join(rows, "\n") == strings.Join(test.rows, "\n") && cursor == test.cursor {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("rows = %q, cursor = %+v; want %q, %+v", rows, cursor, test.rows, test.cursor)
				}
				time.Sleep(time.Millisecond)
			}
		})
	}
}
