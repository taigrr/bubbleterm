package emulator

import (
	"testing"
	"time"

	"github.com/charmbracelet/x/vt"
)

// Assert the actual child-input bytes, not just that mouse methods return nil.
// The terminal must opt in to both mouse reporting and SGR encoding.
func TestMouseSGRProtocol(t *testing.T) {
	tests := []struct {
		name    string
		button  int
		pressed bool
		wheel   bool
		want    string
	}{
		{name: "left press", button: 0, pressed: true, want: "\x1b[<0;11;6M"},
		{name: "middle press", button: 1, pressed: true, want: "\x1b[<1;11;6M"},
		{name: "right press", button: 2, pressed: true, want: "\x1b[<2;11;6M"},
		{name: "left release", button: 0, want: "\x1b[<0;11;6m"},
		{name: "right release", button: 2, want: "\x1b[<2;11;6m"},
		{name: "unbuttoned motion", button: -1, want: "\x1b[<35;11;6M"},
		{name: "wheel up", button: int(vt.MouseWheelUp), wheel: true, want: "\x1b[<64;11;6M"},
		{name: "wheel down", button: int(vt.MouseWheelDown), wheel: true, want: "\x1b[<65;11;6M"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			terminal := newEmulator(80, 24)
			if _, err := terminal.vt.Write([]byte("\x1b[?1003h\x1b[?1006h")); err != nil {
				t.Fatal(err)
			}
			// Drain one complete synchronous vt write. Do not start the usual I/O
			// loops: this isolates mouse translation from PTY line discipline.
			output := make(chan string, 1)
			go func() {
				buffer := make([]byte, 128)
				count, err := terminal.vt.Read(buffer)
				if err != nil {
					output <- "read error: " + err.Error()
					return
				}
				output <- string(buffer[:count])
			}()
			var err error
			if tt.wheel {
				err = terminal.SendMouseWheel(tt.button, 10, 5)
			} else {
				err = terminal.SendMouse(tt.button, 10, 5, tt.pressed)
			}
			if err != nil {
				t.Fatal(err)
			}
			select {
			case got := <-output:
				// Read and SendMouse have both completed, so closing vt is race-free.
				if err := terminal.vt.Close(); err != nil {
					t.Fatal(err)
				}
				if got != tt.want {
					t.Fatalf("child input = %q, want %q", got, tt.want)
				}
			case <-time.After(time.Second):
				t.Fatal("mouse event produced no child input")
			}
		})
	}
}
