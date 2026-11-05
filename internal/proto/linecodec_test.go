package proto

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

// repeatReader returns an endless stream of the byte b. Tests cut it with
// io.LimitReader, so a 64 MiB input needs no 64 MiB buffer.
type repeatReader struct{ b byte }

func (r repeatReader) Read(p []byte) (int, error) {
	if len(p) > 0 {
		p[0] = r.b
		for done := 1; done < len(p); done *= 2 {
			copy(p[done:], p[:done])
		}
	}
	return len(p), nil
}

// recordingWriter keeps each Write call as one element.
type recordingWriter struct{ calls [][]byte }

func (w *recordingWriter) Write(p []byte) (int, error) {
	w.calls = append(w.calls, bytes.Clone(p))
	return len(p), nil
}

// wantCalls fails the test unless w saw n Write calls.
func (w *recordingWriter) wantCalls(t *testing.T, n int) {
	t.Helper()
	if len(w.calls) != n {
		t.Fatalf("got %d Write calls, want %d", len(w.calls), n)
	}
}

// partialReaders wrap a reader so that it gives short reads.
var partialReaders = map[string]func(io.Reader) io.Reader{
	"one byte":      iotest.OneByteReader,
	"half":          iotest.HalfReader,
	"data with EOF": iotest.DataErrReader,
}

// readerFunc turns a function into an io.Reader.
type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// jsonMessage returns a valid envelope of the given type and of exactly size
// bytes.
func jsonMessage(t *testing.T, typ string, size int) []byte {
	t.Helper()
	head := `{"v":1,"id":"m1","type":"` + typ + `","pad":"`
	const tail = `"}`
	frame := len(head) + len(tail)
	if size < frame {
		t.Fatalf("size %d is under the frame of %d", size, frame)
	}
	return []byte(head + strings.Repeat("x", size-frame) + tail)
}

func TestLineRoundTrip2MiB(t *testing.T) {
	msg := jsonMessage(t, TypeResponse, 2<<20)
	var stream bytes.Buffer
	if err := WriteLine(&stream, msg); err != nil {
		t.Fatalf("WriteLine: %v", err)
	}
	lr := NewLineReader(&stream)
	got, err := lr.ReadLine()
	if err != nil {
		t.Fatalf("ReadLine: %v", err)
	}
	if !bytes.Equal(got, msg) {
		t.Fatalf("got %d bytes, want the %d bytes written", len(got), len(msg))
	}
	if _, err := lr.ReadLine(); err != io.EOF {
		t.Fatalf("second ReadLine: got %v, want io.EOF", err)
	}
}

func TestLineExactLimit(t *testing.T) {
	stream := io.MultiReader(
		io.LimitReader(repeatReader{'a'}, MaxLineRead),
		strings.NewReader("\nnext\n"),
	)
	lr := NewLineReader(stream)
	got, err := lr.ReadLine()
	if err != nil {
		t.Fatalf("ReadLine: %v", err)
	}
	if n := bytes.Count(got, []byte{'a'}); n != MaxLineRead || len(got) != MaxLineRead {
		t.Fatalf("got %d bytes with %d of 'a', want %d of each", len(got), n, MaxLineRead)
	}
	next, err := lr.ReadLine()
	if err != nil || string(next) != "next" {
		t.Fatalf("next line: got %q, %v", next, err)
	}
}

func TestLineOverLimit(t *testing.T) {
	stream := io.MultiReader(
		io.LimitReader(repeatReader{'a'}, MaxLineRead+1),
		strings.NewReader("\nnext\n"),
	)
	lr := NewLineReader(stream)
	for _, call := range []string{"first", "second"} {
		if got, err := lr.ReadLine(); !errors.Is(err, ErrLineTooLong) || got != nil {
			t.Fatalf("%s ReadLine: got %d bytes, %v, want ErrLineTooLong", call, len(got), err)
		}
	}
}

// TestLineLimitEdges uses a small limit and buffer to reach each path of the
// bound check, including a line that crosses fragments.
func TestLineLimitEdges(t *testing.T) {
	const limit, bufferSize = 32, 16
	tests := []struct {
		name  string
		input string
		want  error
	}{
		{"under limit", strings.Repeat("a", limit-1) + "\n", nil},
		{"at limit", strings.Repeat("a", limit) + "\n", nil},
		{"at limit on a fragment edge", strings.Repeat("a", 2*bufferSize) + "\n", nil},
		{"one over with newline", strings.Repeat("a", limit+1) + "\n", ErrLineTooLong},
		{"far over", strings.Repeat("a", 10*limit) + "\n", ErrLineTooLong},
		{"at limit without newline", strings.Repeat("a", limit), io.ErrUnexpectedEOF},
		{"one over without newline", strings.Repeat("a", limit+1), ErrLineTooLong},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lr := &LineReader{br: bufio.NewReaderSize(strings.NewReader(tt.input), bufferSize), max: limit}
			got, err := lr.ReadLine()
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
			if tt.want == nil && string(got)+"\n" != tt.input {
				t.Fatalf("got %d bytes, want the input without its newline", len(got))
			}
		})
	}
}

// serveLimit is the line limit of serveLines. It is small because
// TestLineOverLimit proves the real size, and serveLines proves isolation.
const serveLimit = 64

// serveLines is a host-side loop: it echoes each line and closes conn on the
// first error, as the host does for one socket.
func serveLines(conn net.Conn, result chan<- error) {
	defer conn.Close()
	lr := &LineReader{br: bufio.NewReaderSize(conn, lineBufferSize), max: serveLimit}
	for {
		line, err := lr.ReadLine()
		if err == nil {
			err = WriteLine(conn, line)
		}
		if err != nil {
			result <- err
			return
		}
	}
}

func TestLineOverLimitClosesOnlyThatConnection(t *testing.T) {
	deadline := time.Now().Add(10 * time.Second)
	badClient, badServer := net.Pipe()
	goodClient, goodServer := net.Pipe()
	defer badClient.Close()
	defer goodClient.Close()
	// The server ends need it too: if the limit fails, the echo has no reader.
	for _, c := range []net.Conn{badClient, badServer, goodClient, goodServer} {
		if err := c.SetDeadline(deadline); err != nil {
			t.Fatalf("SetDeadline: %v", err)
		}
	}

	badResult := make(chan error, 1)
	goodResult := make(chan error, 1)
	go serveLines(badServer, badResult)
	go serveLines(goodServer, goodResult)

	goodReader := NewLineReader(goodClient)
	roundTrip := func(msg string) {
		t.Helper()
		if err := WriteLine(goodClient, []byte(msg)); err != nil {
			t.Fatalf("write %q: %v", msg, err)
		}
		got, err := goodReader.ReadLine()
		if err != nil || string(got) != msg {
			t.Fatalf("echo of %q: got %q, %v", msg, got, err)
		}
	}

	roundTrip("before")

	if err := WriteLine(badClient, bytes.Repeat([]byte{'a'}, serveLimit+1)); err != nil {
		t.Fatalf("write overlong line: %v", err)
	}
	if err := <-badResult; !errors.Is(err, ErrLineTooLong) {
		t.Fatalf("bad connection ended with %v, want ErrLineTooLong", err)
	}
	drained, err := io.Copy(io.Discard, badClient)
	if err != nil || drained != 0 {
		t.Fatalf("bad connection is not closed: read %d bytes, %v", drained, err)
	}

	roundTrip("after")
	roundTrip("after again")

	if err := goodClient.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := <-goodResult; err != io.EOF {
		t.Fatalf("good connection ended with %v, want io.EOF", err)
	}
}

func TestLinePartialReads(t *testing.T) {
	const input = `{"v":1}` + "\n" + `{"v":2,"type":"event"}` + "\n"
	for name, wrap := range partialReaders {
		t.Run(name, func(t *testing.T) {
			lr := NewLineReader(wrap(strings.NewReader(input)))
			for _, want := range strings.Split(strings.TrimSuffix(input, "\n"), "\n") {
				got, err := lr.ReadLine()
				if err != nil || string(got) != want {
					t.Fatalf("got %q, %v, want %q", got, err, want)
				}
			}
			if _, err := lr.ReadLine(); err != io.EOF {
				t.Fatalf("end of stream: got %v, want io.EOF", err)
			}
		})
	}
}

func TestLineManyMessages(t *testing.T) {
	sizes := []int{
		1, 2,
		lineBufferSize - 2, lineBufferSize - 1, lineBufferSize, lineBufferSize + 1,
		2*lineBufferSize - 1, 2 * lineBufferSize, 2*lineBufferSize + 1,
		3, 5 * lineBufferSize, 7,
	}
	var stream bytes.Buffer
	for i, size := range sizes {
		msg := bytes.Repeat([]byte{byte('a' + i)}, size)
		if err := WriteLine(&stream, msg); err != nil {
			t.Fatalf("WriteLine %d: %v", i, err)
		}
	}
	lr := NewLineReader(&stream)
	for i, size := range sizes {
		got, err := lr.ReadLine()
		if err != nil {
			t.Fatalf("ReadLine %d: %v", i, err)
		}
		if !bytes.Equal(got, bytes.Repeat([]byte{byte('a' + i)}, size)) {
			t.Fatalf("message %d: got %d bytes, want the %d bytes written", i, len(got), size)
		}
	}
	if _, err := lr.ReadLine(); err != io.EOF {
		t.Fatalf("end of stream: got %v, want io.EOF", err)
	}
}

func TestLineBlankLine(t *testing.T) {
	lr := NewLineReader(strings.NewReader("\n\nnext\n"))
	for range 2 {
		if got, err := lr.ReadLine(); !errors.Is(err, ErrEmptyMessage) || got != nil {
			t.Fatalf("got %q, %v, want ErrEmptyMessage", got, err)
		}
	}
	got, err := lr.ReadLine()
	if err != nil || string(got) != "next" {
		t.Fatalf("next line: got %q, %v", got, err)
	}
}

func TestLineCarriageReturnStays(t *testing.T) {
	got, err := NewLineReader(strings.NewReader("{}\r\n")).ReadLine()
	if err != nil || string(got) != "{}\r" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestLineCleanEOF(t *testing.T) {
	tests := map[string]string{"empty stream": "", "after a line": "one\n"}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			lr := NewLineReader(strings.NewReader(input))
			if input != "" {
				if _, err := lr.ReadLine(); err != nil {
					t.Fatalf("ReadLine: %v", err)
				}
			}
			if _, err := lr.ReadLine(); err != io.EOF {
				t.Fatalf("got %v, want io.EOF", err)
			}
		})
	}
}

func TestLineTruncatedAtEOF(t *testing.T) {
	tests := map[string]string{"only line": `{"v":1`, "after a line": "one\n" + `{"v":1`}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			lr := NewLineReader(strings.NewReader(input))
			if strings.Contains(input, "\n") {
				if _, err := lr.ReadLine(); err != nil {
					t.Fatalf("ReadLine: %v", err)
				}
			}
			if got, err := lr.ReadLine(); err != io.ErrUnexpectedEOF || got != nil {
				t.Fatalf("got %q, %v, want io.ErrUnexpectedEOF", got, err)
			}
		})
	}
}

func TestLineClosedPipe(t *testing.T) {
	t.Run("writer closed reads EOF", func(t *testing.T) {
		pr, pw := io.Pipe()
		pw.Close()
		if _, err := NewLineReader(pr).ReadLine(); err != io.EOF {
			t.Fatalf("got %v, want io.EOF", err)
		}
	})
	t.Run("writer closed inside a line", func(t *testing.T) {
		pr, pw := io.Pipe()
		go func() {
			pw.Write([]byte("partial"))
			pw.Close()
		}()
		if _, err := NewLineReader(pr).ReadLine(); err != io.ErrUnexpectedEOF {
			t.Fatalf("got %v, want io.ErrUnexpectedEOF", err)
		}
	})
	t.Run("writer closed fails WriteLine", func(t *testing.T) {
		_, pw := io.Pipe()
		pw.Close()
		if err := WriteLine(pw, []byte("{}")); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatalf("got %v, want io.ErrClosedPipe", err)
		}
	})
	t.Run("reader closed fails ReadLine", func(t *testing.T) {
		pr, _ := io.Pipe()
		pr.Close()
		if _, err := NewLineReader(pr).ReadLine(); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatalf("got %v, want io.ErrClosedPipe", err)
		}
	})
	t.Run("reader closed fails WriteLine", func(t *testing.T) {
		pr, pw := io.Pipe()
		pr.Close()
		if err := WriteLine(pw, []byte("{}")); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatalf("got %v, want io.ErrClosedPipe", err)
		}
	})
}

func TestLineReadError(t *testing.T) {
	boom := errors.New("boom")

	t.Run("propagates", func(t *testing.T) {
		lr := NewLineReader(iotest.ErrReader(boom))
		if _, err := lr.ReadLine(); !errors.Is(err, boom) {
			t.Fatalf("got %v, want boom", err)
		}
	})

	t.Run("wins over EOF rules inside a line", func(t *testing.T) {
		lr := NewLineReader(io.MultiReader(strings.NewReader("partial"), iotest.ErrReader(boom)))
		if _, err := lr.ReadLine(); !errors.Is(err, boom) {
			t.Fatalf("got %v, want boom", err)
		}
	})

	t.Run("is sticky", func(t *testing.T) {
		// The source fails once and then has data, so only a sticky error
		// keeps the second call from reading a line.
		data := strings.NewReader("next\n")
		reads := 0
		lr := NewLineReader(readerFunc(func(p []byte) (int, error) {
			reads++
			if reads == 1 {
				return 0, boom
			}
			return data.Read(p)
		}))
		for _, call := range []string{"first", "second"} {
			if got, err := lr.ReadLine(); !errors.Is(err, boom) {
				t.Fatalf("%s call: got %q, %v, want boom", call, got, err)
			}
		}
		if reads != 1 {
			t.Fatalf("source read %d times, want 1", reads)
		}
	})
}

func TestLineReaderOwnsBuffer(t *testing.T) {
	// With one byte per read, bufio refills for the second line and writes it
	// over the first. In one big read the first line would stay intact.
	const bufferSize = 16
	tests := map[string]string{
		"one fragment":   "first",
		"many fragments": "abcdefghijklmnopqrstuvwxyz0123456789",
	}
	for name, want := range tests {
		t.Run(name, func(t *testing.T) {
			input := iotest.OneByteReader(strings.NewReader(want + "\nsecond line\n"))
			lr := &LineReader{br: bufio.NewReaderSize(input, bufferSize), max: MaxLineRead}
			first, err := lr.ReadLine()
			if err != nil {
				t.Fatalf("first ReadLine: %v", err)
			}
			if _, err := lr.ReadLine(); err != nil {
				t.Fatalf("second ReadLine: %v", err)
			}
			if string(first) != want {
				t.Fatalf("first line is %q, want %q", first, want)
			}
		})
	}
}

func TestWriteLineSingleWrite(t *testing.T) {
	var w recordingWriter
	msg := []byte(`{"v":1}`)
	if err := WriteLine(&w, msg); err != nil {
		t.Fatalf("WriteLine: %v", err)
	}
	w.wantCalls(t, 1)
	if want := `{"v":1}` + "\n"; string(w.calls[0]) != want {
		t.Fatalf("wrote %q, want %q", w.calls[0], want)
	}
	if string(msg) != `{"v":1}` {
		t.Fatalf("WriteLine changed its input to %q", msg)
	}
}

func TestWriteLineCompactsEmbeddedNewline(t *testing.T) {
	raw := readFixture(t, "valid/response_error.json")
	if !bytes.Contains(raw, []byte("\n")) {
		t.Fatal("the fixture has no newline, so this test proves nothing")
	}
	var w recordingWriter
	if err := WriteLine(&w, raw); err != nil {
		t.Fatalf("WriteLine: %v", err)
	}
	w.wantCalls(t, 1)
	out := w.calls[0]
	if n := bytes.Count(out, []byte("\n")); n != 1 || !bytes.HasSuffix(out, []byte("\n")) {
		t.Fatalf("output has %d newlines, want only the last byte: %q", n, out)
	}
	sameJSON(t, out, raw)
}

// TestWriteLineCompactKeepsBytes pins what json.Compact does on this toolchain:
// it changes whitespace only, so a relayed value keeps its bytes and its size.
func TestWriteLineCompactKeepsBytes(t *testing.T) {
	const value = `{"text":"<&>` + "\u2028\u2029" + `","escaped":"\u003c\u2028\/",` +
		`"big":12345678901234567890,"float":1.0e2,"dup":1,"dup":2}`
	spaced := strings.NewReplacer(`,"`, ",\n  \"", `{"`, "{\n  \"").Replace(value) + "\n"
	var w recordingWriter
	if err := WriteLine(&w, []byte(spaced)); err != nil {
		t.Fatalf("WriteLine: %v", err)
	}
	if got := string(w.calls[0]); got != value+"\n" {
		t.Fatalf("got  %q\nwant %q", got, value+"\n")
	}
}

func TestWriteLineRejectsBadCompact(t *testing.T) {
	tests := map[string]string{
		"newline only":      "\n",
		"newline in string": "{\"a\":\"x\ny\"}",
		"two values":        "{\"a\":1}\n{\"b\":2}",
		"not JSON":          "not\njson",
	}
	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			var w recordingWriter
			if err := WriteLine(&w, []byte(input)); err == nil {
				t.Fatal("got no error")
			}
			w.wantCalls(t, 0)
		})
	}
}

func TestWriteLineRejectsEmpty(t *testing.T) {
	for name, raw := range map[string][]byte{"nil": nil, "empty": {}} {
		t.Run(name, func(t *testing.T) {
			var w recordingWriter
			if err := WriteLine(&w, raw); !errors.Is(err, ErrEmptyMessage) {
				t.Fatalf("got %v, want ErrEmptyMessage", err)
			}
			w.wantCalls(t, 0)
		})
	}
}

func TestWriteLineOverLimit(t *testing.T) {
	var w recordingWriter
	if err := WriteLine(&w, make([]byte, MaxLineRead+1)); !errors.Is(err, ErrLineTooLong) {
		t.Fatalf("got %v, want ErrLineTooLong", err)
	}
	w.wantCalls(t, 0)
}
