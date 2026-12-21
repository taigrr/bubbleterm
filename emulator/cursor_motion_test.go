package emulator

import (
	"fmt"
	"reflect"
	"testing"
)

func TestPipeCursorMotion(t *testing.T) {
	const (
		cols = 10
		rows = 6
		// startSequence places the cursor at row 3, column 4 (one-based), which
		// Cursor reports zero-based as startPosition.
		startSequence = "\x1b[3;4H"
	)
	startPosition := Pos{X: 3, Y: 2}
	cases := []struct {
		name     string
		sequence string
		want     Pos
	}{
		{"up default", "\x1b[A", Pos{3, 1}},
		{"down counted", "\x1b[2B", Pos{3, 4}},
		{"right counted", "\x1b[3C", Pos{6, 2}},
		{"left default", "\x1b[D", Pos{2, 2}},
		{"up clamps", "\x1b[999A", Pos{3, 0}},
		{"down clamps", "\x1b[999B", Pos{3, rows - 1}},
		{"right clamps", "\x1b[999C", Pos{cols - 1, 2}},
		{"left clamps", "\x1b[999D", Pos{0, 2}},
		{"next line", "\x1b[2E", Pos{0, 4}},
		{"previous line", "\x1b[F", Pos{0, 1}},
		{"absolute column", "\x1b[8G", Pos{7, 2}},
		{"absolute row", "\x1b[5d", Pos{3, 4}},
		{"home defaults", "\x1b[H", Pos{0, 0}},
		{"absolute position", "\x1b[4;7H", Pos{6, 3}},
		{"position clamps", "\x1b[999;999H", Pos{cols - 1, rows - 1}},
		{"carriage return", "\r", Pos{0, 2}},
		{"backspace", "\b", Pos{2, 2}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			terminal, output := newPipeTestEmulator(t, cols, rows)
			writeAndWait := func(sequence string, want Pos) {
				t.Helper()
				writePipeOutput(t, output, sequence)
				var position Pos
				var visible bool
				waitForEmulator(t, terminal, func() bool {
					position, visible = terminal.Cursor()
					return position == want && visible
				}, func() string {
					return fmt.Sprintf("cursor after %q = %v, visible %v; want %v, visible true", sequence, position, visible, want)
				})
			}
			writeAndWait(startSequence, startPosition)
			before := terminal.GetScreen()
			writeAndWait(tc.sequence, tc.want)
			after := terminal.GetScreen()
			if !reflect.DeepEqual(after.Rows, before.Rows) {
				t.Fatalf("cursor motion changed rendered rows: before %q, after %q", before.Rows, after.Rows)
			}
			if len(after.Damage) == 0 {
				t.Fatal("cursor motion did not invalidate frame")
			}
			for _, damage := range after.Damage {
				if damage.Reason != CRCursor {
					t.Errorf("damage reason = %v, want CRCursor", damage.Reason)
				}
			}
			if cached := terminal.GetScreen(); len(cached.Damage) != 0 || !reflect.DeepEqual(cached.Rows, after.Rows) {
				t.Fatalf("unchanged frame not cached: %+v", cached)
			}
		})
	}
}
