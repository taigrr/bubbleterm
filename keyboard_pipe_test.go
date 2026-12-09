package bubbleterm

import (
	"io"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// Exercise the public Update command all the way to the child-input pipe:
// Unicode text must stay intact and terminal control bytes must remain raw.
func TestKeyboardInputReachesChildPipe(t *testing.T) {
	tests := []struct {
		name string
		key  tea.KeyPressMsg
		want string
	}{
		{"unicode text", tea.KeyPressMsg{Code: '界', Text: "界🙂"}, "界🙂"},
		{"combining text", tea.KeyPressMsg{Code: 'e', Text: "e\u0301"}, "e\u0301"},
		{"alt unicode", tea.KeyPressMsg{Code: '界', Text: "界", Mod: tea.ModAlt}, "\x1b界"},
		{"control NUL", tea.KeyPressMsg{Code: tea.KeySpace, Mod: tea.ModCtrl}, "\x00"},
		{"alt control byte", tea.KeyPressMsg{Code: 'c', Mod: tea.ModAlt | tea.ModCtrl}, "\x1b\x03"},
		{"combined arrow modifiers", tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModShift | tea.ModAlt | tea.ModCtrl}, "\x1b[1;8A"},
		{"lock state is not a terminal modifier", tea.KeyPressMsg{Code: tea.KeyUp, Mod: tea.ModCapsLock | tea.ModNumLock}, "\x1b[A"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			outputReader, outputWriter := io.Pipe()
			inputReader, inputWriter := io.Pipe()
			t.Cleanup(func() {
				_ = outputReader.Close()
				_ = outputWriter.Close()
				_ = inputReader.Close()
				_ = inputWriter.Close()
			})
			model, err := NewWithPipes(20, 5, outputReader, inputWriter)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = model.Close() })
			updated, command := model.Update(test.key)
			if updated != model || command == nil {
				t.Fatal("key did not produce an input command on the same model")
			}

			// A pipe reader acknowledges the entire write, including any unexpected
			// extra bytes. ReadAll then verifies the exact stream after closing it.
			type readResult struct {
				data []byte
				err  error
			}
			received := make(chan readResult, 1)
			go func() { data, err := io.ReadAll(inputReader); received <- readResult{data, err} }()
			completed := make(chan tea.Msg, 1)
			go func() { completed <- command() }()
			select {
			case msg := <-completed:
				if msg != nil {
					t.Fatalf("input command returned %T: %v", msg, msg)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("input command blocked")
			}
			_ = inputWriter.Close()
			select {
			case result := <-received:
				if result.err != nil {
					t.Fatal(result.err)
				}
				if string(result.data) != test.want {
					t.Fatalf("child input = %q, want %q", result.data, test.want)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("child input reader blocked")
			}
		})
	}
}
