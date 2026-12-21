package emulator

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// originModeReader signals EOF only after the preceding output has been
// processed, so assertions do not race the asynchronous pipe read loop.
type originModeReader struct {
	*strings.Reader
	done chan struct{}
}

func (reader *originModeReader) Read(data []byte) (int, error) {
	count, err := reader.Reader.Read(data)
	if err == io.EOF {
		close(reader.done)
	}
	return count, err
}

// Mode toggles are followed by explicit CUP where homing is needed: the
// pinned VT dependency does not home automatically on DECOM changes.
func TestPipeOriginMode(t *testing.T) {
	const margins = "\x1b[2;4r"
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
			// A visible marker verifies both cursor addressing and rendered output.
			reader := &originModeReader{Reader: strings.NewReader(test.output + "X"), done: make(chan struct{})}
			terminal, err := NewFromPipes(10, 5, reader, &testWriter{})
			if err != nil {
				t.Fatal(err)
			}
			defer terminal.Close()
			select {
			case <-reader.done:
			case <-time.After(2 * time.Second):
				t.Fatal("timed out processing terminal output")
			}
			position, visible := terminal.Cursor()
			if position.X != test.column+1 || position.Y != test.row || !visible {
				t.Errorf("cursor = (%d,%d), visible=%v; want (%d,%d), visible=true", position.X, position.Y, visible, test.column+1, test.row)
			}
			frame := terminal.GetScreen()
			if len(frame.Rows) != 5 {
				t.Fatalf("screen has %d rows, want 5", len(frame.Rows))
			}
			for row, rendered := range frame.Rows {
				want := strings.Repeat(" ", 10)
				if row == test.row {
					want = want[:test.column] + "X" + want[test.column+1:]
				}
				if got := ansi.Strip(rendered); got != want {
					t.Errorf("row %d = %q, want %q", row, got, want)
				}
			}
			if cell := terminal.CellAt(test.column, test.row); cell == nil || cell.Content != "X" {
				t.Errorf("marker cell = %v, want X", cell)
			}
		})
	}
}
