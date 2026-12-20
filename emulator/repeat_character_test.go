package emulator

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// REP repeats the preceding graphic character, not the preceding control byte.
// Exercise it through child output so parser state and frame caching are covered.
func TestPipeRepeatCharacter(t *testing.T) {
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
			// A final marker on another row proves the entire sequence was consumed,
			// including cases where REP is expected to leave the first row blank.
			emulator, err := NewFromPipes(10, 2, strings.NewReader(test.output+"\x1b[2;1H!"), &testWriter{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = emulator.Close() })
			deadline := time.Now().Add(2 * time.Second)
			var frame EmittedFrame
			for {
				frame = emulator.GetScreen()
				if len(frame.Rows) == 2 && strings.HasPrefix(ansi.Strip(frame.Rows[1]), "!") {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("output not consumed: %#v", frame.Rows)
				}
				time.Sleep(time.Millisecond)
			}
			want := []string{test.want, "!         "}
			for row := range want {
				if got := ansi.Strip(frame.Rows[row]); got != want[row] {
					t.Errorf("row %d = %q, want %q", row, got, want[row])
				}
			}
			position, _ := emulator.Cursor()
			if position.X != 1 || position.Y != 1 {
				t.Errorf("cursor = %v, want (1,1)", position)
			}
			if len(frame.Damage) == 0 {
				t.Error("missing damage for changed text")
			}
			cached := emulator.GetScreen()
			if len(cached.Damage) != 0 || !reflect.DeepEqual(cached.Rows, frame.Rows) {
				t.Errorf("unchanged frame not cached: %#v", cached)
			}
		})
	}
}
