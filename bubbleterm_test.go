package bubbleterm

import (
	"fmt"
	"io"
	"os/exec"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/taigrr/bubbleterm/emulator"
)

func TestNewWithPipes(t *testing.T) {
	// Create a pipe pair: we write ANSI output to pw, the emulator reads from pr
	pr, pw := io.Pipe()
	// Create a pipe for input: emulator writes to iw, we could read from ir
	ir, iw := io.Pipe()
	_ = ir

	model, err := NewWithPipes(80, 24, pr, iw)
	if err != nil {
		t.Fatalf("NewWithPipes failed: %v", err)
	}
	defer model.Close()

	// Write some text to the emulator's output
	go func() {
		pw.Write([]byte("Hello, pipes!\r\n"))
	}()

	// Give the read loop time to process
	time.Sleep(100 * time.Millisecond)

	// Read directly from the emulator's screen (the View() cache
	// is only updated via bubbletea message passing)
	frame := model.GetEmulator().GetScreen()
	combined := strings.Join(frame.Rows, "\n")
	if !strings.Contains(combined, "Hello, pipes!") {
		t.Errorf("expected screen to contain 'Hello, pipes!', got: %q", combined)
	}
}

func TestNewWithPipes_SendInput(t *testing.T) {
	pr, _ := io.Pipe()
	ir, iw := io.Pipe()

	model, err := NewWithPipes(80, 24, pr, iw)
	if err != nil {
		t.Fatalf("NewWithPipes failed: %v", err)
	}
	defer model.Close()

	// Send input through the model
	done := make(chan string, 1)
	go func() {
		buf := make([]byte, 256)
		n, _ := ir.Read(buf)
		done <- string(buf[:n])
	}()

	// Use the emulator's Write directly
	model.GetEmulator().Write([]byte("test input"))

	select {
	case got := <-done:
		if got != "test input" {
			t.Errorf("expected 'test input', got %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for input")
	}
}

func TestKeyToTerminalInput(t *testing.T) {
	tests := []struct {
		name     string
		msg      tea.KeyPressMsg
		expected string
	}{
		// Basic special keys
		{"enter", tea.KeyPressMsg{Code: tea.KeyEnter}, "\r"},
		{"tab", tea.KeyPressMsg{Code: tea.KeyTab}, "\t"},
		{"backspace", tea.KeyPressMsg{Code: tea.KeyBackspace}, "\x7f"},
		{"delete", tea.KeyPressMsg{Code: tea.KeyDelete}, "\x1b[3~"},
		{"escape", tea.KeyPressMsg{Code: tea.KeyEscape}, "\x1b"},
		{"space", tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}, " "},

		// Arrow keys
		{"up", tea.KeyPressMsg{Code: tea.KeyUp}, "\x1b[A"},
		{"down", tea.KeyPressMsg{Code: tea.KeyDown}, "\x1b[B"},
		{"right", tea.KeyPressMsg{Code: tea.KeyRight}, "\x1b[C"},
		{"left", tea.KeyPressMsg{Code: tea.KeyLeft}, "\x1b[D"},

		// Navigation
		{"home", tea.KeyPressMsg{Code: tea.KeyHome}, "\x1b[H"},
		{"end", tea.KeyPressMsg{Code: tea.KeyEnd}, "\x1b[F"},
		{"pageup", tea.KeyPressMsg{Code: tea.KeyPgUp}, "\x1b[5~"},
		{"pagedown", tea.KeyPressMsg{Code: tea.KeyPgDown}, "\x1b[6~"},
		{"insert", tea.KeyPressMsg{Code: tea.KeyInsert}, "\x1b[2~"},

		// Ctrl+letter (all 26)
		{"ctrl+a", tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl}, "\x01"},
		{"ctrl+b", tea.KeyPressMsg{Code: 'b', Mod: tea.ModCtrl}, "\x02"},
		{"ctrl+c", tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}, "\x03"},
		{"ctrl+d", tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl}, "\x04"},
		{"ctrl+e", tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl}, "\x05"},
		{"ctrl+f", tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl}, "\x06"},
		{"ctrl+g", tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl}, "\x07"},
		{"ctrl+h", tea.KeyPressMsg{Code: 'h', Mod: tea.ModCtrl}, "\x08"},
		{"ctrl+i", tea.KeyPressMsg{Code: 'i', Mod: tea.ModCtrl}, "\x09"},
		{"ctrl+j", tea.KeyPressMsg{Code: 'j', Mod: tea.ModCtrl}, "\x0a"},
		{"ctrl+k", tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl}, "\x0b"},
		{"ctrl+l", tea.KeyPressMsg{Code: 'l', Mod: tea.ModCtrl}, "\x0c"},
		{"ctrl+m", tea.KeyPressMsg{Code: 'm', Mod: tea.ModCtrl}, "\x0d"},
		{"ctrl+n", tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl}, "\x0e"},
		{"ctrl+o", tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl}, "\x0f"},
		{"ctrl+p", tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl}, "\x10"},
		{"ctrl+q", tea.KeyPressMsg{Code: 'q', Mod: tea.ModCtrl}, "\x11"},
		{"ctrl+r", tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl}, "\x12"},
		{"ctrl+s", tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}, "\x13"},
		{"ctrl+t", tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl}, "\x14"},
		{"ctrl+u", tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}, "\x15"},
		{"ctrl+v", tea.KeyPressMsg{Code: 'v', Mod: tea.ModCtrl}, "\x16"},
		{"ctrl+w", tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl}, "\x17"},
		{"ctrl+x", tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl}, "\x18"},
		{"ctrl+y", tea.KeyPressMsg{Code: 'y', Mod: tea.ModCtrl}, "\x19"},
		{"ctrl+z", tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl}, "\x1a"},

		// Ctrl+symbol
		{"ctrl+@", tea.KeyPressMsg{Code: '@', Mod: tea.ModCtrl}, "\x00"},
		{"ctrl+[", tea.KeyPressMsg{Code: '[', Mod: tea.ModCtrl}, "\x1b"},
		{"ctrl+\\", tea.KeyPressMsg{Code: '\\', Mod: tea.ModCtrl}, "\x1c"},
		{"ctrl+]", tea.KeyPressMsg{Code: ']', Mod: tea.ModCtrl}, "\x1d"},
		{"ctrl+^", tea.KeyPressMsg{Code: '^', Mod: tea.ModCtrl}, "\x1e"},
		{"ctrl+_", tea.KeyPressMsg{Code: '_', Mod: tea.ModCtrl}, "\x1f"},

		// Ctrl+alt+symbol (ESC prefix + the control byte)
		{"ctrl+alt+[", tea.KeyPressMsg{Code: '[', Mod: tea.ModCtrl | tea.ModAlt}, "\x1b\x1b"},
		{"ctrl+alt+\\", tea.KeyPressMsg{Code: '\\', Mod: tea.ModCtrl | tea.ModAlt}, "\x1b\x1c"},

		// Function keys
		{"f1", tea.KeyPressMsg{Code: tea.KeyF1}, "\x1bOP"},
		{"f2", tea.KeyPressMsg{Code: tea.KeyF2}, "\x1bOQ"},
		{"f3", tea.KeyPressMsg{Code: tea.KeyF3}, "\x1bOR"},
		{"f4", tea.KeyPressMsg{Code: tea.KeyF4}, "\x1bOS"},
		{"f5", tea.KeyPressMsg{Code: tea.KeyF5}, "\x1b[15~"},
		{"f6", tea.KeyPressMsg{Code: tea.KeyF6}, "\x1b[17~"},
		{"f7", tea.KeyPressMsg{Code: tea.KeyF7}, "\x1b[18~"},
		{"f8", tea.KeyPressMsg{Code: tea.KeyF8}, "\x1b[19~"},
		{"f9", tea.KeyPressMsg{Code: tea.KeyF9}, "\x1b[20~"},
		{"f10", tea.KeyPressMsg{Code: tea.KeyF10}, "\x1b[21~"},
		{"f11", tea.KeyPressMsg{Code: tea.KeyF11}, "\x1b[23~"},
		{"f12", tea.KeyPressMsg{Code: tea.KeyF12}, "\x1b[24~"},

		// Printable characters
		{"letter a", tea.KeyPressMsg{Code: 'a', Text: "a"}, "a"},
		{"letter z", tea.KeyPressMsg{Code: 'z', Text: "z"}, "z"},
		{"digit 5", tea.KeyPressMsg{Code: '5', Text: "5"}, "5"},

		// Modified enter (previously dropped)
		{"shift+enter", tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift}, "\x0a"},
		{"ctrl+enter", tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModCtrl}, "\x0a"},
		{"alt+enter", tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt}, "\x1b\x0a"},

		// Modified tab
		{"shift+tab", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}, "\x1b[Z"},

		// Modified backspace
		{"alt+backspace", tea.KeyPressMsg{Code: tea.KeyBackspace, Mod: tea.ModAlt}, "\x1b\x7f"},
		{"ctrl+backspace", tea.KeyPressMsg{Code: tea.KeyBackspace, Mod: tea.ModCtrl}, "\x08"},

		// Modified arrows (xterm modifier parameter encoding)
		{"shift+up", tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModShift}, "\x1b[1;2A"},
		{"alt+up", tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModAlt}, "\x1b[1;3A"},
		{"ctrl+up", tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModCtrl}, "\x1b[1;5A"},
		{"ctrl+shift+up", tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModCtrl | tea.ModShift}, "\x1b[1;6A"},
		{"shift+right", tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift}, "\x1b[1;2C"},
		{"ctrl+left", tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModCtrl}, "\x1b[1;5D"},
		{"shift+home", tea.KeyPressMsg{Code: tea.KeyHome, Mod: tea.ModShift}, "\x1b[1;2H"},
		{"shift+end", tea.KeyPressMsg{Code: tea.KeyEnd, Mod: tea.ModShift}, "\x1b[1;2F"},

		// Modified tilde keys
		{"shift+delete", tea.KeyPressMsg{Code: tea.KeyDelete, Mod: tea.ModShift}, "\x1b[3;2~"},
		{"ctrl+pgup", tea.KeyPressMsg{Code: tea.KeyPgUp, Mod: tea.ModCtrl}, "\x1b[5;5~"},

		// Modified function keys
		{"shift+f1", tea.KeyPressMsg{Code: tea.KeyF1, Mod: tea.ModShift}, "\x1b[1;2P"},
		{"ctrl+f5", tea.KeyPressMsg{Code: tea.KeyF5, Mod: tea.ModCtrl}, "\x1b[15;5~"},

		// Alt+letter (with Text set by parser)
		{"alt+a", tea.KeyPressMsg{Code: 'a', Text: "a", Mod: tea.ModAlt}, "\x1ba"},
		{"alt+z", tea.KeyPressMsg{Code: 'z', Text: "z", Mod: tea.ModAlt}, "\x1bz"},

		// Alt+letter (without Text, fallback path)
		{"alt+a no text", tea.KeyPressMsg{Code: 'a', Mod: tea.ModAlt}, "\x1ba"},

		// Ctrl+alt+letter
		{"ctrl+alt+a", tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl | tea.ModAlt}, "\x1b\x01"},
		{"ctrl+alt+c", tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl | tea.ModAlt}, "\x1b\x03"},

		// Ctrl+space
		{"ctrl+space", tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl}, "\x00"},

		// Ctrl+alt+space
		{"ctrl+alt+space", tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl | tea.ModAlt}, "\x1b\x00"},

		// Alt+space
		{"alt+space", tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModAlt}, "\x1b "},

		// Shift+letter producing uppercase via Text field
		{"shift+a", tea.KeyPressMsg{Code: 'a', Text: "A", Mod: tea.ModShift}, "A"},

		// Modified tab
		{"alt+tab", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModAlt}, "\t"},

		// Printable Code with no Text set (fallback path)
		{"plain rune no text", tea.KeyPressMsg{Code: 'a'}, "a"},

		// Ctrl + unmapped symbol falls through to the printable rune
		{"ctrl+unmapped symbol", tea.KeyPressMsg{Code: '!', Mod: tea.ModCtrl}, "!"},

		// Unknown key returns empty string
		{"unknown key", tea.KeyPressMsg{Code: tea.KeyF13}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := keyToTerminalInput(tt.msg)
			if got != tt.expected {
				t.Errorf("keyToTerminalInput(%q) = %q, want %q", tt.msg.String(), got, tt.expected)
			}
		})
	}
}

func TestNew(t *testing.T) {
	model, err := New(80, 24)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer model.Close()

	view := model.View()
	if view.Content == "" {
		t.Error("expected non-empty initial view")
	}
}

func TestNewWithCommandStartsProcess(t *testing.T) {
	model, err := NewWithCommand(80, 24, exec.Command("sh", "-c", "printf 'started via command'"))
	if err != nil {
		t.Fatalf("NewWithCommand failed: %v", err)
	}
	defer model.Close()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		frame := model.GetEmulator().GetScreen()
		if strings.Contains(strings.Join(frame.Rows, "\n"), "started via command") {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}

	frame := model.GetEmulator().GetScreen()
	t.Fatalf("expected started command output, got %q", strings.Join(frame.Rows, "\n"))
}

func TestModelFocusAndBlur(t *testing.T) {
	model, err := New(80, 24)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer model.Close()

	if !model.Focused() {
		t.Fatal("expected new model to start focused")
	}

	model.Blur()
	if model.Focused() {
		t.Fatal("expected model to be blurred")
	}

	model.Focus()
	if !model.Focused() {
		t.Fatal("expected model to be focused after Focus()")
	}
}

func TestModelInitReturnsTerminalOutputMsg(t *testing.T) {
	model, err := New(80, 24)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer model.Close()

	msg := model.Init()()
	outputMsg, ok := msg.(terminalOutputMsg)
	if !ok {
		t.Fatalf("expected terminalOutputMsg, got %T", msg)
	}
	if outputMsg.EmulatorID != model.GetEmulator().ID() {
		t.Fatalf("expected emulator ID %q, got %q", model.GetEmulator().ID(), outputMsg.EmulatorID)
	}
	if len(outputMsg.Frame.Rows) != 24 {
		t.Fatalf("expected 24 rows, got %d", len(outputMsg.Frame.Rows))
	}
}

func TestModelUpdateIgnoresKeyboardWhenBlurred(t *testing.T) {
	pr, _ := io.Pipe()
	ir, iw := io.Pipe()

	model, err := NewWithPipes(80, 24, pr, iw)
	if err != nil {
		t.Fatalf("NewWithPipes failed: %v", err)
	}
	defer model.Close()
	model.Blur()

	updated, cmd := model.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if updated != model {
		t.Fatal("expected Update to return same model pointer")
	}
	if cmd != nil {
		t.Fatal("expected no command when model is blurred")
	}

	select {
	case <-time.After(50 * time.Millisecond):
	case <-func() chan struct{} {
		done := make(chan struct{}, 1)
		go func() {
			buf := make([]byte, 1)
			_, _ = ir.Read(buf)
			done <- struct{}{}
		}()
		return done
	}():
		t.Fatal("unexpected input sent while blurred")
	}
}

func TestModelUpdateProcessesTerminalOutputAndView(t *testing.T) {
	model, err := New(80, 24)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer model.Close()

	frame := emulator.EmittedFrame{
		Rows:   []string{"hello", "world"},
		Damage: []emulator.LineDamage{{Row: 0, X1: 0, X2: 5, Reason: emulator.CRText}},
	}

	updated, cmd := model.Update(terminalOutputMsg{Frame: frame, EmulatorID: model.GetEmulator().ID()})
	if updated != model {
		t.Fatal("expected Update to return same model pointer")
	}
	if cmd == nil {
		t.Fatal("expected autopoll command after terminal output")
	}
	if got := model.View().Content; !strings.Contains(got, "hello\nworld") {
		t.Fatalf("expected cached view to contain updated rows, got %q", got)
	}
}

func TestModelUpdateSkipsUndamagedFrameWithoutMutatingView(t *testing.T) {
	model, err := New(80, 24)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer model.Close()

	initialView := model.View().Content
	updated, cmd := model.Update(terminalOutputMsg{
		EmulatorID: model.GetEmulator().ID(),
		Frame:      emulator.EmittedFrame{Rows: []string{"ignored"}},
	})
	if updated != model {
		t.Fatal("expected Update to return same model pointer")
	}
	// The blocking auto-poll loop owns polling continuity and only emits
	// damaged frames, so an undamaged frame must NOT spawn another poll
	// command (doing so would accumulate blocked goroutines).
	if cmd != nil {
		t.Fatal("expected no follow-up poll command for an undamaged frame")
	}
	if got := model.View().Content; got != initialView {
		t.Fatalf("expected view to stay unchanged, got %q", got)
	}
}

func TestModelUpdateIgnoresMessagesFromOtherEmulator(t *testing.T) {
	model, err := New(80, 24)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer model.Close()

	initial := model.View().Content
	updated, cmd := model.Update(terminalOutputMsg{
		EmulatorID: "someone-else",
		Frame: emulator.EmittedFrame{
			Rows:   []string{"changed"},
			Damage: []emulator.LineDamage{{Row: 0, X1: 0, X2: 7, Reason: emulator.CRText}},
		},
	})
	if updated != model {
		t.Fatal("expected Update to return same model pointer")
	}
	if cmd != nil {
		t.Fatal("expected no command for other emulator messages")
	}
	if got := model.View().Content; got != initial {
		t.Fatalf("expected view to stay unchanged, got %q", got)
	}
}

func TestModelResizeUpdatesDimensions(t *testing.T) {
	model, err := New(80, 24)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer model.Close()

	cmd := model.Resize(50, 12)
	if model.width != 50 || model.height != 12 {
		t.Fatalf("expected model dimensions 50x12, got %dx%d", model.width, model.height)
	}
	if cmd == nil {
		t.Fatal("expected resize command")
	}

	msg := cmd()
	if _, ok := msg.(terminalErrorMsg); ok {
		t.Fatalf("unexpected resize error: %+v", msg)
	}

	frame := model.GetEmulator().GetScreen()
	if len(frame.Rows) != 12 {
		t.Fatalf("expected 12 rows after resize, got %d", len(frame.Rows))
	}
}

func TestResizeTerminalPassesFullWidth(t *testing.T) {
	model, err := New(80, 24)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer model.Close()

	// Send a WindowSizeMsg through Update, which calls resizeTerminal.
	// Before the fix, resizeTerminal subtracted 2 from width, so a
	// 40-wide message would resize the emulator to 38.
	_, cmd := model.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	if cmd == nil {
		t.Fatal("expected resize command from WindowSizeMsg")
	}

	// Execute the command to apply the resize
	msg := cmd()
	if errMsg, ok := msg.(terminalErrorMsg); ok {
		t.Fatalf("resize error: %v", errMsg.Err)
	}

	// The emulator should have the full width (40), not width-2 (38).
	// GetScreen row count reflects the emulator's height, and each row
	// is padded to the emulator's width using ansi.StringWidth.
	frame := model.GetEmulator().GetScreen()
	if len(frame.Rows) != 10 {
		t.Fatalf("expected 10 rows, got %d", len(frame.Rows))
	}
	// Use ansi.StringWidth to measure visible width, ignoring ANSI codes
	rowWidth := ansi.StringWidth(frame.Rows[0])
	if rowWidth != 40 {
		t.Fatalf("expected visible row width 40, got %d", rowWidth)
	}
}

func TestModelUpdateWindowSizeNoopWhenUnchanged(t *testing.T) {
	model, err := New(80, 24)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer model.Close()

	updated, cmd := model.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	if updated != model {
		t.Fatal("expected Update to return same model pointer")
	}
	if cmd != nil {
		t.Fatal("expected no resize command when size is unchanged")
	}
}

func TestStartCommandCmdReturnsStartCommandMsg(t *testing.T) {
	model, err := New(80, 24)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer model.Close()

	cmd := exec.Command("true")
	msg := model.StartCommand(cmd)()
	startMsg, ok := msg.(startCommandMsg)
	if !ok {
		t.Fatalf("expected startCommandMsg, got %T", msg)
	}
	if startMsg.Cmd != cmd {
		t.Fatal("expected start command message to hold original command")
	}
	if startMsg.EmulatorID != model.GetEmulator().ID() {
		t.Fatalf("expected emulator ID %q, got %q", model.GetEmulator().ID(), startMsg.EmulatorID)
	}
}

func TestModelUpdateKeyMsgSendsTranslatedInput(t *testing.T) {
	pr, _ := io.Pipe()
	ir, iw := io.Pipe()

	model, err := NewWithPipes(80, 24, pr, iw)
	if err != nil {
		t.Fatalf("NewWithPipes failed: %v", err)
	}
	defer model.Close()

	_, cmd := model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected command for translated key input")
	}

	done := make(chan string, 1)
	go func() {
		buf := make([]byte, 8)
		n, _ := ir.Read(buf)
		done <- string(buf[:n])
	}()

	msg := cmd()
	if msg != nil {
		t.Fatalf("expected nil message for successful sendInput, got %T", msg)
	}

	select {
	case got := <-done:
		if got != "\r" {
			t.Fatalf("expected carriage return, got %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for translated input")
	}
}

func TestModelSendInputCmdWritesToPipe(t *testing.T) {
	pr, _ := io.Pipe()
	ir, iw := io.Pipe()

	model, err := NewWithPipes(80, 24, pr, iw)
	if err != nil {
		t.Fatalf("NewWithPipes failed: %v", err)
	}
	defer model.Close()

	done := make(chan string, 1)
	go func() {
		buf := make([]byte, 16)
		n, _ := ir.Read(buf)
		done <- string(buf[:n])
	}()

	msg := model.SendInput("hello")()
	if msg != nil {
		t.Fatalf("expected nil message for successful sendInput, got %T", msg)
	}

	select {
	case got := <-done:
		if got != "hello" {
			t.Fatalf("expected %q, got %q", "hello", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for model SendInput output")
	}
}

func TestModelUpdateMouseMsgReturnsSendCommand(t *testing.T) {
	pr, _ := io.Pipe()
	_, iw := io.Pipe()

	model, err := NewWithPipes(80, 24, pr, iw)
	if err != nil {
		t.Fatalf("NewWithPipes failed: %v", err)
	}
	defer model.Close()

	updated, cmd := model.Update(translatedMouseMsg{
		EmulatorID:  model.GetEmulator().ID(),
		OriginalMsg: tea.MouseMotionMsg{},
		X:           4,
		Y:           7,
	})
	if updated != model {
		t.Fatal("expected Update to return same model pointer")
	}
	if cmd == nil {
		t.Fatal("expected sendMouseEvent command")
	}
	if msg := cmd(); msg != nil {
		t.Fatalf("expected nil message for successful mouse send, got %T", msg)
	}
}

func TestModelUpdateHandlesMouseWheelMsg(t *testing.T) {
	pr, pw := io.Pipe()

	// Input must be drained: once mouse reporting is on, the wheel produces
	// real escape sequences that are forwarded to the application.
	model, err := NewWithPipes(80, 24, pr, discardWriteCloser{})
	if err != nil {
		t.Fatalf("NewWithPipes failed: %v", err)
	}
	defer model.Close()

	// With mouse tracking enabled by the application, MouseWheelMsg must be
	// forwarded as a command (not be silently dropped or used for scrolling).
	enableMouseReporting(t, model, pw)

	_, cmd := model.Update(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelUp})
	if cmd == nil {
		t.Fatal("expected a command from MouseWheelMsg, got nil")
	}
	// Executing the command must not surface an error message.
	if msg := cmd(); msg != nil {
		if errMsg, ok := msg.(terminalErrorMsg); ok {
			t.Fatalf("wheel-up command returned error: %v", errMsg.Err)
		}
	}

	_, cmd = model.Update(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelDown})
	if cmd == nil {
		t.Fatal("expected a command from MouseWheelMsg (down), got nil")
	}
	if msg := cmd(); msg != nil {
		if errMsg, ok := msg.(terminalErrorMsg); ok {
			t.Fatalf("wheel-down command returned error: %v", errMsg.Err)
		}
	}
}

func TestModelUpdateIgnoresMouseWheelWhenBlurred(t *testing.T) {
	pr, _ := io.Pipe()
	_, iw := io.Pipe()

	model, err := NewWithPipes(80, 24, pr, iw)
	if err != nil {
		t.Fatalf("NewWithPipes failed: %v", err)
	}
	defer model.Close()
	model.Blur()

	_, cmd := model.Update(tea.MouseWheelMsg{X: 5, Y: 5, Button: tea.MouseWheelUp})
	if cmd != nil {
		t.Fatal("expected no command when model is blurred")
	}
}

func TestModelUpdateTranslatedMouseIgnoresWrongEmulatorAndUnknownMessage(t *testing.T) {
	pr, _ := io.Pipe()
	_, iw := io.Pipe()

	model, err := NewWithPipes(80, 24, pr, iw)
	if err != nil {
		t.Fatalf("NewWithPipes failed: %v", err)
	}
	defer model.Close()

	cases := []translatedMouseMsg{
		{EmulatorID: "someone-else", OriginalMsg: tea.MouseMotionMsg{}, X: 1, Y: 2},
		{EmulatorID: model.GetEmulator().ID(), OriginalMsg: tea.WindowSizeMsg{}, X: 1, Y: 2},
	}

	for _, msg := range cases {
		updated, cmd := model.Update(msg)
		if updated != model {
			t.Fatal("expected Update to return same model pointer")
		}
		if cmd != nil {
			t.Fatalf("expected no command for translated mouse message %+v", msg)
		}
	}
}

func TestModelUpdateHandlesTranslatedMouseWheelMsg(t *testing.T) {
	pr, pw := io.Pipe()

	// Input must be drained: once mouse reporting is on, the wheel produces
	// real escape sequences that are forwarded to the application.
	model, err := NewWithPipes(80, 24, pr, discardWriteCloser{})
	if err != nil {
		t.Fatalf("NewWithPipes failed: %v", err)
	}
	defer model.Close()
	enableMouseReporting(t, model, pw)

	msg := translatedMouseMsg{
		EmulatorID:  model.emulator.ID(),
		X:           10,
		Y:           10,
		OriginalMsg: tea.MouseWheelMsg{X: 15, Y: 15, Button: tea.MouseWheelDown},
	}
	_, cmd := model.Update(msg)
	if cmd == nil {
		t.Fatal("expected a command from translated MouseWheelMsg, got nil")
	}
}

func TestModelUpdateTerminalReturnsPollCommand(t *testing.T) {
	model, err := New(80, 24)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer model.Close()

	cmd := model.UpdateTerminal()
	if cmd == nil {
		t.Fatal("expected poll command from UpdateTerminal")
	}

	msg := cmd()
	outputMsg, ok := msg.(terminalOutputMsg)
	if !ok {
		t.Fatalf("expected terminalOutputMsg, got %T", msg)
	}
	if outputMsg.EmulatorID != model.GetEmulator().ID() {
		t.Fatalf("expected emulator ID %q, got %q", model.GetEmulator().ID(), outputMsg.EmulatorID)
	}
}

func TestModelUpdateTerminalOutputHonorsAutoPoll(t *testing.T) {
	model, err := New(80, 24)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer model.Close()
	model.SetAutoPoll(false)

	frame := emulator.EmittedFrame{
		Rows:   []string{"updated"},
		Damage: []emulator.LineDamage{{Row: 0, X1: 0, X2: 7, Reason: emulator.CRText}},
	}

	updated, cmd := model.Update(terminalOutputMsg{Frame: frame, EmulatorID: model.GetEmulator().ID()})
	if updated != model {
		t.Fatal("expected Update to return same model pointer")
	}
	if cmd != nil {
		t.Fatal("expected no auto-poll command when auto-poll is disabled")
	}
	if got := model.View().Content; !strings.Contains(got, "updated") {
		t.Fatalf("expected cached view to include updated frame, got %q", got)
	}
}

func TestModelViewReturnsTerminalError(t *testing.T) {
	model, err := New(80, 24)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer model.Close()

	expectedErr := exec.ErrNotFound
	updated, cmd := model.Update(terminalErrorMsg{Err: expectedErr, EmulatorID: model.GetEmulator().ID()})
	if updated != model {
		t.Fatal("expected Update to return same model pointer")
	}
	if cmd != nil {
		t.Fatal("expected no command for terminal error")
	}
	if got := model.View().Content; got != "Terminal error: executable file not found in $PATH" {
		t.Fatalf("unexpected error view: %q", got)
	}
}

func TestPollTerminalBlocksUntilDamage(t *testing.T) {
	pr, pw := io.Pipe()
	_, iw := io.Pipe()

	model, err := NewWithPipes(10, 5, pr, iw)
	if err != nil {
		t.Fatalf("NewWithPipes failed: %v", err)
	}
	defer model.Close()

	// Consume initial damage so the emulator is in a clean state.
	initMsg := model.Init()()
	if _, ok := initMsg.(terminalOutputMsg); !ok {
		t.Fatalf("expected terminalOutputMsg from Init, got %T", initMsg)
	}

	// Start polling — should block because no new data has arrived.
	cmd := pollTerminal(model.emulator)
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()

	select {
	case msg := <-done:
		t.Fatalf("pollTerminal returned without new data: %T", msg)
	case <-time.After(50 * time.Millisecond):
		// Expected: still blocking.
	}

	// Write data through the pipe to trigger damage.
	if _, err := pw.Write([]byte("hello")); err != nil {
		t.Fatalf("pipe write failed: %v", err)
	}

	select {
	case msg := <-done:
		outputMsg, ok := msg.(terminalOutputMsg)
		if !ok {
			t.Fatalf("expected terminalOutputMsg, got %T", msg)
		}
		if len(outputMsg.Frame.Damage) == 0 {
			t.Fatal("expected damage in returned frame")
		}
		combined := strings.Join(outputMsg.Frame.Rows, "")
		if !strings.Contains(combined, "hello") {
			t.Errorf("expected 'hello' in frame rows, got: %q", combined)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pollTerminal did not return after data was written")
	}
}

func TestCloseNilEmulator(t *testing.T) {
	model := &Model{}
	if err := model.Close(); err != nil {
		t.Fatalf("expected nil error closing model without emulator, got %v", err)
	}
}

// TestPollLatency measures the time between writing data and pollTerminal
// returning the damaged frame. With the old timer-based approach this was
// bounded by pollInterval (8ms); with the channel-based approach it should
// be under 1ms on average.
func TestPollLatency(t *testing.T) {
	pr, pw := io.Pipe()
	_, iw := io.Pipe()

	model, err := NewWithPipes(80, 24, pr, iw)
	if err != nil {
		t.Fatalf("NewWithPipes failed: %v", err)
	}
	defer model.Close()

	// Consume initial damage.
	if msg := model.Init()(); msg == nil {
		t.Fatal("expected initial frame")
	}

	const iterations = 50
	var total time.Duration

	for i := 0; i < iterations; i++ {
		cmd := pollTerminal(model.emulator)
		done := make(chan tea.Msg, 1)
		go func() { done <- cmd() }()

		// Let the goroutine enter the select before writing.
		time.Sleep(1 * time.Millisecond)

		start := time.Now()
		if _, err := pw.Write([]byte("x")); err != nil {
			t.Fatalf("write failed: %v", err)
		}

		select {
		case msg := <-done:
			elapsed := time.Since(start)
			total += elapsed
			if _, ok := msg.(terminalOutputMsg); !ok {
				t.Fatalf("expected terminalOutputMsg, got %T", msg)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("pollTerminal did not return after write")
		}

		// Consume the damage so next iteration starts clean.
		model.emulator.GetScreen()
	}

	avg := total / iterations
	t.Logf("average poll latency over %d iterations: %v", iterations, avg)

	// The old 8ms timer would produce an average latency of ~4ms (uniform
	// distribution over [0, 8ms]). With the channel-based approach, latency
	// should be well under 1ms in normal runs. Race instrumentation adds enough
	// scheduling overhead to make a sub-timer threshold flaky in CI, so keep the
	// strict threshold for normal runs and only loosen it under -race.
	threshold := 3 * time.Millisecond
	if raceDetectorEnabled {
		threshold = 10 * time.Millisecond
	}
	if avg > threshold {
		t.Errorf("average latency %v exceeds %v threshold; channel notification may not be working", avg, threshold)
	}
}

// discardWriteCloser accepts and drops all input sent to the terminal, so
// commands that write input never block.
type discardWriteCloser struct{}

func (discardWriteCloser) Write(p []byte) (int, error) { return len(p), nil }
func (discardWriteCloser) Close() error                { return nil }

// newScrollTestModel returns a 20x5 model backed by a pipe, plus the writer
// used to feed it program output.
func newScrollTestModel(t *testing.T) (*Model, *io.PipeWriter) {
	t.Helper()
	pr, pw := io.Pipe()
	model, err := NewWithPipes(20, 5, pr, discardWriteCloser{})
	if err != nil {
		t.Fatalf("NewWithPipes failed: %v", err)
	}
	t.Cleanup(func() {
		model.Close()
		pw.Close()
	})
	return model, pw
}

// waitFor polls cond until it is true or a timeout elapses.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// feedOutput writes program output, waits until ready reports the emulator
// has processed it, and then delivers the resulting frame to the model the
// same way the poll loop does.
func feedOutput(t *testing.T, model *Model, pw *io.PipeWriter, data string, what string, ready func() bool) {
	t.Helper()
	if _, err := pw.Write([]byte(data)); err != nil {
		t.Fatalf("pipe write failed: %v", err)
	}
	waitFor(t, what, ready)
	frame := model.GetEmulator().GetScreen()
	model.Update(terminalOutputMsg{Frame: frame, EmulatorID: model.GetEmulator().ID()})
}

// feedLines writes numbered lines "line <from>" .. "line <to-1>", each
// followed by CRLF, and waits until the scrollback holds wantScrollback lines.
func feedLines(t *testing.T, model *Model, pw *io.PipeWriter, from, to, wantScrollback int) {
	t.Helper()
	var b strings.Builder
	for i := from; i < to; i++ {
		fmt.Fprintf(&b, "line %d\r\n", i)
	}
	emu := model.GetEmulator()
	feedOutput(t, model, pw, b.String(), fmt.Sprintf("scrollback of %d lines", wantScrollback), func() bool {
		return emu.ScrollbackLen() == wantScrollback
	})
}

func enableMouseReporting(t *testing.T, model *Model, pw *io.PipeWriter) {
	t.Helper()
	emu := model.GetEmulator()
	feedOutput(t, model, pw, "\x1b[?1000h", "mouse reporting", emu.MouseReportingEnabled)
}

// viewLines returns the plain-text rows of the model's view with trailing
// padding removed.
func viewLines(model *Model) []string {
	lines := strings.Split(ansi.Strip(model.View().Content), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return lines
}

func assertView(t *testing.T, model *Model, want ...string) {
	t.Helper()
	got := viewLines(model)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("view rows = %q, want %q", got, want)
	}
}

func wheel(button tea.MouseButton) tea.MouseWheelMsg {
	return tea.MouseWheelMsg{X: 1, Y: 1, Button: button}
}

func TestModelWheelScrollsScrollback(t *testing.T) {
	model, pw := newScrollTestModel(t)
	// 12 lines on a 5-row screen: lines 0-7 scroll into history, the screen
	// shows lines 8-11 and a blank cursor row.
	feedLines(t, model, pw, 0, 12, 8)
	assertView(t, model, "line 8", "line 9", "line 10", "line 11", "")

	_, cmd := model.Update(wheel(tea.MouseWheelUp))
	if cmd != nil {
		t.Fatal("expected no command when wheel scrolls history")
	}
	if got := model.ScrollOffset(); got != wheelScrollLines {
		t.Fatalf("ScrollOffset = %d, want %d", got, wheelScrollLines)
	}
	assertView(t, model, "line 5", "line 6", "line 7", "line 8", "line 9")

	_, cmd = model.Update(wheel(tea.MouseWheelDown))
	if cmd != nil {
		t.Fatal("expected no command when wheel scrolls history")
	}
	if got := model.ScrollOffset(); got != 0 {
		t.Fatalf("ScrollOffset = %d, want 0", got)
	}
	assertView(t, model, "line 8", "line 9", "line 10", "line 11", "")
}

func TestModelWheelScrollClampsToHistory(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)

	for range 10 {
		model.Update(wheel(tea.MouseWheelUp))
	}
	if got := model.ScrollOffset(); got != 8 {
		t.Fatalf("ScrollOffset = %d, want 8 (clamped to scrollback length)", got)
	}
	assertView(t, model, "line 0", "line 1", "line 2", "line 3", "line 4")

	for range 10 {
		model.Update(wheel(tea.MouseWheelDown))
	}
	if got := model.ScrollOffset(); got != 0 {
		t.Fatalf("ScrollOffset = %d, want 0 (clamped to live screen)", got)
	}
}

func TestModelWheelWithoutScrollbackStaysLive(t *testing.T) {
	model, pw := newScrollTestModel(t)
	emu := model.GetEmulator()
	feedOutput(t, model, pw, "hello\r\n", "output", func() bool {
		return emu.GetCells()[0][0].Content == "h"
	})

	_, cmd := model.Update(wheel(tea.MouseWheelUp))
	if cmd != nil {
		t.Fatal("expected no command for wheel in a plain shell")
	}
	if got := model.ScrollOffset(); got != 0 {
		t.Fatalf("ScrollOffset = %d, want 0 with empty scrollback", got)
	}
}

func TestModelTranslatedWheelScrollsScrollback(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)

	_, cmd := model.Update(translatedMouseMsg{
		EmulatorID:  model.GetEmulator().ID(),
		OriginalMsg: wheel(tea.MouseWheelUp),
		X:           2,
		Y:           2,
	})
	if cmd != nil {
		t.Fatal("expected no command when translated wheel scrolls history")
	}
	if got := model.ScrollOffset(); got != wheelScrollLines {
		t.Fatalf("ScrollOffset = %d, want %d", got, wheelScrollLines)
	}
}

func TestModelWheelForwardedWhenMouseReportingEnabled(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)
	enableMouseReporting(t, model, pw)

	_, cmd := model.Update(wheel(tea.MouseWheelUp))
	if cmd == nil {
		t.Fatal("expected wheel to be forwarded to the application")
	}
	if got := model.ScrollOffset(); got != 0 {
		t.Fatalf("ScrollOffset = %d, want 0 when mouse reporting is enabled", got)
	}
}

func TestModelWheelForwardedOnAltScreen(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)
	emu := model.GetEmulator()
	feedOutput(t, model, pw, "\x1b[?1049h", "alt screen", emu.IsAltScreen)

	_, cmd := model.Update(wheel(tea.MouseWheelUp))
	if cmd == nil {
		t.Fatal("expected wheel to be forwarded on the alternate screen")
	}
	if got := model.ScrollOffset(); got != 0 {
		t.Fatalf("ScrollOffset = %d, want 0 on the alternate screen", got)
	}
}

func TestModelEnteringAltScreenResetsScroll(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)
	model.Update(wheel(tea.MouseWheelUp))
	if model.ScrollOffset() == 0 {
		t.Fatal("expected model to be scrolled back")
	}

	emu := model.GetEmulator()
	feedOutput(t, model, pw, "\x1b[?1049hALT", "alt screen", emu.IsAltScreen)

	if got := model.ScrollOffset(); got != 0 {
		t.Fatalf("ScrollOffset = %d, want 0 after entering alt screen", got)
	}
	if got := viewLines(model)[0]; got != "ALT" {
		t.Fatalf("first view row = %q, want alt screen content %q", got, "ALT")
	}
}

func TestModelKeyPressResetsScroll(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)
	model.Update(wheel(tea.MouseWheelUp))
	if model.ScrollOffset() == 0 {
		t.Fatal("expected model to be scrolled back")
	}

	_, cmd := model.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if cmd == nil {
		t.Fatal("expected key press to still be sent to the terminal")
	}
	if got := model.ScrollOffset(); got != 0 {
		t.Fatalf("ScrollOffset = %d, want 0 after key press", got)
	}
	assertView(t, model, "line 8", "line 9", "line 10", "line 11", "")
}

func TestModelKeyPressWhenBlurredKeepsScroll(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)
	model.Update(wheel(tea.MouseWheelUp))
	model.Blur()

	model.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
	if got := model.ScrollOffset(); got != wheelScrollLines {
		t.Fatalf("ScrollOffset = %d, want %d (blurred key press is ignored)", got, wheelScrollLines)
	}
}

func TestModelSendInputResetsScroll(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)
	model.ScrollUp(4)

	if cmd := model.SendInput("ls\r"); cmd == nil {
		t.Fatal("expected SendInput command")
	}
	if got := model.ScrollOffset(); got != 0 {
		t.Fatalf("ScrollOffset = %d, want 0 after SendInput", got)
	}
}

func TestModelScrollOffsetAnchoredOnNewOutput(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)
	model.Update(wheel(tea.MouseWheelUp))
	assertView(t, model, "line 5", "line 6", "line 7", "line 8", "line 9")

	// Two more lines push "line 8" and "line 9" into the scrollback. The
	// scrolled view must stay on the same content instead of following.
	feedLines(t, model, pw, 12, 14, 10)

	if got := model.ScrollOffset(); got != wheelScrollLines+2 {
		t.Fatalf("ScrollOffset = %d, want %d", got, wheelScrollLines+2)
	}
	assertView(t, model, "line 5", "line 6", "line 7", "line 8", "line 9")

	// Returning to live shows the newest output.
	model.ResetScroll()
	assertView(t, model, "line 10", "line 11", "line 12", "line 13", "")
}

func TestModelLiveViewFollowsNewOutput(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)
	feedLines(t, model, pw, 12, 14, 10)

	if got := model.ScrollOffset(); got != 0 {
		t.Fatalf("ScrollOffset = %d, want 0 while live", got)
	}
	assertView(t, model, "line 10", "line 11", "line 12", "line 13", "")
}

func TestModelScrollUpDownAPI(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)

	model.ScrollUp(6)
	if got := model.ScrollOffset(); got != 6 {
		t.Fatalf("ScrollOffset after ScrollUp(6) = %d, want 6", got)
	}
	// Scrolled further back than the screen height: the view shows history
	// only.
	assertView(t, model, "line 2", "line 3", "line 4", "line 5", "line 6")

	model.ScrollDown(2)
	if got := model.ScrollOffset(); got != 4 {
		t.Fatalf("ScrollOffset after ScrollDown(2) = %d, want 4", got)
	}

	model.ScrollUp(100)
	if got := model.ScrollOffset(); got != 8 {
		t.Fatalf("ScrollOffset after ScrollUp(100) = %d, want 8", got)
	}

	model.ResetScroll()
	if got := model.ScrollOffset(); got != 0 {
		t.Fatalf("ScrollOffset after ResetScroll = %d, want 0", got)
	}
}

func TestModelResizeResetsScroll(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)
	model.ScrollUp(3)

	model.Update(tea.WindowSizeMsg{Width: 30, Height: 6})
	if got := model.ScrollOffset(); got != 0 {
		t.Fatalf("ScrollOffset after resize = %d, want 0", got)
	}
}

func TestModelScrolledViewHasScreenHeight(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)

	for offset := 1; offset <= 8; offset++ {
		model.ScrollUp(1)
		if got := len(strings.Split(model.View().Content, "\n")); got != 5 {
			t.Fatalf("offset %d: view has %d rows, want 5", offset, got)
		}
	}
}

func BenchmarkPollLatency(b *testing.B) {
	pr, pw := io.Pipe()
	_, iw := io.Pipe()

	model, err := NewWithPipes(80, 24, pr, iw)
	if err != nil {
		b.Fatalf("NewWithPipes failed: %v", err)
	}
	defer model.Close()

	// Consume initial damage.
	model.Init()()

	b.ResetTimer()
	for b.Loop() {
		cmd := pollTerminal(model.emulator)
		done := make(chan tea.Msg, 1)
		go func() { done <- cmd() }()

		if _, err := pw.Write([]byte("x")); err != nil {
			b.Fatalf("write failed: %v", err)
		}

		msg := <-done
		if _, ok := msg.(terminalOutputMsg); !ok {
			b.Fatalf("expected terminalOutputMsg, got %T", msg)
		}

		// Consume damage for next iteration.
		model.emulator.GetScreen()
	}
}

// sendPasteMsg feeds a tea.PasteMsg through Update and returns what the
// child process receives on its stdin. If enable is true, the child first
// enables bracketed paste mode (DECSET 2004).
func sendPasteMsg(t *testing.T, content, want string, enable bool) string {
	t.Helper()
	outR, outW := io.Pipe()
	ir, iw := io.Pipe()

	model, err := NewWithPipes(80, 24, outR, iw)
	if err != nil {
		t.Fatalf("NewWithPipes failed: %v", err)
	}
	defer model.Close()
	defer outW.Close()

	if enable {
		// Enable the mode, then print a marker so we know the emulator has
		// processed the DECSET before pasting.
		if _, err := outW.Write(fmt.Append([]byte(ansi.SetModeBracketedPaste), "ready")); err != nil {
			t.Fatalf("write mode set: %v", err)
		}
		deadline := time.Now().Add(2 * time.Second)
		for !strings.Contains(strings.Join(model.GetEmulator().GetScreen().Rows, ""), "ready") {
			if time.Now().After(deadline) {
				t.Fatal("bracketed paste mode was never enabled")
			}
			time.Sleep(5 * time.Millisecond)
		}
	}

	_, cmd := model.Update(tea.PasteMsg{Content: content})
	if cmd == nil {
		t.Fatal("expected command for paste")
	}

	// vt.Paste emits the brackets and body as separate writes, so keep
	// reading until the full expected payload has arrived.
	done := make(chan string, 1)
	go func() {
		var got []byte
		buf := make([]byte, 256)
		for len(got) < len(want) {
			n, err := ir.Read(buf)
			got = append(got, buf[:n]...)
			if err != nil {
				break
			}
		}
		done <- string(got)
	}()

	if msg := cmd(); msg != nil {
		t.Fatalf("expected nil message for successful paste, got %#v", msg)
	}

	select {
	case got := <-done:
		return got
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for pasted input")
	}
	return ""
}

func TestModelUpdatePasteMsgWithoutBracketedPaste(t *testing.T) {
	if got := sendPasteMsg(t, "echo hi\n", "echo hi\n", false); got != "echo hi\n" {
		t.Fatalf("expected raw paste, got %q", got)
	}
}

func TestModelUpdatePasteMsgWithBracketedPaste(t *testing.T) {
	want := "\x1b[200~echo hi\n\x1b[201~"
	if got := sendPasteMsg(t, "echo hi\n", want, true); got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestModelUpdatePasteMsgStripsEmbeddedPasteEnd(t *testing.T) {
	// Nested end marker that reappears after a single removal pass.
	content := "a\x1b[20\x1b[201~1~b"
	want := "\x1b[200~ab\x1b[201~"
	if got := sendPasteMsg(t, content, want, true); got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestModelUpdateIgnoresPasteWhenBlurred(t *testing.T) {
	model, err := New(80, 24)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	defer model.Close()
	model.Blur()

	if _, cmd := model.Update(tea.PasteMsg{Content: "x"}); cmd != nil {
		t.Fatal("expected no command when blurred")
	}
}

// TestModelScrollWithStaleFrameDoesNotDuplicateLines scrolls back after new
// output reached the emulator but before its frame was delivered. The view
// must stay consistent with the last delivered frame instead of showing the
// newly scrolled-off lines twice.
func TestModelScrollWithStaleFrameDoesNotDuplicateLines(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)

	emu := model.GetEmulator()
	if _, err := pw.Write([]byte("line 12\r\nline 13\r\n")); err != nil {
		t.Fatalf("pipe write failed: %v", err)
	}
	waitFor(t, "scrollback of 10 lines", func() bool { return emu.ScrollbackLen() == 10 })

	model.ScrollUp(1)
	assertView(t, model, "line 7", "line 8", "line 9", "line 10", "line 11")
}

func TestModelPasteResetsScroll(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)

	model.ScrollUp(wheelScrollLines)
	model.Update(tea.PasteMsg{Content: "x"})
	if got := model.ScrollOffset(); got != 0 {
		t.Fatalf("ScrollOffset after paste = %d, want 0", got)
	}

	model.ScrollUp(wheelScrollLines)
	model.Paste("x")
	if got := model.ScrollOffset(); got != 0 {
		t.Fatalf("ScrollOffset after Paste = %d, want 0", got)
	}
}

func TestModelClickResetsScroll(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)

	model.ScrollUp(wheelScrollLines)
	model.Update(tea.MouseClickMsg{X: 1, Y: 1, Button: tea.MouseLeft})
	if got := model.ScrollOffset(); got != 0 {
		t.Fatalf("ScrollOffset after click = %d, want 0", got)
	}
}

func TestModelWheelScrollsDownAfterMouseReportingEnabled(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)

	model.ScrollUp(wheelScrollLines)
	enableMouseReporting(t, model, pw)
	if _, cmd := model.Update(wheel(tea.MouseWheelDown)); cmd != nil {
		t.Fatal("expected wheel to keep scrolling history while scrolled back")
	}
	if got := model.ScrollOffset(); got != 0 {
		t.Fatalf("ScrollOffset = %d, want 0", got)
	}
	if _, cmd := model.Update(wheel(tea.MouseWheelUp)); cmd == nil {
		t.Fatal("expected wheel to be forwarded once back on the live screen")
	}
}

func TestModelClearScrollbackWhileScrolled(t *testing.T) {
	model, pw := newScrollTestModel(t)
	feedLines(t, model, pw, 0, 12, 8)

	model.ScrollUp(wheelScrollLines)
	model.GetEmulator().ClearScrollback()
	model.ScrollUp(1)
	if got := model.ScrollOffset(); got != 0 {
		t.Fatalf("ScrollOffset after ClearScrollback = %d, want 0", got)
	}
	assertView(t, model, "line 8", "line 9", "line 10", "line 11", "")
}

// Release events must not be encoded as a second press for legacy terminals.
func TestModelUpdateIgnoresKeyRelease(t *testing.T) {
	model, err := New(80, 24)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := model.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	for _, key := range []tea.KeyReleaseMsg{
		{Code: 'a', Text: "a"},
		{Code: tea.KeyEnter},
		{Code: tea.KeyUp, Mod: tea.ModCtrl},
	} {
		updated, cmd := model.Update(key)
		if updated != model {
			t.Fatal("expected same model")
		}
		if cmd != nil {
			t.Errorf("key release %+v produced an input command", key)
		}
		_, pressCmd := model.Update(tea.KeyPressMsg(key))
		if pressCmd == nil {
			t.Errorf("matching key press %+v produced no input command", key)
		}
	}
}
