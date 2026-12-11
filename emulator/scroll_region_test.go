package emulator

import (
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestScrollRegionPreservesOutsideRows(t *testing.T) {
	tests := []struct {
		name     string
		sequence string
		want     []string
	}{
		{"index at bottom", "\x1b[4;1H\x1bD", []string{"TOP", "TWO", "THREE", "", "BOTTOM"}},
		{"reverse index at top", "\x1b[2;1H\x1bM", []string{"TOP", "", "ONE", "TWO", "BOTTOM"}},
		{"scroll up two", "\x1b[2S", []string{"TOP", "THREE", "", "", "BOTTOM"}},
		{"scroll down two", "\x1b[2T", []string{"TOP", "", "", "ONE", "BOTTOM"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			const width, height = 8, 5
			emulator := newEmulator(width, height)
			t.Cleanup(func() { _ = emulator.vt.Close() })
			write := func(sequence string) {
				t.Helper()
				emulator.mu.Lock()
				defer emulator.mu.Unlock()
				if _, err := emulator.vt.Write([]byte(sequence)); err != nil {
					t.Fatal(err)
				}
				emulator.markDamaged()
			}
			write("TOP\r\nONE\r\nTWO\r\nTHREE\r\nBOTTOM\x1b[2;4r")
			before := emulator.GetScreen()
			snapshot := append([]string(nil), before.Rows...)
			write(test.sequence)
			frame := emulator.GetScreen()
			if len(frame.Rows) != height {
				t.Fatalf("row count = %d, want %d", len(frame.Rows), height)
			}
			for row, want := range test.want {
				want += strings.Repeat(" ", width-len(want))
				if got := ansi.Strip(frame.Rows[row]); got != want {
					t.Errorf("row %d = %q, want %q", row, got, want)
				}
			}
			if len(frame.Damage) == 0 {
				t.Error("scroll did not invalidate frame")
			}
			if !reflect.DeepEqual(before.Rows, snapshot) {
				t.Error("scroll mutated previous frame")
			}
			cached := emulator.GetScreen()
			if len(cached.Damage) != 0 || !reflect.DeepEqual(cached.Rows, frame.Rows) {
				t.Error("unchanged frame was not cached")
			}
			// Resetting margins must restore scrolling across the whole screen.
			write("\x1b[r\x1b[5;1H\x1bD")
			reset := emulator.GetScreen()
			if got := ansi.Strip(reset.Rows[3]); got != "BOTTOM  " {
				t.Errorf("reset margins: row 3 = %q", got)
			}
			if got := ansi.Strip(reset.Rows[4]); got != "        " {
				t.Errorf("reset margins: last row = %q", got)
			}
		})
	}
}
