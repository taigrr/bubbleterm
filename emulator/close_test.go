package emulator

import (
	"fmt"
	"io"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/creack/pty"
)

func TestCloseUnblocksResponseLoop(t *testing.T) {
	for _, pipeMode := range []bool{true, false} {
		t.Run(fmt.Sprintf("pipe=%t", pipeMode), func(t *testing.T) {
			terminal := newEmulator(80, 24)
			terminal.isPipe = pipeMode
			if pipeMode {
				_, terminal.writer = io.Pipe()
			} else {
				var err error
				terminal.pty, terminal.tty, err = pty.Open()
				if err != nil {
					t.Fatal(err)
				}
			}
			// Run just the response loop so its lifetime can be observed directly.
			// Always release the pipe, including on the unfixed implementation.
			input := terminal.vt.InputPipe().(*io.PipeWriter)
			t.Cleanup(func() { _ = input.Close(); _ = terminal.Close() })
			done := make(chan struct{})
			go func() { defer close(done); terminal.responseLoop() }()

			// Ensure Close cannot win the race before the loop blocks in vt.Read.
			stack := make([]byte, 1<<20)
			frame := fmt.Sprintf("(*Emulator).responseLoop(%p)", terminal)
			deadline := time.Now().Add(3 * time.Second)
			for {
				size := runtime.Stack(stack, true)
				blocked := false
				for _, goroutine := range strings.Split(string(stack[:size]), "\n\n") {
					if strings.Contains(goroutine, frame) && strings.Contains(goroutine, "io.(*pipe).read(") {
						blocked = true
						break
					}
				}
				if blocked {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("response loop never blocked in vt.Read")
				}
				time.Sleep(time.Millisecond)
			}
			if err := terminal.Close(); err != nil {
				t.Fatal(err)
			}
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("response loop outlived Close")
			}
			if err := terminal.Close(); err != nil {
				t.Fatalf("second Close: %v", err)
			}
		})
	}
}
