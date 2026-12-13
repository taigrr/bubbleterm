package emulator

import (
	"io"
	"reflect"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// Exercise editing through the child-output pipe, including frame invalidation.
// These controls are used by shells and full-screen editors to shift existing
// content without redrawing the whole screen.
func TestPipeTerminalEditing(t *testing.T) {
	tests := []struct {
		name  string
		setup string
		edit  string
		want  []string
	}{
		{"insert characters", "abcdefgh\x1b[2;1HSECOND\x1b[1;3H", "\x1b[2@", []string{"ab  cdef", "SECOND  ", "        ", "        "}},
		{"delete characters", "abcdefgh\x1b[2;1HSECOND\x1b[1;3H", "\x1b[2P", []string{"abefgh  ", "SECOND  ", "        ", "        "}},
		{"erase characters without shifting", "abcdefgh\x1b[2;1HSECOND\x1b[1;3H", "\x1b[2X", []string{"ab  efgh", "SECOND  ", "        ", "        "}},
		{"insert line", "AAAA\x1b[2;1HBBBB\x1b[3;1HCCCC\x1b[4;1HDDDD\x1b[2;1H", "\x1b[L", []string{"AAAA    ", "        ", "BBBB    ", "CCCC    "}},
		{"delete line", "AAAA\x1b[2;1HBBBB\x1b[3;1HCCCC\x1b[4;1HDDDD\x1b[2;1H", "\x1b[M", []string{"AAAA    ", "CCCC    ", "DDDD    ", "        "}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reader, output := io.Pipe()
			defer reader.Close()
			defer output.Close()
			terminal, err := NewFromPipes(8, 4, reader, &testWriter{})
			if err != nil {
				t.Fatal(err)
			}
			defer terminal.Close()

			if _, err := output.Write([]byte(test.setup)); err != nil {
				t.Fatal(err)
			}
			// Each setup finishes at a non-origin cursor position. Wait for
			// that state before consuming the initial frame and editing it.
			setupDeadline := time.Now().Add(2 * time.Second)
			position, _ := terminal.Cursor()
			for position.X == 0 && position.Y == 0 {
				if time.Now().After(setupDeadline) {
					t.Fatal("setup was not processed")
				}
				time.Sleep(time.Millisecond)
				position, _ = terminal.Cursor()
			}
			terminal.GetScreen()
			if _, err := output.Write([]byte(test.edit)); err != nil {
				t.Fatal(err)
			}

			deadline := time.Now().Add(2 * time.Second)
			var frame EmittedFrame
			var rows []string
			for {
				frame = terminal.GetScreen()
				rows = make([]string, len(frame.Rows))
				for index, row := range frame.Rows {
					rows[index] = ansi.Strip(row)
				}
				if reflect.DeepEqual(rows, test.want) {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("screen = %q, want %q", rows, test.want)
				}
				time.Sleep(time.Millisecond)
			}
			if len(frame.Damage) == 0 {
				t.Fatal("edit did not invalidate cached frame")
			}
			for _, damage := range frame.Damage {
				if damage.Reason != CRText {
					t.Errorf("damage reason = %v, want CRText", damage.Reason)
				}
			}
			if got, _ := terminal.Cursor(); got != position {
				t.Errorf("edit moved cursor: got %v, want %v", got, position)
			}
			if cached := terminal.GetScreen(); len(cached.Damage) != 0 || !reflect.DeepEqual(cached.Rows, frame.Rows) {
				t.Fatal("unchanged frame was not cached")
			}
		})
	}
}
