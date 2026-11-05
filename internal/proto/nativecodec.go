package proto

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Size limits in bytes of body. The 4-byte header of a native frame does not
// count.
const (
	MaxNativeRead  = 64 << 20  // Largest frame from Chrome to the host.
	MaxNativeWrite = 1 << 20   // Largest frame from the host to Chrome.
	MaxRequest     = 256 << 10 // Largest request, on any inner link.
)

// Errors of the native codec.
var (
	// ErrFrameTooLarge means a frame header is over MaxNativeRead. The stream
	// is lost, so the caller stops.
	ErrFrameTooLarge = errors.New("proto: native frame over read limit")
	// ErrWriteTooLarge means a body is over MaxNativeWrite.
	ErrWriteTooLarge = errors.New("proto: native write over limit")
	// ErrRequestTooLarge means a request is over MaxRequest.
	ErrRequestTooLarge = errors.New("proto: request over limit")
)

// ReadNative reads one frame: a 32-bit length in native byte order, then the
// body. It returns io.EOF only at a frame boundary, and io.ErrUnexpectedEOF
// inside a frame. A zero length returns ErrEmptyMessage, and the stream stays in
// sync. A length over MaxNativeRead returns a wrapped ErrFrameTooLarge before
// any allocation for the body.
func ReadNative(r io.Reader) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	n := binary.NativeEndian.Uint32(header[:])
	switch {
	case n == 0:
		return nil, ErrEmptyMessage
	case n > MaxNativeRead:
		return nil, fmt.Errorf("%w: %d bytes", ErrFrameTooLarge, n)
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		if err == io.EOF {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, err
	}
	return body, nil
}

// WriteNative writes one frame in one Write call, so the caller can share w
// through a single writer. It does not write if CheckWriteSize fails.
func WriteNative(w io.Writer, body []byte) error {
	if err := CheckWriteSize(body); err != nil {
		return err
	}
	_, err := w.Write(AppendNative(make([]byte, 0, 4+len(body)), body))
	return err
}

// CheckWriteSize reports whether body may go out, without writing it. It returns
// ErrEmptyMessage, ErrWriteTooLarge, ErrRequestTooLarge, ErrBadEnvelope, or a
// JSON error from PeekRoute. A body over MaxRequest must parse, so that a request
// cannot pass unread. Smaller bodies are not parsed. The host checks a message
// after it adds client, so a daemon sets Envelope.Client to its socket name
// before it checks. Else a request just under MaxRequest passes the daemon, and
// the host closes that socket.
func CheckWriteSize(body []byte) error {
	switch {
	case len(body) == 0:
		return ErrEmptyMessage
	case len(body) > MaxNativeWrite:
		return ErrWriteTooLarge
	case len(body) <= MaxRequest:
		return nil
	}
	route, err := PeekRoute(body)
	if err != nil {
		return err
	}
	if route.Type == TypeRequest {
		return ErrRequestTooLarge
	}
	return nil
}

// AppendNative appends one frame to dst and returns the result. It has no limit.
// It is for callers on the Chrome side of the port, such as test/fakeext, and for
// the host, which calls CheckWriteSize on what it relays.
func AppendNative(dst, body []byte) []byte {
	dst = binary.NativeEndian.AppendUint32(dst, uint32(len(body)))
	return append(dst, body...)
}
