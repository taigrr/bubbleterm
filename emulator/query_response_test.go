package emulator

import (
	"io"
	"strings"
	"testing"
	"time"
)

// Query responses must go to the child's stdin, not its visible screen. Exercise
// multiple queries in one output chunk: an undrained response would also prevent
// subsequent queries and ordinary output from being processed.
func TestPipeQueryResponseBytes(t *testing.T) {
	tests := []struct {
		name   string
		output string
		want   string
	}{
		{"initial cursor", "\x1b[6n", "\x1b[1;1R"},
		{"positioned cursor", "\x1b[3;7H\x1b[6n", "\x1b[3;7R"},
		{"private cursor", "\x1b[2;4H\x1b[?6n", "\x1b[?2;4R"},
		{"ordered queries", "\x1b[6n\x1b[4;9H\x1b[6n\x1b[?6n", "\x1b[1;1R\x1b[4;9R\x1b[?4;9R"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			writer := &captureWriteCloser{writes: make(chan []byte, 16)}
			terminal, err := NewFromPipes(20, 5, strings.NewReader(test.output+"VISIBLE"), writer)
			if err != nil {
				t.Fatal(err)
			}

			// Unblock the known idle response reader without racing vt.Close.
			defer func() {
				_ = terminal.Close()
				_ = terminal.vt.InputPipe().(io.Closer).Close()
			}()
			deadline := time.NewTimer(2 * time.Second)
			defer deadline.Stop()
			var got string
			for len(got) < len(test.want) {
				select {
				case response := <-writer.writes:
					got += string(response)
				case <-deadline.C:
					t.Fatalf("response timed out: got %q, want %q", got, test.want)
				}
			}
			if got != test.want {
				t.Fatalf("response = %q, want %q", got, test.want)
			}
			// A snapshot takes the same lock as the output parser, so request it with a
			// timeout to turn a blocked parser into a bounded test failure.
			screen := make(chan EmittedFrame, 1)
			go func() { screen <- terminal.GetScreen() }()
			select {
			case frame := <-screen:
				if !strings.Contains(strings.Join(frame.Rows, ""), "VISIBLE") {
					t.Fatalf("trailing output missing: %q", frame.Rows)
				}
			case <-deadline.C:
				t.Fatal("screen blocked after query responses")
			}
		})
	}
}
