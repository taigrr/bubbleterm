package emulator

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// REP repeats the preceding graphic character, not the preceding control byte.
// Exercise it through child output so parser state and frame caching are covered.
func TestPipeRepeatCharacter(t *testing.T) {
	const (
		cols = 10
		rows = 2
		// marker is written on the second row after each case's output.
		marker = "!"
	)
	tests := []struct {
		name   string
		output string
		want   string
	}{
		{"default count", "A\x1b[b", "AA        "},
		{"explicit count", "AB\x1b[3b", "ABBBB     "},
		{"after cursor control", "AB\x1b[1;5H\x1b[2b", "AB  BB    "},
		{"no preceding graphic", "\x1b[3b", "          "},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			terminal, output := newPipeTestEmulator(t, cols, rows)
			// A final marker on another row proves the entire sequence was consumed,
			// including cases where REP is expected to leave the first row blank.
			writePipeOutput(t, output, test.output+"\x1b[2;1H"+marker)
			var frame EmittedFrame
			waitForEmulator(t, terminal, func() bool {
				frame = terminal.GetScreen()
				return len(frame.Rows) == rows && strings.HasPrefix(ansi.Strip(frame.Rows[1]), marker)
			}, func() string { return fmt.Sprintf("output not consumed: %#v", frame.Rows) })

			want := []string{test.want, marker + strings.Repeat(" ", cols-len(marker))}
			for row := range want {
				if got := ansi.Strip(frame.Rows[row]); got != want[row] {
					t.Errorf("row %d = %q, want %q", row, got, want[row])
				}
			}
			if position, _ := terminal.Cursor(); position != (Pos{X: len(marker), Y: 1}) {
				t.Errorf("cursor = %v, want (%d,1)", position, len(marker))
			}
			if len(frame.Damage) == 0 {
				t.Error("missing damage for changed text")
			}
			cached := terminal.GetScreen()
			if len(cached.Damage) != 0 || !reflect.DeepEqual(cached.Rows, frame.Rows) {
				t.Errorf("unchanged frame not cached: %#v", cached)
			}
		})
	}
}
