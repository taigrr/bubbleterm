package emulator

import (
	"io"
	"strings"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

// chunkedOutputReader forces read boundaries independently of the parser's
// UTF-8 and escape-sequence boundaries. EOF is delivered on a separate read.
type chunkedOutputReader struct {
	remaining string
	chunkSize int
}

func (reader *chunkedOutputReader) Read(buffer []byte) (int, error) {
	if reader.remaining == "" {
		return 0, io.EOF
	}
	count := min(len(buffer), reader.chunkSize, len(reader.remaining))
	copy(buffer, reader.remaining[:count])
	reader.remaining = reader.remaining[count:]
	return count, nil
}

func TestReadLoopFragmentedOutput(t *testing.T) {
	const output = "\x1b[?25l\x1b[1;31mAé界\x1b[0m\x1b[2;3HZ"
	for _, test := range []struct {
		name      string
		chunkSize int
	}{
		{"byte_by_byte", 1},
		{"two_bytes", 2},
		{"three_bytes", 3},
		{"whole_output", len(output)},
	} {
		t.Run(test.name, func(t *testing.T) {
			emulator := newEmulator(12, 3)
			defer emulator.vt.Close()
			emulator.isPipe = true
			emulator.reader = &chunkedOutputReader{remaining: output, chunkSize: test.chunkSize}
			// No query sequences are sent, so no response loop is needed. Running
			// synchronously makes completion deterministic and leaves no goroutines.
			emulator.GetScreen()
			emulator.ptyReadLoop()

			for _, cell := range []struct {
				x, y    int
				content string
			}{{0, 0, "A"}, {1, 0, "é"}, {2, 0, "界"}, {2, 1, "Z"}} {
				actual := emulator.CellAt(cell.x, cell.y)
				if actual == nil || actual.Content != cell.content {
					t.Fatalf("cell (%d,%d) = %v, want %q", cell.x, cell.y, actual, cell.content)
				}
			}
			styled := emulator.CellAt(2, 0)
			if styled.Width != 2 || styled.Style.Attrs&uv.AttrBold == 0 || styled.Style.Fg == nil {
				t.Errorf("wide styled cell = %+v, want width 2, bold and foreground", styled)
			}
			plain := emulator.CellAt(2, 1)
			if plain.Style.Attrs != 0 || plain.Style.Fg != nil {
				t.Errorf("SGR reset did not clear attributes: %+v", plain.Style)
			}
			position, visible := emulator.Cursor()
			if position != (Pos{X: 3, Y: 1}) || visible {
				t.Errorf("cursor = %+v, visible %v; want (3,1), hidden", position, visible)
			}
			select {
			case <-emulator.NotifyChanged():
			default:
				t.Error("missing output change notification")
			}
			frame := emulator.GetScreen()
			if len(frame.Damage) == 0 || !strings.Contains(frame.Rows[0], "Aé界") {
				t.Errorf("missing rendered output or damage: %+v", frame)
			}
			if len(emulator.GetScreen().Damage) != 0 {
				t.Error("unchanged output should not produce damage")
			}
		})
	}
}
