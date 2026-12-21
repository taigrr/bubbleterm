package emulator

import (
	"fmt"
	"image/color"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"unicode/utf8"

	vt "charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/creack/pty"
	"github.com/google/uuid"
)

// cursorSnapshot holds the cursor state for change detection in GetScreen.
type cursorSnapshot struct {
	x, y    int
	visible bool
	style   vt.CursorStyle
	steady  bool
	color   color.Color
}

// colorsEqual compares two color.Color values by their RGBA components,
// avoiding interface comparison which panics on non-comparable concrete types.
func colorsEqual(a, b color.Color) bool {
	if a == nil || b == nil {
		return a == b
	}
	ar, ag, ab, aa := a.RGBA()
	br, bg, bb, ba := b.RGBA()
	return ar == br && ag == bg && ab == bb && aa == ba
}

// cursorStyleFromVT maps upstream vt.CursorStyle to our CursorStyle.
// An explicit switch avoids a silent int cast that would break if the
// upstream iota order ever changes.
func cursorStyleFromVT(s vt.CursorStyle) CursorStyle {
	switch s {
	case vt.CursorUnderline:
		return CursorUnderline
	case vt.CursorBar:
		return CursorBar
	default:
		return CursorBlock
	}
}

// Emulator is a headless terminal emulator that maintains internal state
// and renders to a framebuffer instead of directly to screen
type Emulator struct {
	mu sync.RWMutex
	id string

	// Terminal emulator (using charm's x/vt)
	vt *vt.Emulator

	// PTY for process communication
	pty, tty *os.File

	// Pipe-based I/O (alternative to PTY)
	reader io.Reader
	writer io.WriteCloser
	isPipe bool

	closeOnce sync.Once

	// inputMu serializes user input writes (Write, SendKey, Paste) to the
	// child so a multi-chunk paste cannot be interleaved with keystrokes. It
	// is separate from mu so a blocked write never stalls the output loop.
	// Terminal replies and mouse reports from responseLoop deliberately do
	// not take it: blocking them behind a paste would stall ptyReadLoop.
	inputMu sync.Mutex

	// Process tracking
	cmd           *exec.Cmd
	processExited bool
	onExit        func(string) // Callback when process exits, receives emulator ID

	stopChan chan struct{}

	// Damage tracking for change detection
	lastRender string
	lastRows   []string
	lastCursor cursorSnapshot
	damaged    bool
	notifyC    chan struct{} // signaled when new damage occurs

	// Screen dimensions
	width, height int

	// Cursor state tracked via vt callbacks. These fields are written inside
	// e.vt.Write calls, which ptyReadLoop always makes under e.mu.Lock.
	// Readers use e.mu.RLock as normal.
	cursorHidden bool
	cursorStyle  vt.CursorStyle
	cursorSteady bool // true = not blinking; zero value (false) = blinking, matching DEC default
	cursorColor  color.Color

	// mouseModes holds the mouse-tracking modes (X10, normal, highlight,
	// button-event, any-event) the running application has enabled, tracked
	// via vt EnableMode/DisableMode callbacks. Like the cursor fields above,
	// it is only written inside e.vt.Write under e.mu.Lock.
	mouseModes map[ansi.DECMode]struct{}

	// bracketedPaste mirrors DEC private mode 2004, tracked via vt mode
	// callbacks under the same locking rules as the cursor fields above.
	bracketedPaste bool
}

// isMouseTrackingMode reports whether mode is one of the DEC private modes
// that make the terminal report mouse events to the application. The list
// matches the modes charmbracelet/x/vt consults in SendMouse.
func isMouseTrackingMode(mode ansi.Mode) (ansi.DECMode, bool) {
	decMode, ok := mode.(ansi.DECMode)
	if !ok {
		return 0, false
	}
	switch decMode {
	case ansi.ModeMouseX10, ansi.ModeMouseNormal, ansi.ModeMouseHighlight,
		ansi.ModeMouseButtonEvent, ansi.ModeMouseAnyEvent:
		return decMode, true
	}
	return 0, false
}

// c1PasteEnd is the 8-bit C1 (CSI = 0x9b) form of the bracketed paste end
// marker, which some applications also honour.
const c1PasteEnd = "\x9b201~"

// EmittedFrame represents a rendered frame from the terminal.
type EmittedFrame struct {
	Rows   []string     // Each row is a string with ANSI escape codes embedded
	Damage []LineDamage // Lines that changed since the last GetScreen call
	// ScrollbackLen is the scrollback length at the moment Rows was
	// captured, so callers can combine Rows with ScrollbackRows without
	// duplicating lines pushed into history after the frame was taken.
	ScrollbackLen int
}

// newEmulator creates a base Emulator with common fields.
func newEmulator(cols, rows int) *Emulator {
	e := &Emulator{
		vt:       vt.NewEmulator(cols, rows),
		id:       uuid.New().String(),
		stopChan: make(chan struct{}),
		notifyC:  make(chan struct{}, 1),
		width:    cols,
		height:   rows,
		damaged:  true, // Initial render needed

		mouseModes: make(map[ansi.DECMode]struct{}),
	}
	e.lastRows = splitIntoRows("", cols, rows)
	e.vt.SetCallbacks(vt.Callbacks{
		CursorVisibility: func(visible bool) { e.cursorHidden = !visible },
		// NOTE: upstream declares this parameter as "blink" but actually
		// passes !blink (steady). See charmbracelet/x/vt screen.go:251.
		CursorStyle: func(style vt.CursorStyle, steady bool) {
			e.cursorStyle = style
			e.cursorSteady = steady
		},
		CursorColor: func(c color.Color) { e.cursorColor = c },
		EnableMode: func(mode ansi.Mode) {
			if decMode, ok := isMouseTrackingMode(mode); ok {
				e.mouseModes[decMode] = struct{}{}
			}
			if mode == ansi.ModeBracketedPaste {
				e.bracketedPaste = true
			}
		},
		DisableMode: func(mode ansi.Mode) {
			if decMode, ok := isMouseTrackingMode(mode); ok {
				delete(e.mouseModes, decMode)
			}
			if mode == ansi.ModeBracketedPaste {
				e.bracketedPaste = false
			}
		},
	})
	return e
}

// New creates a new headless terminal emulator.
// Both dimensions must be positive; otherwise it returns ErrInvalidSize.
func New(cols, rows int) (*Emulator, error) {
	if cols <= 0 || rows <= 0 {
		return nil, ErrInvalidSize
	}

	e := newEmulator(cols, rows)

	var err error
	e.pty, e.tty, err = pty.Open()
	if err != nil {
		return nil, err
	}

	// Set initial size
	err = e.resize(cols, rows)
	if err != nil {
		e.pty.Close()
		e.tty.Close()
		return nil, err
	}

	// Start the PTY read loop and drain terminal responses
	// (DA/DSR/XTVERSION/in-band-resize) back to the child so capability
	// queries don't stall before rendering.
	go e.ptyReadLoop()
	go e.responseLoop()

	return e, nil
}

// NewFromPipes creates a headless terminal emulator that reads output from r
// and writes input to w, instead of using a PTY. This is useful when the
// process is already running and you have access to its stdin/stdout pipes.
// The caller is responsible for closing the reader when the process exits.
// Both dimensions must be positive; otherwise it returns ErrInvalidSize.
func NewFromPipes(cols, rows int, r io.Reader, w io.WriteCloser) (*Emulator, error) {
	if cols <= 0 || rows <= 0 {
		return nil, ErrInvalidSize
	}

	e := newEmulator(cols, rows)
	e.reader = r
	e.writer = w
	e.isPipe = true

	// Start the read loop using the provided reader and drain terminal
	// responses (for queries like DA/DSR) back to the remote process.
	go e.responseLoop()
	go e.ptyReadLoop()

	return e, nil
}

func (e *Emulator) ID() string {
	return e.id
}

// SetSize sets the terminal size (same as Resize for now)
func (e *Emulator) SetSize(cols, rows int) error {
	return e.Resize(cols, rows)
}

// Resize changes the terminal dimensions.
// Nonpositive dimensions return ErrInvalidSize without changing the terminal.
func (e *Emulator) Resize(cols, rows int) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.resize(cols, rows)
}

func (e *Emulator) resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return ErrInvalidSize
	}

	if !e.isPipe {
		err := pty.Setsize(e.pty, &pty.Winsize{
			Rows: uint16(rows),
			Cols: uint16(cols),
			X:    uint16(cols * 8),
			Y:    uint16(rows * 16),
		})
		if err != nil {
			return err
		}
	}

	e.vt.Resize(cols, rows)
	e.width = cols
	e.height = rows
	e.markDamaged()

	return nil
}

// markDamaged sets the damaged flag and signals notifyC.
// Must be called with mu held.
func (e *Emulator) markDamaged() {
	e.damaged = true
	select {
	case e.notifyC <- struct{}{}:
	default:
	}
}

// GetScreen returns the current rendered screen as ANSI strings.
// It also returns damage information about which lines changed since
// the last call. When nothing has changed since the last call, it
// returns cached rows with empty Damage.
func (e *Emulator) GetScreen() EmittedFrame {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.damaged {
		return EmittedFrame{Rows: e.lastRows, ScrollbackLen: e.vt.ScrollbackLen()}
	}

	rendered := e.vt.Render()
	e.damaged = false

	cpos := e.vt.CursorPosition()
	snap := cursorSnapshot{
		x:       cpos.X,
		y:       cpos.Y,
		visible: !e.cursorHidden,
		style:   e.cursorStyle,
		steady:  e.cursorSteady,
		color:   e.cursorColor,
	}
	contentChanged := rendered != e.lastRender
	cursorChanged := snap.x != e.lastCursor.x || snap.y != e.lastCursor.y ||
		snap.visible != e.lastCursor.visible || snap.style != e.lastCursor.style ||
		snap.steady != e.lastCursor.steady || !colorsEqual(snap.color, e.lastCursor.color)

	e.lastCursor = snap

	if !contentChanged && !cursorChanged {
		return EmittedFrame{Rows: e.lastRows, ScrollbackLen: e.vt.ScrollbackLen()}
	}

	if contentChanged {
		e.lastRender = rendered
		e.lastRows = splitIntoRows(rendered, e.height, e.width)
	}

	reason := CRText
	if cursorChanged && !contentChanged {
		reason = CRCursor
	}

	damage := make([]LineDamage, e.height)
	for y := range damage {
		damage[y] = LineDamage{Row: y, X1: 0, X2: e.width, Reason: reason}
	}
	return EmittedFrame{Rows: e.lastRows, Damage: damage, ScrollbackLen: e.vt.ScrollbackLen()}
}

// splitIntoRows splits the rendered output into individual rows and pads to width
func splitIntoRows(rendered string, height, width int) []string {
	rows := make([]string, height)
	lines := strings.Split(rendered, "\n")
	emptyRow := strings.Repeat(" ", width)

	for i := range height {
		if i < len(lines) && lines[i] != "" {
			rows[i] = padRow(lines[i], width)
		} else {
			rows[i] = emptyRow
		}
	}

	return rows
}

// padRow pads a row to the specified width, accounting for ANSI escape codes.
// It always appends a SGR reset (\033[0m) before any trailing spaces so that
// active attributes (e.g. underline, bold) from the row's content do not bleed
// into the padding or into subsequent rows when rows are joined with \n.
func padRow(row string, width int) string {
	const reset = "\033[0m"
	if visibleLen := ansi.StringWidth(row); visibleLen < width {
		return row + reset + strings.Repeat(" ", width-visibleLen)
	}
	return row + reset
}

// CellAt returns the cell at the given column (x) and row (y).
// It returns nil if the position is out of bounds.
func (e *Emulator) CellAt(x, y int) *uv.Cell {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.vt.CellAt(x, y)
}

// GetCells returns the full screen buffer as a 2D grid of cells.
// The outer slice is rows, the inner slice is columns.
func (e *Emulator) GetCells() [][]uv.Cell {
	e.mu.RLock()
	defer e.mu.RUnlock()
	// TODO: replace per-cell loop with vt.Line(y) once charmbracelet/x/vt
	// exposes it (Screen.buf is private).
	cells := make([][]uv.Cell, e.height)
	for y := range e.height {
		cells[y] = make([]uv.Cell, e.width)
		for x := range e.width {
			if c := e.vt.CellAt(x, y); c != nil {
				cells[y][x] = *c
			}
		}
	}
	return cells
}

// Cursor returns the current cursor position and whether the cursor is visible.
func (e *Emulator) Cursor() (Pos, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	pos := e.vt.CursorPosition()
	return Pos{X: pos.X, Y: pos.Y}, !e.cursorHidden
}

// CursorAppearance returns the current cursor shape, blink state, and color
// as set by the running application via DECSCUSR and OSC 12.
func (e *Emulator) CursorAppearance() CursorAppearance {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return CursorAppearance{
		Style: cursorStyleFromVT(e.cursorStyle),
		Blink: !e.cursorSteady,
		Color: e.cursorColor,
	}
}

// MouseReportingEnabled reports whether the running application has enabled
// mouse tracking (DECSET 9, 1000, 1001, 1002 or 1003). When it has, mouse
// events, including the wheel, should be forwarded to the application rather
// than used to scroll the scrollback history. A full terminal reset (RIS,
// ESC c) also disables it, since vt re-applies every default mode through
// setMode, which fires DisableMode.
func (e *Emulator) MouseReportingEnabled() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return len(e.mouseModes) > 0
}

// IsAltScreen reports whether the terminal is currently showing the
// alternate screen (DECSET 1047/1049), as full-screen applications such as
// vim, less or htop do. The alternate screen has no scrollback.
func (e *Emulator) IsAltScreen() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.vt.IsAltScreen()
}

// ScrollbackLen returns the number of lines in the main screen's scrollback
// buffer, i.e. lines that have scrolled off the top of the screen. Lines are
// indexed from 0 (oldest) to ScrollbackLen()-1 (most recent).
func (e *Emulator) ScrollbackLen() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.vt.ScrollbackLen()
}

// ScrollbackLine returns a copy of the cells of scrollback line i, where 0 is
// the oldest line. Trailing blank cells are trimmed by the upstream buffer, so
// the line may be shorter than the screen width. It returns nil if i is out of
// range.
func (e *Emulator) ScrollbackLine(i int) []uv.Cell {
	e.mu.RLock()
	defer e.mu.RUnlock()
	sb := e.vt.Scrollback()
	if sb == nil {
		return nil
	}
	line := sb.Line(i)
	if line == nil {
		return nil
	}
	return slices.Clone(line)
}

// ScrollbackRows renders scrollback lines [start, end) as ANSI strings padded
// to the current screen width, in the same format as EmittedFrame.Rows. Lines
// wider than the screen (e.g. after a resize) are truncated. The range is
// clamped to the available scrollback.
func (e *Emulator) ScrollbackRows(start, end int) []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	sb := e.vt.Scrollback()
	if sb == nil {
		return nil
	}
	start = max(start, 0)
	end = min(end, sb.Len())
	if start >= end {
		return nil
	}
	rows := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		row := sb.Line(i).Render()
		if ansi.StringWidth(row) > e.width {
			row = ansi.Truncate(row, e.width, "")
		}
		rows = append(rows, padRow(row, e.width))
	}
	return rows
}

// SetScrollbackSize sets the maximum number of lines kept in the scrollback
// buffer. If the buffer currently holds more lines, the oldest are dropped.
// Values <= 0 are ignored.
func (e *Emulator) SetScrollbackSize(n int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.vt.SetScrollbackSize(n)
}

// ClearScrollback removes all lines from the scrollback buffer.
func (e *Emulator) ClearScrollback() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.vt.ClearScrollback()
}

// SetOnExit sets a callback function that will be called when the process exits
func (e *Emulator) SetOnExit(callback func(string)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.onExit = callback
}

// IsProcessExited returns true if the process has exited
func (e *Emulator) IsProcessExited() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.processExited
}

// StartCommand starts a command in the terminal.
// This is not supported for pipe-based emulators; use NewFromPipes instead.
func (e *Emulator) StartCommand(cmd *exec.Cmd) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.isPipe {
		return fmt.Errorf("StartCommand is not supported on pipe-based emulators")
	}

	if e.pty == nil {
		return ErrPTYNotInitialized
	}

	// Set up environment
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}

	// Ensure TERM is set correctly
	termSet := false
	for i, env := range cmd.Env {
		if len(env) >= 5 && env[:5] == "TERM=" {
			cmd.Env[i] = "TERM=xterm-256color"
			termSet = true
			break
		}
	}
	if !termSet {
		cmd.Env = append(cmd.Env, "TERM=xterm-256color")
	}

	// Connect to PTY
	cmd.Stdout = e.tty
	cmd.Stdin = e.tty
	cmd.Stderr = e.tty

	// Set up process group for proper signal handling
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setctty = true
	cmd.SysProcAttr.Setsid = true
	// Don't set Ctty explicitly - let the system handle it

	// Store the command reference
	e.cmd = cmd
	e.processExited = false

	err := cmd.Start()
	if err != nil {
		return err
	}

	// Start monitoring the process in a goroutine
	go e.monitorProcess()

	return nil
}

// monitorProcess waits for the process to exit and calls the exit callback
func (e *Emulator) monitorProcess() {
	if e.cmd == nil {
		return
	}

	// Wait for the process to exit
	_ = e.cmd.Wait()

	e.mu.Lock()
	e.processExited = true
	onExit := e.onExit
	id := e.id
	e.mu.Unlock()

	// Call the exit callback if set
	if onExit != nil {
		onExit(id)
	}
}

// Write sends data to the PTY or pipe (keyboard input)
func (e *Emulator) Write(data []byte) (int, error) {
	dst := e.inputWriter()
	if dst == nil {
		return 0, ErrPTYNotInitialized
	}

	e.inputMu.Lock()
	defer e.inputMu.Unlock()
	return dst.Write(data)
}

// inputWriter returns the child's stdin (PTY master or pipe writer), or nil
// if the emulator has none.
func (e *Emulator) inputWriter() io.Writer {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if e.isPipe {
		if e.writer != nil {
			return e.writer
		}
		return nil
	}
	if e.pty != nil {
		return e.pty
	}
	return nil
}

// SendKey sends a key event to the terminal.
// It returns io.ErrShortWrite if the input is only partially delivered.
func (e *Emulator) SendKey(key string) error {
	n, err := e.Write([]byte(key))
	if err == nil && n < len(key) {
		return io.ErrShortWrite
	}
	return err
}

// Paste sends pasted text to the terminal, wrapping it in ESC[200~ / ESC[201~
// when the child process has enabled bracketed paste mode (DEC private mode
// 2004). Any paste-end sequence embedded in the text (7-bit or 8-bit C1 form)
// is stripped first so pasted content cannot terminate the bracket early and
// inject keystrokes. The write to the child happens outside the emulator lock
// so a large paste cannot deadlock against the output read loop.
func (e *Emulator) Paste(text string) error {
	e.inputMu.Lock()
	defer e.inputMu.Unlock()

	dst := e.inputWriter()
	if dst == nil {
		return ErrPTYNotInitialized
	}

	e.mu.RLock()
	bracketed := e.bracketedPaste
	e.mu.RUnlock()

	if bracketed {
		text = ansi.BracketedPasteStart + stripPasteEnd(text) + ansi.BracketedPasteEnd
	}
	n, err := io.WriteString(dst, text)
	if err == nil && n < len(text) {
		return io.ErrShortWrite
	}
	return err
}

// stripPasteEnd removes every bracketed paste end marker from text, repeating
// until none remain so that nested markers cannot reassemble after a pass.
func stripPasteEnd(text string) string {
	for {
		stripped := stripC1PasteEnd(strings.ReplaceAll(text, ansi.BracketedPasteEnd, ""))
		if stripped == text {
			return text
		}
		text = stripped
	}
}

// stripC1PasteEnd removes 8-bit C1 paste-end markers, but only where the 0x9b
// byte stands alone. Inside valid UTF-8, 0x9b is a continuation byte (e.g. the
// second byte of "ě") and must be left intact.
func stripC1PasteEnd(text string) string {
	if !strings.Contains(text, c1PasteEnd) {
		return text
	}
	var out strings.Builder
	out.Grow(len(text))
	for idx := 0; idx < len(text); {
		r, size := utf8.DecodeRuneInString(text[idx:])
		if r == utf8.RuneError && size == 1 && strings.HasPrefix(text[idx:], c1PasteEnd) {
			idx += len(c1PasteEnd)
			continue
		}
		out.WriteString(text[idx : idx+size])
		idx += size
	}
	return out.String()
}

// SendMouse sends a mouse event to the terminal in SGR format
func (e *Emulator) SendMouse(button int, x, y int, pressed bool) error {
	// Convert to the vt package's mouse event format
	var vtButton vt.MouseButton
	switch button {
	case 0:
		vtButton = vt.MouseLeft
	case 1:
		vtButton = vt.MouseMiddle
	case 2:
		vtButton = vt.MouseRight
	case -1:
		vtButton = vt.MouseNone // Motion
	default:
		vtButton = vt.MouseButton(button)
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if pressed {
		e.vt.SendMouse(vt.MouseClick{
			Button: vtButton,
			X:      x,
			Y:      y,
		})
	} else if button == -1 {
		e.vt.SendMouse(vt.MouseMotion{
			Button: vtButton,
			X:      x,
			Y:      y,
		})
	} else {
		e.vt.SendMouse(vt.MouseRelease{
			Button: vtButton,
			X:      x,
			Y:      y,
		})
	}

	return nil
}

// SendMouseWheel sends a mouse wheel event to the terminal
func (e *Emulator) SendMouseWheel(button int, x, y int) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.vt.SendMouse(vt.MouseWheel{
		Button: vt.MouseButton(button),
		X:      x,
		Y:      y,
	})

	return nil
}

// Close shuts down the emulator
func (e *Emulator) Close() error {
	var closeErr error

	e.closeOnce.Do(func() {
		close(e.stopChan)

		// Close only the response pipe to unblock vt.Read in responseLoop.
		// vt.Close also changes an unsynchronized flag, which races with
		// concurrent vt.Read/Write; io.PipeWriter.Close is concurrency-safe.
		if input, ok := e.vt.InputPipe().(io.Closer); ok {
			if err := input.Close(); err != nil {
				closeErr = err
			}
		}

		if e.isPipe {
			if e.writer != nil {
				if err := e.writer.Close(); err != nil && closeErr == nil {
					closeErr = err
				}
			}
			return
		}

		if e.tty != nil {
			if err := e.tty.Close(); err != nil && closeErr == nil {
				closeErr = err
			}
		}
		if e.pty != nil {
			if err := e.pty.Close(); err != nil && closeErr == nil {
				closeErr = err
			}
		}
	})

	return closeErr
}

// Done returns a channel that is closed when the emulator is closed. Callers
// blocked on polling (e.g. an auto-poll loop) can select on this to exit
// promptly instead of sleeping until process exit.
func (e *Emulator) Done() <-chan struct{} {
	return e.stopChan
}

// NotifyChanged returns a channel that receives a value each time the
// emulator's screen content changes. The channel is buffered (size 1) so
// a single pending notification is coalesced when multiple writes arrive
// before the consumer reads.
func (e *Emulator) NotifyChanged() <-chan struct{} {
	return e.notifyC
}

// responseLoop forwards responses the vt emulator generates for terminal
// queries (DA/DSR/XTVERSION/in-band-resize) back to the child process, i.e.
// onto its stdin. The underlying vt writes these to a synchronous io.Pipe, so
// without draining them the write blocks the read loop under e.mu and freezes
// the terminal. It targets the PTY master or the pipe writer depending on how
// the emulator was constructed.
func (e *Emulator) responseLoop() {
	var dst io.Writer
	if e.isPipe {
		dst = e.writer
	} else {
		dst = e.pty
	}

	buf := make([]byte, 4096)
	for {
		select {
		case <-e.stopChan:
			return
		default:
		}
		n, err := e.vt.Read(buf)
		// After a write failure (child closed stdin, EIO) keep draining and
		// discarding replies: returning would leave vt.Write blocked on the
		// unread pipe while ptyReadLoop holds e.mu, hanging every reader.
		if n > 0 && dst != nil {
			if _, writeErr := dst.Write(buf[:n]); writeErr != nil {
				dst = nil
			}
		}
		if err != nil {
			return
		}
	}
}

// ptyReadLoop reads from PTY/pipe and writes to the vt emulator
func (e *Emulator) ptyReadLoop() {
	var source io.Reader
	if e.isPipe {
		source = e.reader
	} else {
		source = e.pty
	}

	buf := make([]byte, 4096)
	for {
		select {
		case <-e.stopChan:
			return
		default:
		}

		n, err := source.Read(buf)
		// Readers may return both data and an error (including EOF). Render
		// those final bytes before stopping so process output is not lost.
		if n > 0 {
			e.mu.Lock()
			e.vt.Write(buf[:n])
			e.markDamaged()
			e.mu.Unlock()
		}
		if err != nil {
			return
		}
	}
}
