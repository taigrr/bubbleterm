package emulator

import (
	"os/exec"
	"testing"
	"time"
)

// Check the child environment and terminal wiring in a real process, rather
// than only inspecting the exec.Cmd fields that StartCommand mutates.
func TestStartCommandEnvironmentAndTerminal(t *testing.T) {
	const inheritedKey = "BUBBLETERM_PROCESS_TEST"
	t.Setenv(inheritedKey, "inherited")
	t.Setenv("TERM", "dumb")
	tests := []struct {
		name   string
		env    []string
		script string
	}{
		{"inherited", nil, `[ "$BUBBLETERM_PROCESS_TEST" = inherited ]`},
		{"explicit TERM", []string{"TERM=vt100", inheritedKey + "=custom"}, `[ "$BUBBLETERM_PROCESS_TEST" = custom ]`},
		{"missing TERM", []string{inheritedKey + "=custom"}, `[ "$BUBBLETERM_PROCESS_TEST" = custom ]`},
		{"empty environment", []string{}, `[ -z "$BUBBLETERM_PROCESS_TEST" ]`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			terminal, err := New(20, 5)
			if err != nil {
				t.Fatal(err)
			}
			defer terminal.Close()
			exited := make(chan string, 1)
			terminal.SetOnExit(func(id string) { exited <- id })
			command := exec.Command("/bin/sh", "-c", `[ "$TERM" = xterm-256color ] && test -t 0 && test -t 1 && test -t 2 && `+test.script)
			command.Env = test.env
			if err := terminal.StartCommand(command); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = command.Process.Kill() }()
			select {
			case id := <-exited:
				if id != terminal.ID() {
					t.Errorf("callback ID = %q, want %q", id, terminal.ID())
				}
				if !command.ProcessState.Success() {
					t.Fatalf("child environment or terminal check failed: %v", command.ProcessState)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("child did not exit")
			}
		})
	}
}

func TestProcessExitCallbackCanReadState(t *testing.T) {
	for _, status := range []string{"0", "7"} {
		t.Run("status="+status, func(t *testing.T) {
			terminal, err := New(20, 5)
			if err != nil {
				t.Fatal(err)
			}
			defer terminal.Close()
			// This accessor takes the emulator lock. The callback must run outside
			// that lock and only after the exited state has been published.
			exited := make(chan bool, 1)
			terminal.SetOnExit(func(string) {
				exited <- terminal.IsProcessExited()
			})
			if terminal.IsProcessExited() {
				t.Fatal("new emulator already reports exit")
			}
			command := exec.Command("/bin/sh", "-c", "exit "+status)
			if err := terminal.StartCommand(command); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = command.Process.Kill() }()
			select {
			case observedExit := <-exited:
				if !observedExit {
					t.Error("callback observed process as still running")
				}
				if got := command.ProcessState.ExitCode(); (status == "0" && got != 0) || (status == "7" && got != 7) {
					t.Errorf("unexpected child exit code: %d", got)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("exit callback blocked or was not called")
			}
		})
	}
}
