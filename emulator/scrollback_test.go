package emulator

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
)

// writeVT feeds data straight into the vt emulator under the lock, the same
// way ptyReadLoop does.
func writeVT(e *Emulator, data string) {
	e.mu.Lock()
	e.vt.Write([]byte(data))
	e.markDamaged()
	e.mu.Unlock()
}

// writeLines writes n numbered lines ("line 0", "line 1", ...) each followed
// by CRLF.
func writeLines(e *Emulator, n int) {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "line %d\r\n", i)
	}
	writeVT(e, b.String())
}

func lineText(cells []uv.Cell) string {
	return uv.Line(cells).String()
}

func TestScrollbackGrowsWhenOutputExceedsHeight(t *testing.T) {
	e, err := New(20, 5)
	if err != nil {
		t.Fatalf("failed to create emulator: %v", err)
	}
	defer e.Close()

	if got := e.ScrollbackLen(); got != 0 {
		t.Fatalf("initial ScrollbackLen = %d, want 0", got)
	}

	// 12 lines + trailing CRLF leaves the cursor on a blank 13th line, so
	// 13 - 5 = 8 lines have scrolled off the top.
	writeLines(e, 12)

	if got := e.ScrollbackLen(); got != 8 {
		t.Fatalf("ScrollbackLen = %d, want 8", got)
	}
	for i := range 8 {
		want := fmt.Sprintf("line %d", i)
		if got := lineText(e.ScrollbackLine(i)); got != want {
			t.Errorf("ScrollbackLine(%d) = %q, want %q", i, got, want)
		}
	}
}

func TestScrollbackLineOutOfRange(t *testing.T) {
	e, err := New(20, 5)
	if err != nil {
		t.Fatalf("failed to create emulator: %v", err)
	}
	defer e.Close()

	writeLines(e, 8)
	n := e.ScrollbackLen()
	for _, i := range []int{-1, n, n + 10} {
		if got := e.ScrollbackLine(i); got != nil {
			t.Errorf("ScrollbackLine(%d) = %v, want nil", i, got)
		}
	}
}

func TestScrollbackLineReturnsCopy(t *testing.T) {
	e, err := New(20, 5)
	if err != nil {
		t.Fatalf("failed to create emulator: %v", err)
	}
	defer e.Close()

	writeLines(e, 8)
	line := e.ScrollbackLine(0)
	if len(line) == 0 {
		t.Fatal("expected non-empty scrollback line")
	}
	line[0].Content = "X"

	if got := lineText(e.ScrollbackLine(0)); got != "line 0" {
		t.Fatalf("mutating returned line changed scrollback: got %q", got)
	}
}

func TestScrollbackRows(t *testing.T) {
	e, err := New(20, 5)
	if err != nil {
		t.Fatalf("failed to create emulator: %v", err)
	}
	defer e.Close()

	writeLines(e, 12) // 8 lines of scrollback

	rows := e.ScrollbackRows(2, 5)
	if len(rows) != 3 {
		t.Fatalf("len(ScrollbackRows(2, 5)) = %d, want 3", len(rows))
	}
	for i, row := range rows {
		want := fmt.Sprintf("line %d", i+2)
		if got := strings.TrimSpace(ansi.Strip(row)); got != want {
			t.Errorf("row %d = %q, want %q", i, got, want)
		}
		if w := ansi.StringWidth(row); w != 20 {
			t.Errorf("row %d width = %d, want 20 (padded to screen width)", i, w)
		}
	}

	// Out-of-range bounds are clamped.
	if got := len(e.ScrollbackRows(-5, 100)); got != 8 {
		t.Errorf("len(ScrollbackRows(-5, 100)) = %d, want 8", got)
	}
	if got := e.ScrollbackRows(5, 5); got != nil {
		t.Errorf("ScrollbackRows(5, 5) = %v, want nil", got)
	}
	if got := e.ScrollbackRows(10, 20); got != nil {
		t.Errorf("ScrollbackRows(10, 20) = %v, want nil", got)
	}
}

func TestScrollbackRowsPreservesStyle(t *testing.T) {
	e, err := New(20, 3)
	if err != nil {
		t.Fatalf("failed to create emulator: %v", err)
	}
	defer e.Close()

	writeVT(e, "\x1b[31mred\x1b[0m\r\n\r\n\r\n\r\n")

	rows := e.ScrollbackRows(0, 1)
	if len(rows) != 1 {
		t.Fatalf("expected 1 scrollback row, got %d", len(rows))
	}
	if !strings.Contains(rows[0], "\x1b[") {
		t.Errorf("expected ANSI styling in scrollback row, got %q", rows[0])
	}
	if got := strings.TrimSpace(ansi.Strip(rows[0])); got != "red" {
		t.Errorf("row text = %q, want %q", got, "red")
	}
}

func TestScrollbackRowsTruncatedAfterShrink(t *testing.T) {
	e, err := New(20, 3)
	if err != nil {
		t.Fatalf("failed to create emulator: %v", err)
	}
	defer e.Close()

	writeVT(e, strings.Repeat("a", 20)+"\r\n\r\n\r\n\r\n")
	if e.ScrollbackLen() == 0 {
		t.Fatal("expected scrollback after writing past screen height")
	}
	if err := e.Resize(10, 3); err != nil {
		t.Fatalf("Resize failed: %v", err)
	}

	for i, row := range e.ScrollbackRows(0, e.ScrollbackLen()) {
		if w := ansi.StringWidth(row); w != 10 {
			t.Errorf("row %d width = %d, want 10 after resize", i, w)
		}
	}
}

func TestSetScrollbackSizeAndClear(t *testing.T) {
	e, err := New(20, 5)
	if err != nil {
		t.Fatalf("failed to create emulator: %v", err)
	}
	defer e.Close()

	writeLines(e, 12) // 8 lines of scrollback

	e.SetScrollbackSize(3)
	if got := e.ScrollbackLen(); got != 3 {
		t.Fatalf("ScrollbackLen after SetScrollbackSize(3) = %d, want 3", got)
	}
	// The oldest lines are dropped; the most recent three remain.
	if got := lineText(e.ScrollbackLine(0)); got != "line 5" {
		t.Errorf("oldest remaining line = %q, want %q", got, "line 5")
	}

	e.ClearScrollback()
	if got := e.ScrollbackLen(); got != 0 {
		t.Fatalf("ScrollbackLen after ClearScrollback = %d, want 0", got)
	}
}

func TestIsAltScreen(t *testing.T) {
	e, err := New(20, 5)
	if err != nil {
		t.Fatalf("failed to create emulator: %v", err)
	}
	defer e.Close()

	if e.IsAltScreen() {
		t.Fatal("expected main screen initially")
	}

	writeLines(e, 8)
	before := e.ScrollbackLen()

	writeVT(e, "\x1b[?1049h")
	if !e.IsAltScreen() {
		t.Fatal("expected alt screen after DECSET 1049")
	}

	// Output on the alt screen must not grow the main screen's scrollback.
	writeLines(e, 20)
	if got := e.ScrollbackLen(); got != before {
		t.Errorf("ScrollbackLen changed on alt screen: got %d, want %d", got, before)
	}

	writeVT(e, "\x1b[?1049l")
	if e.IsAltScreen() {
		t.Fatal("expected main screen after DECRST 1049")
	}
}

func TestMouseReportingEnabled(t *testing.T) {
	modes := []int{9, 1000, 1001, 1002, 1003}
	for _, mode := range modes {
		t.Run(fmt.Sprintf("mode %d", mode), func(t *testing.T) {
			e, err := New(20, 5)
			if err != nil {
				t.Fatalf("failed to create emulator: %v", err)
			}
			defer e.Close()

			if e.MouseReportingEnabled() {
				t.Fatal("expected mouse reporting disabled initially")
			}
			writeVT(e, fmt.Sprintf("\x1b[?%dh", mode))
			if !e.MouseReportingEnabled() {
				t.Fatalf("expected mouse reporting enabled after DECSET %d", mode)
			}
			writeVT(e, fmt.Sprintf("\x1b[?%dl", mode))
			if e.MouseReportingEnabled() {
				t.Fatalf("expected mouse reporting disabled after DECRST %d", mode)
			}
		})
	}
}

func TestMouseReportingEnabledMultipleModes(t *testing.T) {
	e, err := New(20, 5)
	if err != nil {
		t.Fatalf("failed to create emulator: %v", err)
	}
	defer e.Close()

	// Applications commonly enable several modes at once.
	writeVT(e, "\x1b[?1000h\x1b[?1002h\x1b[?1006h")
	writeVT(e, "\x1b[?1002l")
	if !e.MouseReportingEnabled() {
		t.Fatal("expected mouse reporting still enabled while 1000 is set")
	}
	writeVT(e, "\x1b[?1000l")
	if e.MouseReportingEnabled() {
		t.Fatal("expected mouse reporting disabled once all tracking modes are reset")
	}
}

func TestMouseReportingClearedByFullReset(t *testing.T) {
	e, err := New(20, 5)
	if err != nil {
		t.Fatalf("failed to create emulator: %v", err)
	}
	defer e.Close()

	writeVT(e, "\x1b[?1000h\x1b[?1003h")
	if !e.MouseReportingEnabled() {
		t.Fatal("expected mouse reporting enabled")
	}

	// RIS re-applies default modes via setMode, which fires DisableMode.
	writeVT(e, "\x1bc")
	if e.MouseReportingEnabled() {
		t.Fatal("expected mouse reporting disabled after RIS (ESC c)")
	}
}

func TestMouseReportingIgnoresEncodingOnlyModes(t *testing.T) {
	e, err := New(20, 5)
	if err != nil {
		t.Fatalf("failed to create emulator: %v", err)
	}
	defer e.Close()

	// SGR encoding (1006) alone does not turn on mouse tracking, and
	// unrelated modes such as bracketed paste must not either.
	writeVT(e, "\x1b[?1006h\x1b[?2004h\x1b[?25l")
	if e.MouseReportingEnabled() {
		t.Fatal("expected encoding-only and unrelated modes to leave mouse reporting disabled")
	}
}

func TestMouseReportingViaPipe(t *testing.T) {
	pr, pw := io.Pipe()
	e, err := NewFromPipes(20, 5, pr, &testWriter{})
	if err != nil {
		t.Fatalf("NewFromPipes failed: %v", err)
	}
	defer e.Close()

	if _, err := pw.Write([]byte("\x1b[?1000h")); err != nil {
		t.Fatalf("pipe write failed: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !e.MouseReportingEnabled() {
		time.Sleep(10 * time.Millisecond)
	}
	if !e.MouseReportingEnabled() {
		t.Fatal("expected mouse reporting enabled after DECSET 1000 via pipe")
	}
}

// TestScrollbackConcurrentAccess reads scrollback while output streams in
// through the read loop. Run with -race to detect unsynchronised access.
func TestScrollbackConcurrentAccess(t *testing.T) {
	pr, pw := io.Pipe()
	e, err := NewFromPipes(20, 5, pr, &testWriter{})
	if err != nil {
		t.Fatalf("NewFromPipes failed: %v", err)
	}
	defer e.Close()

	const lines = 500
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		for i := range lines {
			if _, err := fmt.Fprintf(pw, "line %d\r\n", i); err != nil {
				return
			}
		}
	}()

	var wg sync.WaitGroup
	stop := make(chan struct{})
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				n := e.ScrollbackLen()
				_ = e.ScrollbackLine(n - 1)
				_ = e.ScrollbackRows(max(0, n-5), n)
				_ = e.IsAltScreen()
				_ = e.MouseReportingEnabled()
			}
		}()
	}

	<-writerDone
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && e.ScrollbackLen() < lines-4 {
		time.Sleep(10 * time.Millisecond)
	}
	close(stop)
	wg.Wait()

	if got := e.ScrollbackLen(); got != lines-4 {
		t.Fatalf("ScrollbackLen = %d, want %d", got, lines-4)
	}
}

func TestGetScreenReportsScrollbackLen(t *testing.T) {
	e, err := New(20, 5)
	if err != nil {
		t.Fatalf("failed to create emulator: %v", err)
	}
	defer e.Close()

	writeLines(e, 12)
	if got := e.GetScreen().ScrollbackLen; got != 8 {
		t.Fatalf("frame ScrollbackLen = %d, want 8", got)
	}
	// An undamaged frame still reports the current length.
	if got := e.GetScreen().ScrollbackLen; got != 8 {
		t.Fatalf("undamaged frame ScrollbackLen = %d, want 8", got)
	}
}
