package emulator

import "testing"

// writeOutput feeds child output to the terminal under the same lock as the
// read loop and marks the frame damaged, without involving any I/O goroutines.
func writeOutput(t testing.TB, emulator *Emulator, output string) {
	t.Helper()
	emulator.mu.Lock()
	defer emulator.mu.Unlock()
	if _, err := emulator.vt.Write([]byte(output)); err != nil {
		t.Fatalf("terminal write: %v", err)
	}
	emulator.markDamaged()
}
