package emulator

import (
	"io"
	"testing"
	"time"
)

func TestPipeSaveRestoreCursor(t *testing.T) {
	for _, sequence := range []struct {
		name    string
		save    string
		restore string
	}{
		{name: "DEC", save: "\x1b7", restore: "\x1b8"},
		{name: "private_mode", save: "\x1b[?1048h", restore: "\x1b[?1048l"},
	} {
		t.Run(sequence.name, func(t *testing.T) {
			reader, output := io.Pipe()
			terminal, err := NewFromPipes(12, 4, reader, &testWriter{})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = terminal.Close(); _ = output.Close(); _ = reader.Close() })

			// Each marker confirms that the read loop processed the preceding control
			// sequence, rather than relying on a delay after the pipe write returns.
			writeAndWait := func(data string, x, y int, content string) {
				t.Helper()
				if _, err := io.WriteString(output, data); err != nil {
					t.Fatal(err)
				}
				deadline := time.Now().Add(2 * time.Second)
				for time.Now().Before(deadline) {
					cell := terminal.GetCells()[y][x]
					if cell.Content == content {
						return
					}
					time.Sleep(time.Millisecond)
				}
				t.Fatalf("cell (%d,%d) did not become %q", x, y, content)
			}

			// Save after A at row 2, column 5, then move elsewhere and print B.
			writeAndWait("\x1b[2;4HA"+sequence.save+"\x1b[4;9HB", 8, 3, "B")
			// Restoring must put C next to A, without erasing either existing marker.
			writeAndWait(sequence.restore+"C", 4, 1, "C")
			if cell := terminal.GetCells()[1][3]; cell.Content != "A" {
				t.Fatalf("saved row was altered: %v", cell)
			}
			if cell := terminal.GetCells()[3][8]; cell.Content != "B" {
				t.Fatalf("temporary row was altered: %v", cell)
			}
			position, _ := terminal.Cursor()
			if position.X != 5 || position.Y != 1 {
				t.Fatalf("cursor = %v, want (5,1)", position)
			}

			// Restoring again uses the original saved position, not the position
			// reached after C. This also verifies that restore does not consume it.
			writeAndWait("\x1b[3;1H"+sequence.restore+"D", 4, 1, "D")
		})
	}
}
