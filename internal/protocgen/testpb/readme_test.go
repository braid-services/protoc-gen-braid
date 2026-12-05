package testpb_test

import (
	"context"
	"fmt"
	"log/slog"

	"google.golang.org/protobuf/proto"

	"braid.services/actor"
	"braid.services/proc"

	echov1 "braid.services/protoc-gen-braid/internal/protocgen/testpb"
)

// counter answers pings, and counts the notes it is sent. The rest of the
// contract, Clear, is UnimplementedEchoHandler's.
type counter struct {
	echov1.UnimplementedEchoHandler
	notes int64
}

func (*counter) Ping(_ *proc.Process[proto.Message], _ proc.Msg[proto.Message], req *echov1.Ping) (*echov1.Pong, error) {
	return &echov1.Pong{N: req.GetN()}, nil
}

func (c *counter) Count(*proc.Process[proto.Message], proc.Msg[proto.Message]) (*echov1.Pong, error) {
	return &echov1.Pong{N: c.notes}, nil
}

func (c *counter) Note(*proc.Process[proto.Message], proc.Msg[proto.Message], *echov1.Note) error {
	c.notes++
	return nil
}

func Example() {
	ctx := context.Background()
	node, err := proc.NewNode(proc.Config{
		Name:     "a",
		Resolver: proc.StaticResolver{},
		Admit:    proc.AdmitAll,
		Logger:   slog.New(slog.DiscardHandler),
	})
	if err != nil {
		panic(err)
	}
	defer func() { _ = node.Stop(ctx) }()

	// The echo process, registered as "echo", under a supervisor that
	// restarts it with a fresh counter if it fails.
	if _, err := actor.Supervise(node, actor.Spec{Children: []actor.ChildSpec{
		echov1.EchoChild(func() *counter { return &counter{} }),
	}}); err != nil {
		panic(err)
	}

	// Its address, on node "a": a method per rpc.
	echo := echov1.EchoAt("a")
	pong, err := echo.Ping(ctx, node, &echov1.Ping{N: 7})
	fmt.Println(pong.GetN(), err)
	for range 3 {
		if err := echo.Note(ctx, node, &echov1.Note{Text: "hello"}); err != nil {
			panic(err)
		}
	}
	count, err := echo.Count(ctx, node)
	fmt.Println(count.GetN(), err)
	// Output:
	// 7 <nil>
	// 3 <nil>
}
