package emulator

import (
	"image/color"
	"testing"
)

// sliceColor exercises color.Color implementations that cannot be compared
// through interface equality (for example, colors backed by a slice).
type sliceColor []uint32

func (value sliceColor) RGBA() (uint32, uint32, uint32, uint32) {
	return value[0], value[1], value[2], value[3]
}

func TestCursorColorDamage(t *testing.T) {
	tests := []struct {
		name          string
		before, after color.Color
		wantDamage    bool
	}{
		{"unset remains unset", nil, nil, false},
		{"color set", nil, color.RGBA{R: 255, A: 255}, true},
		{"color reset", color.RGBA{R: 255, A: 255}, nil, true},
		{"equivalent representations", color.RGBA{R: 255, A: 255}, color.RGBA64{R: 65535, A: 65535}, false},
		{"noncomparable equal", sliceColor{1, 2, 3, 4}, sliceColor{1, 2, 3, 4}, false},
		{"red changes", sliceColor{1, 2, 3, 4}, sliceColor{2, 2, 3, 4}, true},
		{"green changes", sliceColor{1, 2, 3, 4}, sliceColor{1, 3, 3, 4}, true},
		{"blue changes", sliceColor{1, 2, 3, 4}, sliceColor{1, 2, 4, 4}, true},
		{"alpha changes", sliceColor{1, 2, 3, 4}, sliceColor{1, 2, 3, 5}, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			terminal := newEmulator(4, 2)
			terminal.cursorColor = test.before
			terminal.GetScreen()
			terminal.cursorColor = test.after
			terminal.markDamaged()
			frame := terminal.GetScreen()
			if got := len(frame.Damage) > 0; got != test.wantDamage {
				t.Fatalf("color change damage = %v, want %v", got, test.wantDamage)
			}
			if test.wantDamage {
				if len(frame.Damage) != 2 {
					t.Fatalf("damaged rows = %d, want 2", len(frame.Damage))
				}
				for row, damage := range frame.Damage {
					if damage.Reason != CRCursor || damage.Row != row || damage.X1 != 0 || damage.X2 != 4 {
						t.Errorf("row %d: unexpected cursor damage: %+v", row, damage)
					}
				}
			}
			terminal.markDamaged()
			if repeated := terminal.GetScreen(); len(repeated.Damage) != 0 {
				t.Fatalf("unchanged cursor color produced repeated damage: %+v", repeated.Damage)
			}
		})
	}
}
