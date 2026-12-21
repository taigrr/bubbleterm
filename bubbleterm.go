package bubbleterm

import (
	"io"
	"os/exec"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/taigrr/bubbleterm/emulator"
)

// translatedMouseMsg wraps mouse events with translated coordinates
type translatedMouseMsg struct {
	OriginalMsg tea.Msg
	EmulatorID  string // ID of the emulator this message is for
	X, Y        int
}

// Model represents the terminal bubble state
type Model struct {
	emulator   *emulator.Emulator
	width      int
	height     int
	focused    bool
	err        error
	frame      emulator.EmittedFrame
	cachedView string // Cache the rendered view string
	autoPoll   bool   // Whether to automatically poll for updates

	// scrollOffset is how many lines the view is scrolled back into the
	// scrollback history; 0 means the live screen is shown.
	scrollOffset int
	// scrollbackLen is the scrollback length scrollOffset was last measured
	// against, used to keep a scrolled view anchored when new output arrives.
	scrollbackLen int
}

// wheelScrollLines is how many lines one mouse wheel notch scrolls the
// scrollback history.
const wheelScrollLines = 3

// New creates a new terminal bubble with the specified dimensions
func New(width, height int) (*Model, error) {
	emu, err := emulator.New(width, height)
	if err != nil {
		return nil, err
	}

	return &Model{
		emulator:   emu,
		width:      width,
		height:     height,
		focused:    true,
		frame:      emulator.EmittedFrame{Rows: make([]string, height)},
		cachedView: strings.Repeat("\n", height-1), // Initialize with empty lines
		autoPoll:   true,
	}, nil
}

func (m *Model) SetAutoPoll(autoPoll bool) {
	m.autoPoll = autoPoll
}

// NewWithPipes creates a new terminal bubble that reads process output from r
// and writes user input to w. This allows embedding a terminal view for an
// already-running process where you have access to its stdin/stdout pipes
// (e.g., when the process was started by a third-party library).
//
// Example:
//
//	cmd := exec.Command("bash")
//	stdin, _ := cmd.StdinPipe()
//	stdout, _ := cmd.StdoutPipe()
//	cmd.Start()
//	model, _ := bubbleterm.NewWithPipes(80, 24, stdout, stdin)
func NewWithPipes(width, height int, r io.Reader, w io.WriteCloser) (*Model, error) {
	emu, err := emulator.NewFromPipes(width, height, r, w)
	if err != nil {
		return nil, err
	}

	return &Model{
		emulator:   emu,
		width:      width,
		height:     height,
		focused:    true,
		frame:      emulator.EmittedFrame{Rows: make([]string, height)},
		cachedView: strings.Repeat("\n", height-1),
		autoPoll:   true,
	}, nil
}

// NewWithCommand creates a new terminal bubble and starts the specified command
func NewWithCommand(width, height int, cmd *exec.Cmd) (*Model, error) {
	model, err := New(width, height)
	if err != nil {
		return nil, err
	}

	err = model.emulator.StartCommand(cmd)
	if err != nil {
		model.emulator.Close()
		return nil, err
	}

	return model, nil
}

// Init initializes the bubble (no automatic ticking)
func (m *Model) Init() tea.Cmd {
	// When auto-polling, start the self-rescheduling blocking poll loop.
	// Otherwise grab the initial frame once and let the external ticker
	// drive subsequent updates.
	if m.autoPoll {
		return pollTerminal(m.emulator)
	}
	return pollTerminalOnce(m.emulator)
}

// Update handles messages and updates the model state
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if !m.focused {
			return m, nil
		}

		// Convert bubbletea key events to terminal input
		input := keyToTerminalInput(msg)
		if input != "" {
			// Typing returns the view to the live screen, as in a regular
			// terminal emulator.
			m.ResetScroll()
			return m, sendInput(m.emulator, input)
		}

	case tea.PasteMsg:
		if !m.focused || msg.Content == "" {
			return m, nil
		}
		m.ResetScroll()
		return m, sendPaste(m.emulator, msg.Content)

	case tea.MouseClickMsg:
		if !m.focused {
			return m, nil
		}
		m.ResetScroll()
		// Send mouse click to terminal
		return m, sendMouseEvent(m.emulator, msg.Mouse().X, msg.Mouse().Y, int(msg.Mouse().Button), true)

	case tea.MouseReleaseMsg:
		if !m.focused {
			return m, nil
		}
		// Send mouse release to terminal
		return m, sendMouseEvent(m.emulator, msg.Mouse().X, msg.Mouse().Y, int(msg.Mouse().Button), false)

	case tea.MouseMotionMsg:
		if !m.focused {
			return m, nil
		}
		// Send mouse motion to terminal (button -1 indicates motion without button)
		return m, sendMouseEvent(m.emulator, msg.Mouse().X, msg.Mouse().Y, -1, false)

	case tea.MouseWheelMsg:
		if !m.focused {
			return m, nil
		}
		return m, m.handleMouseWheel(msg.Mouse().X, msg.Mouse().Y, msg.Mouse().Button)

	case translatedMouseMsg:
		if !m.focused {
			return m, nil
		}
		if msg.EmulatorID != m.emulator.ID() {
			return m, nil // Ignore messages from other emulators
		}
		// Handle translated mouse events with proper coordinates
		switch originalMsg := msg.OriginalMsg.(type) {
		case tea.MouseClickMsg:
			m.ResetScroll()
			return m, sendMouseEvent(m.emulator, msg.X, msg.Y, int(originalMsg.Mouse().Button), true)
		case tea.MouseReleaseMsg:
			return m, sendMouseEvent(m.emulator, msg.X, msg.Y, int(originalMsg.Mouse().Button), false)
		case tea.MouseMotionMsg:
			return m, sendMouseEvent(m.emulator, msg.X, msg.Y, -1, false)
		case tea.MouseWheelMsg:
			return m, m.handleMouseWheel(msg.X, msg.Y, originalMsg.Mouse().Button)
		}

	case tea.WindowSizeMsg:
		// Handle terminal resize
		if msg.Width != m.width || msg.Height != m.height {
			m.width = msg.Width
			m.height = msg.Height
			m.ResetScroll()
			return m, resizeTerminal(m.emulator, msg.Width, msg.Height)
		}

	case terminalOutputMsg:
		if msg.EmulatorID != m.emulator.ID() {
			return m, nil // Ignore messages from other emulators
		}
		if len(msg.Frame.Damage) == 0 {
			// The auto-poll loop only emits damaged frames, so this path
			// is only reachable from pollTerminalOnce or manual GetScreen
			// calls. Rescheduling a blocking poll on every undamaged
			// message would accumulate goroutines, so do nothing here.
			return m, nil
		}
		m.frame = msg.Frame
		m.anchorScroll()
		m.refreshView()
		if m.autoPoll {
			return m, pollTerminal(m.emulator)
		}
		return m, nil

	case terminalErrorMsg:
		if msg.EmulatorID != m.emulator.ID() {
			return m, nil // Ignore messages from other emulators
		}
		m.err = msg.Err
		return m, nil

	case startCommandMsg:
		if msg.EmulatorID != m.emulator.ID() {
			return m, nil // Ignore messages from other emulators
		}
		err := m.emulator.StartCommand(msg.Cmd)
		if err != nil {
			m.err = err
		}
		return m, nil
	}

	return m, nil
}

// UpdateTerminal manually polls the terminal for updates (called by external ticker)
func (m *Model) UpdateTerminal() tea.Cmd {
	return pollTerminalOnce(m.emulator)
}

// View renders the terminal output.
func (m *Model) View() tea.View {
	if m.err != nil {
		return tea.NewView("Terminal error: " + m.err.Error())
	}

	// Return cached view for maximum performance
	return tea.NewView(m.cachedView)
}

// Focus sets the bubble as focused (receives keyboard input)
func (m *Model) Focus() {
	m.focused = true
}

// Blur removes focus from the bubble
func (m *Model) Blur() {
	m.focused = false
}

// Focused returns whether the bubble is currently focused
func (m *Model) Focused() bool {
	return m.focused
}

// StartCommand starts a new command in the terminal
func (m *Model) StartCommand(cmd *exec.Cmd) tea.Cmd {
	return func() tea.Msg {
		return startCommandMsg{Cmd: cmd, EmulatorID: m.emulator.ID()}
	}
}

// SendInput sends input to the terminal
func (m *Model) SendInput(input string) tea.Cmd {
	m.ResetScroll()
	return sendInput(m.emulator, input)
}

// Paste sends text to the terminal as a paste, wrapping it in bracketed paste
// sequences when the running program has enabled bracketed paste mode.
func (m *Model) Paste(text string) tea.Cmd {
	m.ResetScroll()
	return sendPaste(m.emulator, text)
}

// Resize changes the terminal dimensions
func (m *Model) Resize(width, height int) tea.Cmd {
	m.width = width
	m.height = height
	m.ResetScroll()
	return resizeTerminal(m.emulator, width, height)
}

// ScrollOffset returns how many lines the view is scrolled back into the
// scrollback history. 0 means the live screen is shown; hosts can use a
// non-zero value to display a "scrolled" indicator.
func (m *Model) ScrollOffset() int {
	return m.scrollOffset
}

// ScrollUp scrolls the view n lines back into the scrollback history,
// clamped to the available history. It has no effect while the terminal is
// on the alternate screen, which has no scrollback.
func (m *Model) ScrollUp(n int) {
	m.setScrollOffset(m.scrollOffset + n)
}

// ScrollDown scrolls the view n lines towards the live screen.
func (m *Model) ScrollDown(n int) {
	m.setScrollOffset(m.scrollOffset - n)
}

// ResetScroll returns the view to the live screen.
func (m *Model) ResetScroll() {
	m.setScrollOffset(0)
}

// setScrollOffset clamps offset to [0, ScrollbackLen()] and refreshes the
// cached view if it changed.
func (m *Model) setScrollOffset(offset int) {
	if offset <= 0 && m.scrollOffset == 0 {
		return // already live; skip locking the emulator
	}
	sbLen := m.frame.ScrollbackLen
	if m.emulator.IsAltScreen() {
		offset = 0
	}
	offset = max(0, min(offset, sbLen))
	// The new offset is relative to the current scrollback, so record its
	// length as the anchor baseline for subsequent output.
	m.scrollbackLen = sbLen
	if offset == m.scrollOffset {
		return
	}
	m.scrollOffset = offset
	m.refreshView()
}

// handleMouseWheel either forwards a wheel event to the running application
// or scrolls the scrollback history. Applications that enabled mouse
// tracking, or that run on the alternate screen (vim, less, htop), receive
// the event; otherwise vertical wheel events scroll the history.
func (m *Model) handleMouseWheel(x, y int, button tea.MouseButton) tea.Cmd {
	// Once scrolled back, keep the wheel on the history even if the program
	// enabled mouse reporting meanwhile, so the user can scroll back down.
	if (m.emulator.MouseReportingEnabled() && m.scrollOffset == 0) || m.emulator.IsAltScreen() {
		return sendMouseWheel(m.emulator, x, y, int(button))
	}
	switch button {
	case tea.MouseWheelUp:
		m.ScrollUp(wheelScrollLines)
		return nil
	case tea.MouseWheelDown:
		m.ScrollDown(wheelScrollLines)
		return nil
	}
	return sendMouseWheel(m.emulator, x, y, int(button))
}

// anchorScroll keeps a scrolled-back view on the same content when new
// output arrives: lines pushed into the scrollback since the last refresh
// grow scrollOffset by the same amount, so the view does not follow the
// output. Once the scrollback reaches its maximum size the oldest lines are
// dropped and the anchor can no longer be preserved exactly. Switching to the
// alternate screen, which has no scrollback, returns the view to live.
func (m *Model) anchorScroll() {
	if m.scrollOffset == 0 {
		return
	}
	sbLen := m.frame.ScrollbackLen
	if m.emulator.IsAltScreen() {
		m.scrollOffset = 0
	} else if grown := sbLen - m.scrollbackLen; grown > 0 {
		m.scrollOffset += grown
	}
	m.scrollOffset = min(m.scrollOffset, sbLen)
	m.scrollbackLen = sbLen
}

// refreshView rebuilds cachedView from the latest frame and, when scrolled
// back, from the scrollback history. The visible window is taken from the
// virtual buffer formed by the scrollback followed by the live screen rows,
// starting scrollOffset lines above the top of the live screen.
func (m *Model) refreshView() {
	if m.scrollOffset == 0 {
		m.cachedView = strings.Join(m.frame.Rows, "\n")
		return
	}

	// Index the history against the scrollback length captured with the
	// frame, so lines pushed after the frame was rendered are not shown twice
	// (once from the scrollback and again from the stale frame rows).
	// The live length can only be smaller after the history was cleared or
	// shrunk, in which case the frame's indices no longer exist.
	sbLen := min(m.frame.ScrollbackLen, m.emulator.ScrollbackLen())
	m.scrollOffset = min(m.scrollOffset, sbLen)
	if m.scrollOffset == 0 {
		m.cachedView = strings.Join(m.frame.Rows, "\n")
		return
	}
	// Use the frame's height so a resize that has not produced a new frame
	// yet cannot mix row counts.
	height := len(m.frame.Rows)
	top := sbLen - m.scrollOffset
	rows := m.emulator.ScrollbackRows(top, min(top+height, sbLen))
	if remaining := height - len(rows); remaining > 0 {
		rows = append(rows, m.frame.Rows[:min(remaining, len(m.frame.Rows))]...)
	}
	m.cachedView = strings.Join(rows, "\n")
}

// GetEmulator returns the underlying emulator (for process monitoring)
func (m *Model) GetEmulator() *emulator.Emulator {
	return m.emulator
}

// Close shuts down the terminal emulator
func (m *Model) Close() error {
	if m.emulator != nil {
		return m.emulator.Close()
	}
	return nil
}
