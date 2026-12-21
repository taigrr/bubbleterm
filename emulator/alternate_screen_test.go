package emulator

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// Full-screen applications must not overwrite the shell's primary buffer.
func TestAlternateScreenRestoresPrimaryBuffer(t *testing.T) {
	const width, height = 12, 3
	emulator := newEmulator(width, height)
	t.Cleanup(func() { _ = emulator.vt.Close() })
	write := func(sequence string) {
		t.Helper()
		emulator.mu.Lock()
		defer emulator.mu.Unlock()
		if _, err := emulator.vt.Write([]byte(sequence)); err != nil {
			t.Fatalf("write terminal output: %v", err)
		}
		emulator.markDamaged()
	}
	assertFrame := func(want []string) {
		t.Helper()
		frame := emulator.GetScreen()
		if len(frame.Rows) != height || len(frame.Damage) != height {
			t.Fatalf("frame rows/damage = %d/%d, want %d/%d", len(frame.Rows), len(frame.Damage), height, height)
		}
		cells := emulator.GetCells()
		for row, text := range want {
			if got := strings.TrimRight(ansi.Strip(frame.Rows[row]), " "); got != text {
				t.Errorf("row %d = %q, want %q", row, got, text)
			}
			for column, character := range text {
				if got := cells[row][column].Content; got != string(character) {
					t.Errorf("cell (%d,%d) = %q, want %q", column, row, got, string(character))
				}
			}
		}
		for row, damage := range frame.Damage {
			if damage.Row != row || damage.X1 != 0 || damage.X2 != width || damage.Reason != CRText {
				t.Errorf("row %d damage = %+v, want full-width text damage", row, damage)
			}
		}
		if cached := emulator.GetScreen(); len(cached.Damage) != 0 {
			t.Errorf("unchanged frame has damage: %+v", cached.Damage)
		}
	}
	write("shell\x1b[2;1Hprompt")
	primaryCursor, _ := emulator.Cursor()
	assertFrame([]string{"shell", "prompt", ""})
	for range 2 {
		write("\x1b[?1049h\x1b[H")
		assertFrame([]string{"", "", ""})
		write("editor\x1b[3;1Hstatus")
		assertFrame([]string{"editor", "", "status"})
		write("\x1b[?1049l")
		assertFrame([]string{"shell", "prompt", ""})
		if cursor, _ := emulator.Cursor(); cursor != primaryCursor {
			t.Errorf("restored cursor = %+v, want %+v", cursor, primaryCursor)
		}
	}
	write("!")
	assertFrame([]string{"shell", "prompt!", ""})
}
