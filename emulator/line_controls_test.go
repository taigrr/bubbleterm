package emulator

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestPipeLineControls(t *testing.T) {
	const (
		cols = 8
		rows = 3
	)
	tests := []struct {
		name   string
		output string
		rows   []string
		cursor Pos
	}{
		{"carriage return overwrites without erasing", "hello\rXY", []string{"XYllo", "", ""}, Pos{X: 2, Y: 0}},
		{"line feed preserves column", "ab\nZ", []string{"ab", "  Z", ""}, Pos{X: 3, Y: 1}},
		{"CRLF starts next line", "ab\r\nZ", []string{"ab", "Z", ""}, Pos{X: 1, Y: 1}},
		{"backspace overwrites without deleting", "abcd\b\bZ", []string{"abZd", "", ""}, Pos{X: 3, Y: 0}},
		{"backspace clamps at left margin", "\b\bZ", []string{"Z", "", ""}, Pos{X: 1, Y: 0}},
		{"line feed scrolls at bottom", "one\r\ntwo\r\nthree\r\nZ", []string{"two", "three", "Z"}, Pos{X: 1, Y: 2}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			terminal, output := newPipeTestEmulator(t, cols, rows)
			writePipeOutput(t, output, test.output)

			var screenRows []string
			var cursor Pos
			waitForEmulator(t, terminal, func() bool {
				screenRows = cellRowText(terminal.GetCells())
				for rowIndex, row := range screenRows {
					screenRows[rowIndex] = strings.TrimRight(row, " ")
				}
				cursor, _ = terminal.Cursor()
				return reflect.DeepEqual(screenRows, test.rows) && cursor == test.cursor
			}, func() string {
				return fmt.Sprintf("rows = %q, cursor = %+v; want %q, %+v", screenRows, cursor, test.rows, test.cursor)
			})
		})
	}
}
