package proto

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
)

func TestNativeRoundTrip(t *testing.T) {
	msg := jsonMessage(t, TypeResponse, 4096)
	var stream bytes.Buffer
	if err := WriteNative(&stream, msg); err != nil {
		t.Fatalf("WriteNative: %v", err)
	}
	got, err := ReadNative(&stream)
	if err != nil {
		t.Fatalf("ReadNative: %v", err)
	}
	if !bytes.Equal(got, msg) {
		t.Fatalf("got %q, want %q", got, msg)
	}
}

func TestNativeHeaderIsNativeEndian(t *testing.T) {
	const size = 0x0102 // The two bytes differ, so byte order shows.
	frame := AppendNative(nil, make([]byte, size))
	want := binary.NativeEndian.AppendUint32(nil, size)
	if !bytes.Equal(frame[:4], want) {
		t.Fatalf("header %x, want %x", frame[:4], want)
	}
	if binary.NativeEndian.Uint32(frame) != size {
		t.Fatalf("header reads %d, want %d", binary.NativeEndian.Uint32(frame), size)
	}
}

func TestAppendNativeKeepsPrefixAndHasNoLimit(t *testing.T) {
	body := make([]byte, MaxNativeWrite+1)
	frame := AppendNative([]byte("prefix"), body)
	if !bytes.HasPrefix(frame, []byte("prefix")) {
		t.Fatalf("prefix lost: %q", frame[:6])
	}
	got, err := ReadNative(bytes.NewReader(frame[len("prefix"):]))
	if err != nil {
		t.Fatalf("ReadNative: %v", err)
	}
	if !bytes.Equal(got, body) {
		t.Fatalf("got %d bytes, want the %d bytes framed", len(got), len(body))
	}
}

func TestReadNative2MiB(t *testing.T) {
	msg := jsonMessage(t, TypeResponse, 2<<20)
	got, err := ReadNative(bytes.NewReader(AppendNative(nil, msg)))
	if err != nil {
		t.Fatalf("ReadNative: %v", err)
	}
	if !bytes.Equal(got, msg) {
		t.Fatalf("got %d bytes, want the %d bytes framed", len(got), len(msg))
	}
}

func TestReadNativeExactLimit(t *testing.T) {
	stream := io.MultiReader(
		bytes.NewReader(binary.NativeEndian.AppendUint32(nil, MaxNativeRead)),
		io.LimitReader(repeatReader{'a'}, MaxNativeRead),
	)
	got, err := ReadNative(stream)
	if err != nil {
		t.Fatalf("ReadNative: %v", err)
	}
	if n := bytes.Count(got, []byte{'a'}); n != MaxNativeRead || len(got) != MaxNativeRead {
		t.Fatalf("got %d bytes with %d of 'a', want %d of each", len(got), n, MaxNativeRead)
	}
	if _, err := ReadNative(stream); err != io.EOF {
		t.Fatalf("end of stream: got %v, want io.EOF", err)
	}
}

// TestReadNativeOverLimit reads a process-wide counter. It must not use
// t.Parallel, so that no other test allocates during the measure.
func TestReadNativeOverLimit(t *testing.T) {
	const tail = "tail"
	for name, size := range map[string]uint32{
		"one over limit": MaxNativeRead + 1,
		"largest header": 0xFFFFFFFF,
	} {
		t.Run(name, func(t *testing.T) {
			frame := binary.NativeEndian.AppendUint32(nil, size)
			r := bytes.NewReader(append(frame, tail...))

			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			got, err := ReadNative(r)
			runtime.ReadMemStats(&after)

			if !errors.Is(err, ErrFrameTooLarge) || got != nil {
				t.Fatalf("got %d bytes, %v, want ErrFrameTooLarge", len(got), err)
			}
			if r.Len() != len(tail) {
				t.Fatalf("%d bytes left in the stream, want %d: only the header may be read", r.Len(), len(tail))
			}
			if delta := after.TotalAlloc - before.TotalAlloc; delta >= 1<<20 {
				t.Fatalf("allocated %d bytes, want under 1 MiB", delta)
			}
		})
	}
}

func TestReadNativeZeroLengthKeepsSync(t *testing.T) {
	stream := bytes.NewReader(AppendNative(AppendNative(nil, nil), []byte("next")))
	if got, err := ReadNative(stream); !errors.Is(err, ErrEmptyMessage) || got != nil {
		t.Fatalf("got %q, %v, want ErrEmptyMessage", got, err)
	}
	got, err := ReadNative(stream)
	if err != nil || string(got) != "next" {
		t.Fatalf("next frame: got %q, %v", got, err)
	}
}

func TestReadNativePartialReads(t *testing.T) {
	first, second := []byte(`{"v":1}`), []byte(`{"v":2,"type":"event"}`)
	frames := AppendNative(AppendNative(nil, first), second)
	wrappers := map[string]func(io.Reader) io.Reader{
		"one byte":      iotest.OneByteReader,
		"half":          iotest.HalfReader,
		"data with EOF": iotest.DataErrReader,
	}
	for name, wrap := range wrappers {
		t.Run(name, func(t *testing.T) {
			r := wrap(bytes.NewReader(frames))
			for _, want := range [][]byte{first, second} {
				got, err := ReadNative(r)
				if err != nil || !bytes.Equal(got, want) {
					t.Fatalf("got %q, %v, want %q", got, err, want)
				}
			}
			if _, err := ReadNative(r); err != io.EOF {
				t.Fatalf("end of stream: got %v, want io.EOF", err)
			}
		})
	}
}

func TestReadNativeTruncatedHeader(t *testing.T) {
	for _, n := range []int{1, 2, 3} {
		if got, err := ReadNative(bytes.NewReader(make([]byte, n))); err != io.ErrUnexpectedEOF || got != nil {
			t.Fatalf("%d header bytes: got %q, %v, want io.ErrUnexpectedEOF", n, got, err)
		}
	}
}

func TestReadNativeTruncatedBody(t *testing.T) {
	frame := AppendNative(nil, []byte("body"))
	for name, keep := range map[string]int{"no body bytes": 4, "some body bytes": 6} {
		t.Run(name, func(t *testing.T) {
			if got, err := ReadNative(bytes.NewReader(frame[:keep])); err != io.ErrUnexpectedEOF || got != nil {
				t.Fatalf("got %q, %v, want io.ErrUnexpectedEOF", got, err)
			}
		})
	}
}

func TestReadNativeCleanEOF(t *testing.T) {
	if _, err := ReadNative(strings.NewReader("")); !errors.Is(err, io.EOF) {
		t.Fatalf("got %v, want io.EOF", err)
	}
}

func TestReadNativeClosedPipe(t *testing.T) {
	t.Run("write end closed", func(t *testing.T) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("os.Pipe: %v", err)
		}
		defer r.Close()
		w.Close()
		if _, err := ReadNative(r); !errors.Is(err, io.EOF) {
			t.Fatalf("got %v, want io.EOF", err)
		}
	})
	t.Run("read end closed", func(t *testing.T) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("os.Pipe: %v", err)
		}
		defer w.Close()
		r.Close()
		if _, err := ReadNative(r); !errors.Is(err, os.ErrClosed) {
			t.Fatalf("got %v, want os.ErrClosed", err)
		}
	})
}

func TestWriteNativeOverLimit(t *testing.T) {
	var w recordingWriter
	body := jsonMessage(t, TypeResponse, MaxNativeWrite+1)
	if err := WriteNative(&w, body); !errors.Is(err, ErrWriteTooLarge) {
		t.Fatalf("got %v, want ErrWriteTooLarge", err)
	}
	if len(w.calls) != 0 {
		t.Fatalf("got %d Write calls, want 0", len(w.calls))
	}
}

func TestWriteNativeExactLimit(t *testing.T) {
	var w recordingWriter
	if err := WriteNative(&w, jsonMessage(t, TypeResponse, MaxNativeWrite)); err != nil {
		t.Fatalf("WriteNative: %v", err)
	}
	if len(w.calls) != 1 || len(w.calls[0]) != 4+MaxNativeWrite {
		t.Fatalf("got %d Write calls, want one of %d bytes", len(w.calls), 4+MaxNativeWrite)
	}
}

func TestWriteNativeRequestOverLimit(t *testing.T) {
	var w recordingWriter
	body := jsonMessage(t, TypeRequest, MaxRequest+1)
	if err := WriteNative(&w, body); !errors.Is(err, ErrRequestTooLarge) {
		t.Fatalf("got %v, want ErrRequestTooLarge", err)
	}
	if len(w.calls) != 0 {
		t.Fatalf("got %d Write calls, want 0", len(w.calls))
	}
}

func TestWriteNativeRequestExactLimit(t *testing.T) {
	var w recordingWriter
	if err := WriteNative(&w, jsonMessage(t, TypeRequest, MaxRequest)); err != nil {
		t.Fatalf("WriteNative: %v", err)
	}
	if len(w.calls) != 1 {
		t.Fatalf("got %d Write calls, want 1", len(w.calls))
	}
}

func TestWriteNativeResponseOverRequestLimit(t *testing.T) {
	var w recordingWriter
	if err := WriteNative(&w, jsonMessage(t, TypeResponse, 300<<10)); err != nil {
		t.Fatalf("WriteNative: %v", err)
	}
	if len(w.calls) != 1 {
		t.Fatalf("got %d Write calls, want 1", len(w.calls))
	}
}

func TestWriteNativeBadJSONInBand(t *testing.T) {
	var w recordingWriter
	if err := WriteNative(&w, bytes.Repeat([]byte{'x'}, MaxRequest+1)); err == nil {
		t.Fatal("got no error")
	}
	if len(w.calls) != 0 {
		t.Fatalf("got %d Write calls, want 0", len(w.calls))
	}
}

func TestWriteNativeEmpty(t *testing.T) {
	for name, body := range map[string][]byte{"nil": nil, "empty": {}} {
		t.Run(name, func(t *testing.T) {
			var w recordingWriter
			if err := WriteNative(&w, body); !errors.Is(err, ErrEmptyMessage) {
				t.Fatalf("got %v, want ErrEmptyMessage", err)
			}
			if len(w.calls) != 0 {
				t.Fatalf("got %d Write calls, want 0", len(w.calls))
			}
		})
	}
}

func TestWriteNativeSingleWrite(t *testing.T) {
	var w recordingWriter
	body := []byte(`{"v":1,"type":"event"}`)
	if err := WriteNative(&w, body); err != nil {
		t.Fatalf("WriteNative: %v", err)
	}
	if len(w.calls) != 1 {
		t.Fatalf("got %d Write calls, want 1", len(w.calls))
	}
	if want := AppendNative(nil, body); !bytes.Equal(w.calls[0], want) {
		t.Fatalf("wrote %x, want %x", w.calls[0], want)
	}
	if len(w.calls[0]) != 4+len(body) {
		t.Fatalf("call of %d bytes, want %d", len(w.calls[0]), 4+len(body))
	}
}

func TestWriteNativeOnOSPipe(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	defer r.Close()

	// The large body is over the pipe buffer, so the write must block and go on
	// while the reader drains it.
	bodies := [][]byte{
		jsonMessage(t, TypeEvent, 64),
		jsonMessage(t, TypeResponse, MaxNativeWrite),
		jsonMessage(t, TypeRequest, MaxRequest),
	}
	writeErr := make(chan error, 1)
	go func() {
		defer w.Close()
		for _, body := range bodies {
			if err := WriteNative(w, body); err != nil {
				writeErr <- err
				return
			}
		}
		writeErr <- nil
	}()

	for i, want := range bodies {
		got, err := ReadNative(r)
		if err != nil {
			t.Fatalf("frame %d: %v", i, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("frame %d: got %d bytes, want the %d bytes written", i, len(got), len(want))
		}
	}
	if err := <-writeErr; err != nil {
		t.Fatalf("WriteNative: %v", err)
	}
	if _, err := ReadNative(r); err != io.EOF {
		t.Fatalf("end of stream: got %v, want io.EOF", err)
	}
}

// failingWriter fails each Write with err.
type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestWriteNativeWriteError(t *testing.T) {
	t.Run("writer error", func(t *testing.T) {
		boom := errors.New("boom")
		if err := WriteNative(failingWriter{boom}, []byte("{}")); !errors.Is(err, boom) {
			t.Fatalf("got %v, want boom", err)
		}
	})
	t.Run("pipe with no reader", func(t *testing.T) {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatalf("os.Pipe: %v", err)
		}
		defer w.Close()
		r.Close()
		if err := WriteNative(w, []byte("{}")); !errors.Is(err, syscall.EPIPE) {
			t.Fatalf("got %v, want EPIPE", err)
		}
	})
}

func TestCheckWriteSize(t *testing.T) {
	tests := []struct {
		name string
		body []byte
		want error
	}{
		{"nil", nil, ErrEmptyMessage},
		{"empty", []byte{}, ErrEmptyMessage},
		{"one byte is not parsed", []byte("x"), nil},
		{"bad JSON at the request limit is not parsed", bytes.Repeat([]byte{'x'}, MaxRequest), nil},
		{"request at limit", jsonMessage(t, TypeRequest, MaxRequest), nil},
		{"request one over", jsonMessage(t, TypeRequest, MaxRequest+1), ErrRequestTooLarge},
		{"request at write limit", jsonMessage(t, TypeRequest, MaxNativeWrite), ErrRequestTooLarge},
		{"request one over write limit", jsonMessage(t, TypeRequest, MaxNativeWrite+1), ErrWriteTooLarge},
		{"response one over request limit", jsonMessage(t, TypeResponse, MaxRequest+1), nil},
		{"event one over request limit", jsonMessage(t, TypeEvent, MaxRequest+1), nil},
		{"control one over request limit", jsonMessage(t, TypeControl, MaxRequest+1), nil},
		{"response at write limit", jsonMessage(t, TypeResponse, MaxNativeWrite), nil},
		{"response one over write limit", jsonMessage(t, TypeResponse, MaxNativeWrite+1), ErrWriteTooLarge},
		{"no type in the band", []byte(`{"pad":"` + strings.Repeat("x", MaxRequest) + `"}`), ErrBadEnvelope},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := CheckWriteSize(tt.body); !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}

	t.Run("bad JSON in the band fails closed", func(t *testing.T) {
		if err := CheckWriteSize(bytes.Repeat([]byte{'x'}, MaxRequest+1)); err == nil {
			t.Fatal("got no error")
		}
	})
}
