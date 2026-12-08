package testpb_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"braid.services/actor"
	"braid.services/proc"
	"braid.services/proc/proctest"

	"braid.services/protoc-gen-braid/internal/protocgen/testpb"
)

// echo implements Echo but Clear, and counts its starts in Init and its
// ends in Terminate. It hands over who sent each Ping. A note "fail" ends
// it.
type echo struct {
	testpb.UnimplementedEchoHandler
	starts, ends *atomic.Int64
	pinged       chan<- proc.PID
	notes        int64
}

func (e *echo) Init(context.Context) error {
	e.starts.Add(1)
	return nil
}

func (e *echo) Terminate(context.Context, error) { e.ends.Add(1) }

func (e *echo) Ping(ctx context.Context, req *testpb.Ping) (*testpb.Pong, error) {
	e.pinged <- proc.Sender(ctx)
	return &testpb.Pong{N: req.GetN()}, nil
}

func (e *echo) Count(context.Context) (*testpb.Pong, error) { return &testpb.Pong{N: e.notes}, nil }

func (e *echo) Note(_ context.Context, req *testpb.Note) error {
	if req.GetText() == "fail" {
		return errors.New("asked to fail")
	}
	e.notes++
	return nil
}

type room struct {
	testpb.UnimplementedRoomHandler
}

// Bounce pings the echo on its node, as the room, with one more.
func (room) Bounce(ctx context.Context, req *testpb.Ping) (*testpb.Pong, error) {
	self := proc.Self(ctx)
	return testpb.EchoAt(self.PID().Node).From(self).Ping(ctx, &testpb.Ping{N: req.GetN() + 1})
}

type sink struct {
	testpb.UnimplementedSinkHandler
	flushed chan<- struct{}
}

func (s sink) Flush(context.Context) error {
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
// another node, and through its stub from a node and from a handler; and
// Unimplemented's, which answers a call ErrType.
// Guards I07, I08, I10, I12, I17.
func TestRunUnderASupervisor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := proctest.New(t, "a", "b")
		a, b := c.Node("a"), c.Node("b")
		ctx := t.Context()
		starts, ends := &atomic.Int64{}, &atomic.Int64{}
		flushed, pinged := make(chan struct{}, 1), make(chan proc.PID, 1)
		if _, err := actor.Supervise(a, actor.Spec{Children: []actor.ChildSpec{
			testpb.EchoChild(func() *echo { return &echo{starts: starts, ends: ends, pinged: pinged} }),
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
		if from := <-pinged; from != b.PID() {
			t.Fatalf("a Ping from b came from %v", from)
		}
		// A stub calls as what it is bound to; the handler is given who.
		if r, err := e.From(b).Ping(ctx, &testpb.Ping{N: 8}); err != nil || r.GetN() != 8 {
			t.Fatalf("Ping through a stub: %v %v", r, err)
		}
		if from := <-pinged; from != b.PID() {
			t.Fatalf("a stub of b called from %v", from)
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

		lobby, ok := a.Whereis(testpb.RoomProcess("lobby"))
		if !ok {
			t.Fatal("no lobby room")
		}
		if r, err := testpb.RoomAt("a", "lobby").From(b).Bounce(ctx, &testpb.Ping{N: 1}); err != nil || r.GetN() != 2 {
			t.Fatalf("Bounce: %v %v", r, err)
		}
		if from := <-pinged; from != lobby {
			t.Fatalf("the room's stub called from %v, not the room, %v", from, lobby)
		}
		if _, err := testpb.RoomAt("a", "idle").Bounce(ctx, b, &testpb.Ping{}); !errors.Is(err, proc.ErrType) {
			t.Fatalf("Bounce to Unimplemented: %v, want ErrType", err)
		}
		if err := testpb.SinkAddrOf(proc.Name{Node: "a", Name: "sink"}).Flush(ctx, b); err != nil {
			t.Fatal(err)
		}
		<-flushed

		// A stub never bound fails, as does one bound to no process.
		if _, err := (testpb.EchoStub{}).Ping(ctx, &testpb.Ping{}); err == nil {
			t.Fatal("a stub never bound called")
		}
		if err := e.From(proc.Self(ctx)).Clear(ctx); err == nil {
			t.Fatal("a stub of no process sent")
		}
	})
}
