// Package client connects directly to an Engine v1 Unix socket, without HTTP.
// Each engine serves one controller. Share a Client across goroutines and close
// it when finished. Lost connections are not retried or replayed.
package client

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"

	"git.tryst.online/potato/litmus-controller/client/pb"
	"google.golang.org/protobuf/proto"
)

const maxFrame = 1 << 20

// Error is an engine rejection. Inspect Code rather than parsing Message.
type Error struct{ Code, Message string }

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Client multiplexes calls and unsolicited events. Construct it with Dial.
type Client struct {
	conn    net.Conn
	write   sync.Mutex
	mu      sync.Mutex
	next    uint64
	pending map[uint64]chan *pb.Response
	subs    map[chan *pb.Event]struct{}
	done    chan struct{}
}

// Dial connects and authenticates. The context does not own the connection
// after Dial returns. Canceling a call does not undo work already admitted.
func Dial(ctx context.Context, socket, token string) (*Client, error) {
	if socket == "" || token == "" {
		return nil, errors.New("engine socket and token required")
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", socket)
	if err != nil {
		return nil, err
	}
	c := newClient(conn)
	r, err := c.call(ctx, &pb.Request{Call: &pb.Request_Authenticate{Authenticate: token}})
	if err == nil && r.GetOk() == nil {
		err = errors.New("unexpected authentication reply")
	}
	if err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func newClient(conn net.Conn) *Client {
	c := &Client{conn: conn, pending: make(map[uint64]chan *pb.Response), subs: make(map[chan *pb.Event]struct{}), done: make(chan struct{})}
	go c.readLoop()
	return c
}
func (c *Client) Close() error          { return c.conn.Close() }
func (c *Client) Done() <-chan struct{} { return c.done }

func readFrame(r io.Reader, m proto.Message) error {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return err
	}
	size := binary.LittleEndian.Uint32(header[:])
	if size == 0 || size > maxFrame {
		return fmt.Errorf("invalid frame length %d", size)
	}
	buf := make([]byte, size)
	if _, err := io.ReadFull(r, buf); err != nil {
		return err
	}
	return proto.Unmarshal(buf, m)
}
func writeFrame(w io.Writer, m proto.Message) error {
	buf, err := proto.Marshal(m)
	if err != nil {
		return err
	}
	if len(buf) == 0 || len(buf) > maxFrame {
		return errors.New("invalid frame size")
	}
	var header [4]byte
	binary.LittleEndian.PutUint32(header[:], uint32(len(buf)))
	if _, err = w.Write(header[:]); err != nil {
		return err
	}
	_, err = w.Write(buf)
	return err
}

// Single reader routes replies by ID, never waiting on an HTTP consumer.
func (c *Client) readLoop() {
	defer func() {
		c.conn.Close()
		c.mu.Lock()
		defer c.mu.Unlock()
		close(c.done)
		for id, reply := range c.pending {
			close(reply)
			delete(c.pending, id)
		}
		for sub := range c.subs {
			close(sub)
			delete(c.subs, sub)
		}
	}()
	for {
		r := new(pb.Response)
		if err := readFrame(c.conn, r); err != nil {
			return
		}
		c.mu.Lock()
		if ev := r.GetEvent(); ev != nil && r.RequestId == 0 {
			for sub := range c.subs {
				select {
				case sub <- ev:
				default:
					close(sub)
					delete(c.subs, sub)
				}
			}
		} else if ch := c.pending[r.RequestId]; ch != nil {
			delete(c.pending, r.RequestId)
			ch <- r
		}
		c.mu.Unlock()
	}
}

func (c *Client) call(ctx context.Context, req *pb.Request) (*pb.Response, error) {
	reply := make(chan *pb.Response, 1)
	c.write.Lock()
	if err := ctx.Err(); err != nil {
		c.write.Unlock()
		return nil, err
	}
	c.mu.Lock()
	c.next++
	req.RequestId = c.next
	c.pending[req.RequestId] = reply
	c.mu.Unlock()
	err := writeFrame(c.conn, req)
	c.write.Unlock()
	defer func() { c.mu.Lock(); delete(c.pending, req.RequestId); c.mu.Unlock() }()
	if err != nil {
		return nil, err
	}
	select {
	case r, ok := <-reply:
		if !ok {
			return nil, io.ErrClosedPipe
		}
		if e := r.GetError(); e != nil {
			return nil, &Error{e.Code, e.Message}
		}
		return r, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Subscribe returns a live-only, read-only feed. A full buffer closes that feed.
func (c *Client) Subscribe() (<-chan *pb.Event, func()) {
	sub := make(chan *pb.Event, 64)
	c.mu.Lock()
	select {
	case <-c.done:
		close(sub)
	default:
		c.subs[sub] = struct{}{}
	}
	c.mu.Unlock()
	return sub, func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if _, ok := c.subs[sub]; ok {
			delete(c.subs, sub)
			close(sub)
		}
	}
}
