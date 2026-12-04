package emulator

import (
	"reflect"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// Padding is measured in terminal columns, not bytes or Unicode code points.
func TestPadRowTerminalColumns(t *testing.T) {
	const reset = "\x1b[0m"
	tests := []struct {
		name    string
		row     string
		width   int
		padding string
	}{
		{"wide character", "界", 5, "   "},
		{"combining mark", "e\u0301", 4, "   "},
		{"emoji sequence", "👩‍💻", 5, "   "},
		{"styled wide character", "\x1b[31m界\x1b[0m", 4, "  "},
		{"hyperlink", "\x1b]8;;https://example.com\x1b\\go\x1b]8;;\x1b\\", 5, "   "},
		{"active underline", "\x1b[4mhi", 5, "   "},
		{"exact wide width", "界界", 4, ""},
		{"overlong content is preserved", "界界", 3, ""},
		{"zero width", "", 0, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := padRow(test.row, test.width)
			want := test.row + reset + test.padding
			if got != want {
				t.Fatalf("padRow() = %q, want %q", got, want)
			}
			wantWidth := max(ansi.StringWidth(test.row), test.width)
			if width := ansi.StringWidth(got); width != wantWidth {
				t.Errorf("terminal width = %d, want %d", width, wantWidth)
			}
		})
	}
}

func TestSplitIntoRowsExactLayout(t *testing.T) {
	tests := []struct {
		name     string
		rendered string
		height   int
		width    int
		want     []string
	}{
		{"empty rectangular screen", "", 2, 5, []string{"     ", "     "}},
		{"blank middle and trailing rows", "a\n\n界\n", 4, 3, []string{"a\x1b[0m  ", "   ", "界\x1b[0m ", "   "}},
		{"excess lines are discarded", "one\ntwo\nthree", 2, 3, []string{"one\x1b[0m", "two\x1b[0m"}},
		{"short output fills remaining rows", "e\u0301", 3, 2, []string{"e\u0301\x1b[0m ", "  ", "  "}},
		{"zero height", "ignored", 0, 4, []string{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := splitIntoRows(test.rendered, test.height, test.width); !reflect.DeepEqual(got, test.want) {
				t.Errorf("splitIntoRows() = %q, want %q", got, test.want)
			}
		})
	}
}
