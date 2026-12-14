package emulator

import (
	"image/color"
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

func TestSGRStyleAndSelectiveReset(t *testing.T) {
	terminal := newEmulator(8, 2)
	// No I/O loops are needed: feed one complete child-output batch under the
	// same lock used by the read loop, then inspect the public screen APIs.
	terminal.mu.Lock()
	_, err := terminal.vt.Write([]byte("\x1b[1;2;3;4;7;9mA\x1b[22;23;24;27;29mB\x1b[1;4mC\x1b[0mD"))
	terminal.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	cells := terminal.GetCells()
	want := []uv.Style{
		{Attrs: uv.AttrBold | uv.AttrFaint | uv.AttrItalic | uv.AttrReverse | uv.AttrStrikethrough, Underline: uv.UnderlineSingle},
		{},
		{Attrs: uv.AttrBold, Underline: uv.UnderlineSingle},
		{},
	}
	for column, style := range want {
		cell := terminal.CellAt(column, 0)
		if cell == nil {
			t.Fatalf("missing cell %d", column)
		}
		if !cell.Style.Equal(&style) {
			t.Errorf("cell %d style = %#v, want %#v", column, cell.Style, style)
		}
		if !cells[0][column].Style.Equal(&style) {
			t.Errorf("snapshot cell %d style = %#v, want %#v", column, cells[0][column].Style, style)
		}
	}
	if got := ansi.Strip(terminal.GetScreen().Rows[0]); got != "ABCD    " {
		t.Errorf("rendered row = %q", got)
	}
}

func TestSGRTrueColorAndDefaultReset(t *testing.T) {
	terminal := newEmulator(8, 2)
	terminal.mu.Lock()
	_, err := terminal.vt.Write([]byte("\x1b[38;2;18;52;86;48;2;101;67;33mA\x1b[39mB\x1b[49mC"))
	terminal.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	foreground := color.RGBA{R: 18, G: 52, B: 86, A: 255}
	background := color.RGBA{R: 101, G: 67, B: 33, A: 255}
	want := []uv.Style{{Fg: foreground, Bg: background}, {Bg: background}, {}}
	for column, style := range want {
		cell := terminal.CellAt(column, 0)
		if cell == nil {
			t.Fatalf("missing cell %d", column)
		}
		if !cell.Style.Equal(&style) {
			t.Errorf("cell %d style = %#v, want %#v", column, cell.Style, style)
		}
	}
	// Rendering and consuming damage must not discard the stored cell colors.
	frame := terminal.GetScreen()
	if got := ansi.Strip(frame.Rows[0]); got != "ABC     " {
		t.Errorf("rendered row = %q", got)
	}
	cached := terminal.GetScreen()
	if cached.Rows[0] != frame.Rows[0] || len(cached.Damage) != 0 {
		t.Fatal("style-only cache read changed the frame or produced damage")
	}
	if !terminal.GetCells()[0][0].Style.Equal(&want[0]) {
		t.Fatal("rendering discarded cell colors")
	}
}
