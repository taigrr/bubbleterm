package emulator

import (
	"os"
	"testing"

	"github.com/creack/pty"
)

func TestResizeFailurePreservesScreen(t *testing.T) {
	emulator := newEmulator(12, 4)
	t.Cleanup(func() { _ = emulator.vt.Close() })
	terminal, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = slave.Close() })
	emulator.pty = terminal
	if err := terminal.Close(); err != nil {
		t.Fatal(err)
	}
	_, _ = emulator.vt.Write([]byte("hello"))
	emulator.GetScreen()

	for _, resize := range []struct {
		name string
		call func(int, int) error
	}{{"Resize", emulator.Resize}, {"SetSize", emulator.SetSize}} {
		t.Run(resize.name, func(t *testing.T) {
			if err := resize.call(20, 6); err == nil {
				t.Fatal("expected error resizing a closed PTY")
			}
			if emulator.width != 12 || emulator.height != 4 {
				t.Fatalf("failed resize changed dimensions: %dx%d", emulator.width, emulator.height)
			}
			cells := emulator.GetCells()
			if len(cells) != 4 || len(cells[0]) != 12 || cells[0][0].Content != "h" {
				t.Fatal("failed resize changed screen cells")
			}
			if frame := emulator.GetScreen(); len(frame.Damage) != 0 || len(frame.Rows) != 4 {
				t.Fatalf("failed resize invalidated cached screen: %+v", frame)
			}
			select {
			case <-emulator.NotifyChanged():
				t.Fatal("failed resize notified a screen change")
			default:
			}
		})
	}
}

func TestResizeUpdatesPTYDimensions(t *testing.T) {
	emulator := newEmulator(12, 4)
	t.Cleanup(func() { _ = emulator.vt.Close() })
	terminal, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = terminal.Close(); _ = slave.Close() })
	emulator.pty = terminal
	for _, endpoint := range []*os.File{terminal, slave} {
		if err := emulator.Resize(20, 6); err != nil {
			t.Fatal(err)
		}
		size, err := pty.GetsizeFull(endpoint)
		if err != nil {
			t.Fatal(err)
		}
		if size.Cols != 20 || size.Rows != 6 {
			t.Fatalf("PTY dimensions = %dx%d, want 20x6", size.Cols, size.Rows)
		}
		cells := emulator.GetCells()
		if len(cells) != 6 || len(cells[0]) != 20 {
			t.Fatal("screen dimensions do not match PTY")
		}
		select {
		case <-emulator.NotifyChanged():
		default:
			t.Fatal("successful resize did not notify a screen change")
		}
	}
}
