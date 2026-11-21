//go:build lbatest

package scratch

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

// errCDPClosed means the pipe to Chrome ended.
var errCDPClosed = errors.New("scratch: CDP pipe closed")

const cdpWriteLimit = 5 * time.Second

type cdpReply struct {
	result json.RawMessage
	err    error
}

// cdpClient is a client on Chrome's debug pipe. Each message is JSON with a NUL after
// it. A reader goroutine matches replies by id and skips events, so a caller can send a
// call, do other work, and then wait for the reply.
type cdpClient struct {
	r, w *os.File

	mu      sync.Mutex
	next    int
	waiting map[int]chan cdpReply
	failure error
}

// newCDPClient starts a client that reads r and writes w. It owns both files.
func newCDPClient(r, w *os.File) *cdpClient {
	c := &cdpClient{r: r, w: w, waiting: map[int]chan cdpReply{}}
	go c.read()
	return c
}

// read runs until the pipe ends or a message does not parse. A bad message ends the
// client, because a reply may be lost in it.
func (c *cdpClient) read() {
	in := bufio.NewReader(c.r)
	for {
		raw, err := in.ReadBytes(0)
		if err != nil {
			c.fail(fmt.Errorf("%w: %v", errCDPClosed, err))
			return
		}
		var msg struct {
			ID     *int            `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(raw[:len(raw)-1], &msg); err != nil {
			c.fail(fmt.Errorf("scratch: bad CDP message: %w", err))
			return
		}
		if msg.ID == nil {
			continue // An event.
		}
		reply := cdpReply{result: msg.Result}
		if msg.Error != nil {
			reply.err = fmt.Errorf("scratch: CDP error %d: %s", msg.Error.Code, msg.Error.Message)
		}
		c.mu.Lock()
		if wait, ok := c.waiting[*msg.ID]; ok {
			delete(c.waiting, *msg.ID)
			wait <- reply
		}
		c.mu.Unlock()
	}
}

// fail ends every open wait and all later calls with err.
func (c *cdpClient) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.failure == nil {
		c.failure = err
	}
	for id, wait := range c.waiting {
		delete(c.waiting, id)
		wait <- cdpReply{err: c.failure}
	}
}

// failed reports whether the client has ended: the pipe closed or a message did not
// parse. Every later call then fails at once.
func (c *cdpClient) failed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.failure != nil
}

// cdpCall is one CDP call in flight.
type cdpCall struct {
	method string
	reply  chan cdpReply
}

// Send writes one call and returns at once. An empty session is the browser target.
func (c *cdpClient) Send(session, method string, params any) (*cdpCall, error) {
	c.mu.Lock()
	if c.failure != nil {
		defer c.mu.Unlock()
		return nil, fmt.Errorf("%s: %w", method, c.failure)
	}
	c.next++
	id := c.next
	call := &cdpCall{method: method, reply: make(chan cdpReply, 1)}
	c.waiting[id] = call.reply
	c.mu.Unlock()

	data, err := json.Marshal(struct {
		ID        int    `json:"id"`
		SessionID string `json:"sessionId,omitempty"`
		Method    string `json:"method"`
		Params    any    `json:"params,omitempty"`
	}{id, session, method, params})
	if err == nil {
		_ = c.w.SetWriteDeadline(time.Now().Add(cdpWriteLimit)) // A pipe has deadlines.
		_, err = c.w.Write(append(data, 0))
	}
	if err != nil {
		c.mu.Lock()
		delete(c.waiting, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("scratch: send %s: %w", method, err)
	}
	return call, nil
}

// Wait returns the result of a call, up to limit.
func (call *cdpCall) Wait(limit time.Duration) (json.RawMessage, error) {
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case reply := <-call.reply:
		if reply.err != nil {
			return nil, fmt.Errorf("%s: %w", call.method, reply.err)
		}
		return reply.result, nil
	case <-timer.C:
		return nil, fmt.Errorf("scratch: no reply to %s after %s", call.method, limit)
	}
}

// Call sends one call and waits for its result.
func (c *cdpClient) Call(limit time.Duration, session, method string, params any) (json.RawMessage, error) {
	call, err := c.Send(session, method, params)
	if err != nil {
		return nil, err
	}
	return call.Wait(limit)
}

// Close closes both pipe ends.
func (c *cdpClient) Close() {
	c.w.Close()
	c.r.Close()
}
