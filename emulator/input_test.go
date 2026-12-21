package emulator

import (
	"errors"
	"io"
	"testing"
)

type inputResultWriter struct {
	count int
	err   error
}

func (writer inputResultWriter) Write([]byte) (int, error) {
	return writer.count, writer.err
}

func (writer inputResultWriter) Close() error { return nil }

func TestSendKeyWriteResult(t *testing.T) {
	writeErr := errors.New("input disconnected")
	for _, test := range []struct {
		name  string
		count int
		err   error
		want  error
	}{
		{name: "complete", count: 3},
		{name: "partial", count: 1, want: io.ErrShortWrite},
		{name: "zero", want: io.ErrShortWrite},
		{name: "partial with error", count: 1, err: writeErr, want: writeErr},
		{name: "error", err: writeErr, want: writeErr},
	} {
		t.Run(test.name, func(t *testing.T) {
			// No VT or background loops are needed to exercise input delivery.
			emulator := &Emulator{isPipe: true, writer: inputResultWriter{test.count, test.err}}
			if err := emulator.SendKey("abc"); !errors.Is(err, test.want) {
				t.Fatalf("SendKey error = %v, want %v", err, test.want)
			}
		})
	}
}
