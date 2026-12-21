package emulator

import (
	"testing"

	uv "github.com/charmbracelet/ultraviolet"
)

func TestGetCellsUnicodeSnapshot(t *testing.T) {
	// No I/O loops are needed: write directly to the terminal parser.
	emulator := newEmulator(6, 3)
	if _, err := emulator.vt.Write([]byte("\x1b[1;31m界\x1b[0me\u0301\x1b[3;6HZ")); err != nil {
		t.Fatal(err)
	}
	cells := emulator.GetCells()
	if len(cells) != 3 {
		t.Fatalf("rows = %d, want 3", len(cells))
	}
	for row, columns := range cells {
		if len(columns) != 6 {
			t.Fatalf("row %d width = %d, want 6", row, len(columns))
		}
	}
	if cell := cells[0][0]; cell.Content != "界" || cell.Width != 2 || cell.Style.Attrs&uv.AttrBold == 0 || cell.Style.Fg == nil {
		t.Fatalf("wide styled cell = %+v", cell)
	}
	if cell := cells[0][1]; cell.Content != "" || cell.Width != 0 {
		t.Fatalf("wide continuation = %+v", cell)
	}
	if cell := cells[0][2]; cell.Content != "e\u0301" || cell.Width != 1 || cell.Style.Attrs != 0 || cell.Style.Fg != nil {
		t.Fatalf("combining cell after SGR reset = %+v", cell)
	}
	if cells[2][5].Content != "Z" {
		t.Fatalf("bottom-right cell = %+v", cells[2][5])
	}
	for _, position := range [][2]int{{-1, 0}, {0, -1}, {6, 0}, {0, 3}} {
		if cell := emulator.CellAt(position[0], position[1]); cell != nil {
			t.Errorf("CellAt%v = %+v, want nil", position, cell)
		}
	}

	// Mutating a returned cell must not edit the terminal or another snapshot.
	cells[0][0].Content = "changed"
	cells[0][0].Style.Attrs = 0
	fresh := emulator.GetCells()
	if fresh[0][0].Content != "界" || fresh[0][0].Style.Attrs&uv.AttrBold == 0 {
		t.Fatalf("caller mutation reached terminal: %+v", fresh[0][0])
	}
	if _, err := emulator.vt.Write([]byte("\x1b[HAB")); err != nil {
		t.Fatal(err)
	}
	if fresh[0][0].Content != "界" || fresh[2][5].Content != "Z" {
		t.Fatal("terminal write changed an earlier snapshot")
	}
	if got := emulator.GetCells()[0][0].Content; got != "A" {
		t.Fatalf("new snapshot = %q, want A", got)
	}
}

func TestGetCellsAfterResize(t *testing.T) {
	emulator := newEmulator(6, 3)
	emulator.isPipe = true
	if _, err := emulator.vt.Write([]byte("A\x1b[2;2HB")); err != nil {
		t.Fatal(err)
	}
	original := emulator.GetCells()
	for _, size := range [][2]int{{4, 2}, {8, 4}} {
		if err := emulator.Resize(size[0], size[1]); err != nil {
			t.Fatal(err)
		}
		cells := emulator.GetCells()
		if len(cells) != size[1] {
			t.Fatalf("height = %d, want %d", len(cells), size[1])
		}
		for row, columns := range cells {
			if len(columns) != size[0] {
				t.Fatalf("row %d width = %d, want %d", row, len(columns), size[0])
			}
		}
		if cells[0][0].Content != "A" || cells[1][1].Content != "B" {
			t.Fatal("resize lost retained cells")
		}
	}
	if len(original) != 3 || len(original[0]) != 6 || original[1][1].Content != "B" {
		t.Fatal("resize changed earlier snapshot")
	}
}
