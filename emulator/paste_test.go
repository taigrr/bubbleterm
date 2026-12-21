package emulator

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

const pasteTestTimeout = 5 * time.Second

func TestStripPasteEnd(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"plain", "hello", "hello"},
		{"seven bit", "a\x1b[201~b", "ab"},
		{"c1", "a\x9b201~b", "ab"},
		{"nested", "a\x1b[20\x1b[201~1~b", "ab"},
		{"mixed nested", "a\x1b[20\x9b201~1~b", "ab"},
		{"utf8 continuation byte", "ě201~", "ě201~"},
		{"utf8 then c1", "ě\x9b201~x", "ěx"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := stripPasteEnd(tc.in); got != tc.want {
				t.Fatalf("stripPasteEnd(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func waitBracketedPaste(t *testing.T, e *Emulator, want bool) {
	t.Helper()
	deadline := time.Now().Add(pasteTestTimeout)
	for time.Now().Before(deadline) {
		e.mu.RLock()
		got := e.bracketedPaste
		e.mu.RUnlock()
		if got == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("bracketed paste mode never became %v", want)
}

func TestBracketedPasteModeTracking(t *testing.T) {
	outR, outW := io.Pipe()
	e, err := NewFromPipes(20, 5, outR, &testWriter{})
	if err != nil {
		t.Fatalf("NewFromPipes failed: %v", err)
	}
	defer e.Close()
	defer outW.Close()

	for _, step := range []struct {
		seq  string
		want bool
	}{
		{ansi.SetModeBracketedPaste, true},
		{ansi.ResetModeBracketedPaste, false},
		{ansi.SetModeBracketedPaste, true},
		{"\x1bc", false},
	} {
		if _, err := io.WriteString(outW, step.seq); err != nil {
			t.Fatalf("write %q: %v", step.seq, err)
		}
		waitBracketedPaste(t, e, step.want)
	}
}

// TestPasteLargeWithEchoingChild pastes a payload much larger than any pipe
// buffer into a child that echoes its input back as output. Holding the
// emulator lock across the write would deadlock against ptyReadLoop.
func TestPasteLargeWithEchoingChild(t *testing.T) {
	const payloadSize = 1 << 20
	outR, outW := io.Pipe()
	inR, inW := io.Pipe()
	e, err := NewFromPipes(80, 24, outR, inW)
	if err != nil {
		t.Fatalf("NewFromPipes failed: %v", err)
	}
	defer e.Close()
	defer outW.Close()

	if _, err := io.WriteString(outW, ansi.SetModeBracketedPaste); err != nil {
		t.Fatalf("enable bracketed paste: %v", err)
	}
	waitBracketedPaste(t, e, true)

	wantTotal := payloadSize + len(ansi.BracketedPasteStart) + len(ansi.BracketedPasteEnd)
	received := make(chan int, 1)
	go func() {
		total := 0
		buf := make([]byte, 4096)
		for {
			n, err := inR.Read(buf)
			total += n
			if n > 0 {
				if _, werr := outW.Write(buf[:n]); werr != nil {
					break
				}
			}
			if err != nil || total >= wantTotal {
				break
			}
		}
		received <- total
	}()

	pasteDone := make(chan error, 1)
	go func() { pasteDone <- e.Paste(strings.Repeat("x", payloadSize)) }()

	select {
	case err := <-pasteDone:
		if err != nil {
			t.Fatalf("Paste failed: %v", err)
		}
	case <-time.After(pasteTestTimeout):
		t.Fatal("Paste deadlocked")
	}
	select {
	case total := <-received:
		if total != wantTotal {
			t.Fatalf("child received %d bytes, want %d", total, wantTotal)
		}
	case <-time.After(pasteTestTimeout):
		t.Fatal("child never received the full paste")
	}
}
