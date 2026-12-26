package client

import (
	"bytes"
	"context"
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"

	"git.tryst.online/potato/litmus-controller/client/pb"
)

func TestPublicInfoFixture(t *testing.T) {
	var buf bytes.Buffer
	req := &pb.Request{RequestId: 42, Call: &pb.Request_GetEngineInfo{GetEngineInfo: &pb.Empty{}}}
	if err := writeFrame(&buf, req); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(buf.Bytes(), []byte{4, 0, 0, 0, 8, 42, 0x1a, 0}) {
		t.Fatalf("get_engine_info frame: %x", buf.Bytes())
	}
}

func TestConcurrentCallsAndEvent(t *testing.T) {
	left, right := net.Pipe()
	c := newClient(left)
	defer c.Close()
	defer right.Close()
	right.SetDeadline(time.Now().Add(3 * time.Second))
	events, stop := c.Subscribe()
	defer stop()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	results := make(chan error, 2)
	for _, id := range []uint32{1, 2} {
		go func() { _, err := c.Bot(ctx, id); results <- err }()
	}
	var a, b pb.Request
	for _, req := range []*pb.Request{&a, &b} {
		if err := readFrame(right, req); err != nil {
			t.Fatal(err)
		}
	}
	if a.RequestId == b.RequestId || a.RequestId == 0 || b.RequestId == 0 {
		t.Fatal("invalid correlation IDs")
	}
	if err := writeFrame(right, &pb.Response{Body: &pb.Response_Event{Event: &pb.Event{BotId: 2, Type: "reflex.started"}}}); err != nil {
		t.Fatal(err)
	}
	for _, req := range []*pb.Request{&b, &a} {
		if err := writeFrame(right, &pb.Response{RequestId: req.RequestId, Body: &pb.Response_Bot{Bot: &pb.Bot{Target: &pb.Target{BotId: req.GetGetBot()}}}}); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	select {
	case ev := <-events:
		if ev.GetBotId() != 2 {
			t.Fatal(ev)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func TestAuthenticationError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "engine.sock")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	go func() {
		s, err := l.Accept()
		if err != nil {
			return
		}
		defer s.Close()
		var req pb.Request
		if readFrame(s, &req) != nil || req.GetAuthenticate() != "test" {
			return
		}
		_ = writeFrame(s, &pb.Response{RequestId: req.RequestId, Body: &pb.Response_Error{Error: &pb.Error{Code: "unauthorized"}}})
		<-ctx.Done()
	}()
	_, err = Dial(ctx, path, "test")
	var remote *Error
	if !errors.As(err, &remote) || remote.Code != "unauthorized" {
		t.Fatal(err)
	}
}
