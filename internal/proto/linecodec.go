package proto

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// MaxLineRead is the largest line, without its newline, on a Unix socket link.
const MaxLineRead = 64 << 20

// lineBufferSize is the only buffer a LineReader keeps between reads.
const lineBufferSize = 64 << 10

// ErrLineTooLong means a line is over MaxLineRead. The rest of the stream is not
// a message, so the caller closes that connection.
var ErrLineTooLong = errors.New("proto: line over limit")

// LineReader reads newline-terminated messages. It is not safe for concurrent
// use. It never closes the reader.
type LineReader struct {
	br  *bufio.Reader
	max int
	err error
}

// NewLineReader returns a LineReader on r with the limit MaxLineRead.
func NewLineReader(r io.Reader) *LineReader {
	return &LineReader{br: bufio.NewReaderSize(r, lineBufferSize), max: MaxLineRead}
}

// ReadLine returns the next line without its newline. The caller owns the slice.
// A line of exactly the limit passes. A blank line returns ErrEmptyMessage, and
// the next call reads the next line. It returns io.EOF at a line boundary and
// io.ErrUnexpectedEOF inside a line. ErrLineTooLong and a read error are sticky.
func (lr *LineReader) ReadLine() ([]byte, error) {
	if lr.err != nil {
		return nil, lr.err
	}
	var line []byte
	for {
		frag, err := lr.br.ReadSlice('\n')
		n := len(line) + len(frag)
		if err == nil {
			n-- // The newline does not count.
		}
		if n > lr.max {
			lr.err = ErrLineTooLong
			return nil, lr.err
		}
		line = append(line, frag...)
		switch err {
		case nil:
			line = line[:len(line)-1]
			if len(line) == 0 {
				return nil, ErrEmptyMessage
			}
			return line, nil
		case bufio.ErrBufferFull:
			// The line continues in the next fragment.
		case io.EOF:
			if len(line) == 0 {
				return nil, io.EOF
			}
			return nil, io.ErrUnexpectedEOF
		default:
			lr.err = err
			return nil, lr.err
		}
	}
}

// WriteLine writes raw and a newline in one Write call. A newline inside raw
// would split the message, so such a message is compacted first. Compact changes
// only whitespace between tokens, and it fails if raw is not one JSON value.
// WriteLine does not write if it fails a check.
func WriteLine(w io.Writer, raw []byte) error {
	switch {
	case len(raw) == 0:
		return ErrEmptyMessage
	case len(raw) > MaxLineRead:
		return ErrLineTooLong
	}
	var buf bytes.Buffer
	buf.Grow(len(raw) + 1)
	if bytes.IndexByte(raw, '\n') >= 0 {
		if err := json.Compact(&buf, raw); err != nil {
			return fmt.Errorf("proto: compact line: %w", err)
		}
	} else {
		buf.Write(raw)
	}
	buf.WriteByte('\n')
	_, err := w.Write(buf.Bytes())
	return err
}
