package testpb_test

import (
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/protobuf/proto"

	"braid.services/actor"
	"braid.services/proc"
	"braid.services/proc/proctest"

	"braid.services/protoc-gen-braid/internal/protocgen/testpb"
)

type (
	P = proc.Process[proto.Message]
	M = proc.Msg[proto.Message]
)

// echo implements Echo but Clear, and counts its starts in Init and its
// ends in Terminate. A note "fail" ends it.
type echo struct {
	testpb.UnimplementedEchoHandler
	starts, ends *atomic.Int64
	notes        int64
}

func (e *echo) Init(*P) error {
	e.starts.Add(1)
	return nil
}

func (e *echo) Terminate(*P, error) { e.ends.Add(1) }

func (*echo) Ping(_ *P, _ M, req *testpb.Ping) (*testpb.Pong, error) {
	return &testpb.Pong{N: req.GetN()}, nil
}

func (e *echo) Count(*P, M) (*testpb.Pong, error) { return &testpb.Pong{N: e.notes}, nil }

func (e *echo) Note(_ *P, _ M, req *testpb.Note) error {
	if req.GetText() == "fail" {
		return errors.New("asked to fail")
	}
	e.notes++
	return nil
}

type room struct {
	testpb.UnimplementedRoomHandler
}

func (room) Bounce(_ *P, _ M, req *testpb.Ping) (*testpb.Pong, error) {
	return &testpb.Pong{N: req.GetN() + 1}, nil
}

type sink struct {
	testpb.UnimplementedSinkHandler
	flushed chan<- struct{}
}

func (s sink) Flush(*P, M) error {
	s.flushed <- struct{}{}
	return nil
}

// until polls cond, as time passes in the bubble.
func until(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !cond(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("never: %s", what)
		}
	}
}

// The generated code runs: each service's handler under a supervisor, as
// its Child builds it, called and sent to through its address from
// another node; and Unimplemented's, which answers a call ErrType.
// Guards I07, I08, I10, I12.
func TestRunUnderASupervisor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := proctest.New(t, "a", "b")
		a, b := c.Node("a"), c.Node("b")
		ctx := t.Context()
		starts, ends := &atomic.Int64{}, &atomic.Int64{}
		flushed := make(chan struct{}, 1)
		if _, err := actor.Supervise(a, actor.Spec{Children: []actor.ChildSpec{
			testpb.EchoChild(func() *echo { return &echo{starts: starts, ends: ends} }),
			testpb.RoomChild("lobby", func() room { return room{} }),
			testpb.RoomChild("idle", func() testpb.UnimplementedRoomHandler { return testpb.UnimplementedRoomHandler{} }),
			testpb.SinkChild("sink", func() sink { return sink{flushed: flushed} }),
		}}); err != nil {
			t.Fatal(err)
		}

		e := testpb.EchoAt("a")
		if r, err := e.Ping(ctx, b, &testpb.Ping{N: 7}); err != nil || r.GetN() != 7 {
			t.Fatalf("Ping: %v %v", r, err)
		}
		for range 2 {
			if err := e.Note(ctx, b, &testpb.Note{Text: "x"}); err != nil {
				t.Fatal(err)
			}
		}
		// Unimplemented drops Clear, and a send of no rpc's type is dropped:
		// the echo goes on, its notes kept. A call of a send's type is no call.
		if err := e.Clear(ctx, b); err != nil {
			t.Fatal(err)
		}
		if err := e.Send(ctx, b, &testpb.Pong{}); err != nil {
			t.Fatal(err)
		}
		if r, err := e.Count(ctx, b); err != nil || r.GetN() != 2 {
			t.Fatalf("Count: %v %v", r, err)
		}
		if _, err := e.Call[*testpb.Pong](ctx, b, &testpb.Note{}); !errors.Is(err, proc.ErrType) {
			t.Fatalf("a call of a send's type: %v, want ErrType", err)
		}

		// A send's error ends the echo, Terminate and all; it restarts from a
		// fresh handler, Init and all.
		if err := e.Note(ctx, b, &testpb.Note{Text: "fail"}); err != nil {
			t.Fatal(err)
		}
		until(t, "the echo restarts, its notes gone", func() bool {
			r, err := e.Count(ctx, b)
			return err == nil && r.GetN() == 0
		})
		if begun, ended := starts.Load(), ends.Load(); begun != 2 || ended != 1 {
			t.Fatalf("Init ran %d times, Terminate %d, want 2 and 1", begun, ended)
		}

		if r, err := testpb.RoomAt("a", "lobby").Bounce(ctx, b, &testpb.Ping{N: 1}); err != nil || r.GetN() != 2 {
			t.Fatalf("Bounce: %v %v", r, err)
		}
		if _, err := testpb.RoomAt("a", "idle").Bounce(ctx, b, &testpb.Ping{}); !errors.Is(err, proc.ErrType) {
			t.Fatalf("Bounce to Unimplemented: %v, want ErrType", err)
		}
		if err := testpb.SinkAddrOf(proc.Name{Node: "a", Name: "sink"}).Flush(ctx, b); err != nil {
			t.Fatal(err)
		}
		<-flushed
	})
}
