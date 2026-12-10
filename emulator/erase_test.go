package emulator

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// Erasing must clear only the requested region, leave the cursor in place,
// and invalidate the cached frame even though no printable text was written.
func TestEraseRegions(t *testing.T) {
	tests := []struct {
		name     string
		sequence string
		want     [3]string
	}{
		{"line from cursor", "\x1b[K", [3]string{"ABCDE", "FG   ", "KLMNO"}},
		{"line through cursor", "\x1b[1K", [3]string{"ABCDE", "   IJ", "KLMNO"}},
		{"entire line", "\x1b[2K", [3]string{"ABCDE", "     ", "KLMNO"}},
		{"display from cursor", "\x1b[J", [3]string{"ABCDE", "FG   ", "     "}},
		{"entire display", "\x1b[2J", [3]string{"     ", "     ", "     "}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Keep this synchronous to isolate screen semantics from transport timing.
			emulator := newEmulator(5, 3)
			defer emulator.vt.Close()
			write := func(sequence string) {
				t.Helper()
				emulator.mu.Lock()
				defer emulator.mu.Unlock()
				if _, err := emulator.vt.Write([]byte(sequence)); err != nil {
					t.Fatalf("terminal write: %v", err)
				}
				emulator.markDamaged()
			}
			write("ABCDE\r\nFGHIJ\r\nKLMNO\x1b[2;3H")
			emulator.GetScreen()
			write(test.sequence)
			frame := emulator.GetScreen()
			if len(frame.Rows) != len(test.want) {
				t.Fatalf("row count = %d, want %d", len(frame.Rows), len(test.want))
			}
			for row, want := range test.want {
				if got := ansi.Strip(frame.Rows[row]); got != want {
					t.Errorf("row %d = %q, want %q", row, got, want)
				}
			}
			if pos, _ := emulator.Cursor(); pos != (Pos{X: 2, Y: 1}) {
				t.Errorf("erase moved cursor to %+v", pos)
			}
			if len(frame.Damage) != 3 {
				t.Fatalf("damage count = %d, want 3", len(frame.Damage))
			}
			for _, damage := range frame.Damage {
				if damage.Reason != CRText || damage.X1 != 0 || damage.X2 != 5 {
					t.Errorf("unexpected erase damage: %+v", damage)
				}
			}
			if cached := emulator.GetScreen(); len(cached.Damage) != 0 {
				t.Errorf("cached frame has damage: %+v", cached.Damage)
			}
		})
	}
}
