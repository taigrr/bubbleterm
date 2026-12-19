package emulator

import (
	"io"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestPipeLineControls(t *testing.T) {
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
			reader, writer := io.Pipe()
			defer reader.Close()
			defer writer.Close()
			terminal, err := NewFromPipes(8, 3, reader, &testWriter{})
			if err != nil {
				t.Fatal(err)
			}
			defer terminal.Close()
			if _, err := io.WriteString(writer, test.output); err != nil {
				t.Fatal(err)
			}

			// Pipe writes can return before the read loop applies the bytes.
			// Poll copied cells, not CellAt's live pointers, to avoid races.
			deadline := time.Now().Add(2 * time.Second)
			var rows []string
			var cursor Pos
			for {
				cells := terminal.GetCells()
				rows = make([]string, len(cells))
				for rowIndex, row := range cells {
					var text strings.Builder
					for _, cell := range row {
						if cell.Content == "" {
							text.WriteByte(' ')
						} else {
							text.WriteString(cell.Content)
						}
					}
					rows[rowIndex] = strings.TrimRight(text.String(), " ")
				}
				cursor, _ = terminal.Cursor()
				if reflect.DeepEqual(rows, test.rows) && cursor == test.cursor {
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
