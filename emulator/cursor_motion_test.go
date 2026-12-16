package emulator

import (
	"io"
	"reflect"
	"testing"
	"time"
)

func TestPipeCursorMotion(t *testing.T) {
	// Start at column 4, row 3. ANSI coordinates are one-based; Cursor is zero-based.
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
		{"down clamps", "\x1b[999B", Pos{3, 5}},
		{"right clamps", "\x1b[999C", Pos{9, 2}},
		{"left clamps", "\x1b[999D", Pos{0, 2}},
		{"next line", "\x1b[2E", Pos{0, 4}},
		{"previous line", "\x1b[F", Pos{0, 1}},
		{"absolute column", "\x1b[8G", Pos{7, 2}},
		{"absolute row", "\x1b[5d", Pos{3, 4}},
		{"home defaults", "\x1b[H", Pos{0, 0}},
		{"absolute position", "\x1b[4;7H", Pos{6, 3}},
		{"position clamps", "\x1b[999;999H", Pos{9, 5}},
		{"carriage return", "\r", Pos{0, 2}},
		{"backspace", "\b", Pos{2, 2}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			output, feed := io.Pipe()
			emulator, err := NewFromPipes(10, 6, output, &testWriter{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = emulator.Close() })
			t.Cleanup(func() { _ = feed.Close() })
			writeAndWait := func(sequence string, want Pos) {
				t.Helper()
				if _, err := feed.Write([]byte(sequence)); err != nil {
					t.Fatal(err)
				}
				deadline := time.Now().Add(2 * time.Second)
				for {
					position, visible := emulator.Cursor()
					if position == want && visible {
						return
					}
					if time.Now().After(deadline) {
						t.Fatalf("Cursor after %q = %v, visible %v; want %v, visible true", sequence, position, visible, want)
					}
					time.Sleep(time.Millisecond)
				}
			}
			writeAndWait("\x1b[3;4H", Pos{3, 2})
			before := emulator.GetScreen()
			writeAndWait(tc.sequence, tc.want)
			after := emulator.GetScreen()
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
			if cached := emulator.GetScreen(); len(cached.Damage) != 0 || !reflect.DeepEqual(cached.Rows, after.Rows) {
				t.Fatalf("unchanged frame not cached: %+v", cached)
			}
		})
	}
}
