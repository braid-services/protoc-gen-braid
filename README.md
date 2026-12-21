<p align="center"><img src="https://raw.githubusercontent.com/braid-services/.github/main/braid.svg" alt="" width="100%"></p>

# protoc-gen-braid

A protoc plugin for [braid.services/proc](https://github.com/braid-services/proc)
and [braid.services/actor](https://github.com/braid-services/actor): a
process's contract is a protobuf service, and the plugin writes its Go,
the typed address callers use and the handler interface the process
implements, so a process is declared in proto rather than wired by hand.

It is pre-1.0: until 1.0 a minor release may change the generated API,
and [CHANGES.md](CHANGES.md) says what changed and how to move.

## What it writes

For each service marked `braid.v1.process`, a file
`<name>_braid.pb.go` beside protoc-gen-go's, with, for a service `Echo`:

- `EchoAddr`, the address: a method per rpc, a call answered with its
  reply, `Ping(ctx, from, *Ping) (*Pong, error)`, or a send nothing
  answers, `Note(ctx, from, *Note) error`; and `EchoAddrOf(target)`;
- `EchoStub`, the address bound to the node or process it calls as,
  `EchoAt("a").From(node)`, whose methods take only `ctx` and the
  request, `Ping(ctx, *Ping) (*Pong, error)`;
- for a process with a name, `EchoProcess`, the name, `EchoAt(node)` and
  `EchoGlobal()`; for one with a prefix, the same taking an id;
- `EchoHandler`, what the process implements: a method per rpc, which
  takes the message's context and the request,
  `Ping(ctx, *Ping) (*Pong, error)`, as protoc-gen-go-grpc's server
  method for the rpc does; and actor's `Init`, `Terminate`, `HandleDown`
  and `HandleExited`;
- `UnimplementedEchoHandler`, to embed, which answers the calls an
  implementation leaves out `proc.ErrType`, drops the sends, and does
  nothing in the lifecycle methods;
- `RunEcho(h)`, which runs a handler as an actor, and `EchoChild`, a
  supervisor's child registered under the process's name.

A call of a type the contract has no call for is answered
`proc.ErrType`; a send of one is logged and dropped.

## A contract

```proto
syntax = "proto3";

package echo.v1;

import "braid/v1/options.proto";
import "google/protobuf/empty.proto";

option go_package = "example.com/app/gen/echo/v1;echov1";

message Ping {
  int64 n = 1;
}

message Pong {
  int64 n = 1;
}

message Note {
  string text = 1;
}

message Count {}

message Clear {}

// Echo answers pings, and takes notes.
service Echo {
  option (braid.v1.process) = {name: "echo"};
  rpc Ping(echo.v1.Ping) returns (Pong);
  rpc Count(echo.v1.Count) returns (Pong);
  rpc Note(echo.v1.Note) returns (google.protobuf.Empty) {
    option (braid.v1.send) = true;
  }
  rpc Clear(echo.v1.Clear) returns (google.protobuf.Empty) {
    option (braid.v1.send) = true;
  }
}
```

An rpc is a call, answered with its response, or a send, marked
`braid.v1.send`, which returns `google.protobuf.Empty`. A message is
dispatched by its type, so an rpc's request is commonly a message of its
name, which inside the service is qualified (`echo.v1.Ping`), as the bare
name is the rpc's. A request with no fields, `Count` and `Clear`, is left
out of the signatures: `echo.Count(ctx, from)`. A process named per instance says
`{prefix: "room:"}` instead of a name, and gets `RoomAt(node, id)`. A
service without the option is left alone, so a gRPC service and a
process can share a file.

## Generating

Use Go 1.27.5 or later. The plugins are tools of the application's
module, at the versions its generated code is written for:

```sh
go get -tool google.golang.org/protobuf/cmd/protoc-gen-go braid.services/protoc-gen-braid
```

The options are `braid/v1/options.proto`, whose Go is the plugin
module's. An application copies the file into its proto tree, where buf
finds it, and leaves it out of its own generation:

```sh
mkdir -p third_party/braid/v1
cp -f "$(go list -m -f '{{.Dir}}' braid.services/protoc-gen-braid)/proto/braid/v1/options.proto" third_party/braid/v1/
```

```yaml
# buf.yaml
version: v2
modules:
  - path: proto
  - path: third_party
lint:
  use:
    - STANDARD
  except:
    - SERVICE_SUFFIX
    - RPC_REQUEST_STANDARD_NAME
    - RPC_RESPONSE_STANDARD_NAME
    - RPC_REQUEST_RESPONSE_UNIQUE
  ignore:
    - third_party
```

```yaml
# buf.gen.yaml
version: v2
inputs:
  - directory: proto
plugins:
  - local: ["go", "tool", "protoc-gen-go"]
    out: .
    opt: module=example.com/app
  - local: ["go", "tool", "protoc-gen-braid"]
    out: .
    opt: module=example.com/app
```

`buf generate` then writes `gen/echo/v1/echo.pb.go` and
`gen/echo/v1/echo_braid.pb.go`. The copy goes stale when the plugin is
upgraded; CI can check it:

```sh
diff third_party/braid/v1/options.proto "$(go list -m -f '{{.Dir}}' braid.services/protoc-gen-braid)/proto/braid/v1/options.proto"
```

The four lint rules buf's `STANDARD` has for gRPC that a contract breaks
by design: a process is `Echo`, not `EchoService`; a request is its
message, not `PingRequest`; and every send returns `Empty`.

## A program

The handler implements what it handles, and the generated code does the
rest: the dispatch from a message's type to its method, the actor, the
supervisor's child, and the address. A method's `ctx` carries the
caller's metadata and deadline; `proc.Self(ctx)` is the process, and
`proc.Sender(ctx)` who sent the message.

```go
package main

import (
	"context"
	"fmt"

	"braid.services/actor"
	"braid.services/proc"

	echov1 "example.com/app/gen/echo/v1"
)

// counter answers pings, and counts the notes it is sent. The rest of the
// contract, Clear, is UnimplementedEchoHandler's.
type counter struct {
	echov1.UnimplementedEchoHandler
	notes int64
}

func (*counter) Ping(_ context.Context, req *echov1.Ping) (*echov1.Pong, error) {
	return &echov1.Pong{N: req.GetN()}, nil
}

func (c *counter) Count(context.Context) (*echov1.Pong, error) {
	return &echov1.Pong{N: c.notes}, nil
}

func (c *counter) Note(context.Context, *echov1.Note) error {
	c.notes++
	return nil
}

func main() {
	ctx := context.Background()
	node, err := proc.NewNode(proc.Config{Name: "a"})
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

	// Its address on node "a", called from node: a method per rpc.
	echo := echov1.EchoAt("a").From(node)
	pong, err := echo.Ping(ctx, &echov1.Ping{N: 7})
	fmt.Println(pong.GetN(), err)
	for range 3 {
		if err := echo.Note(ctx, &echov1.Note{Text: "hello"}); err != nil {
			panic(err)
		}
	}
	count, err := echo.Count(ctx)
	fmt.Println(count.GetN(), err)
	// It prints:
	// 7 <nil>
	// 3 <nil>
}
```

The same program is `internal/protocgen/testpb/readme_test.go`, an
example the tests run over the test protos' `Echo`, this contract in
another package; and `scripts/readme.sh` follows this README in a new
module.

## More

- The guide on braid.services:
  [contracts in protobuf](https://braid.services/docs/contracts), and a
  [service built with one](https://braid.services/docs/build).
- [docs/DESIGN.md](docs/DESIGN.md): the forms a contract takes, what is
  generated and why, and the rules the plugin holds a contract to.
- [docs/INVARIANTS.md](docs/INVARIANTS.md): what the plugin promises, and
  the tests that hold it to that.
- [CHANGES.md](CHANGES.md): what each release changed, and how to move
  from floatdrop/grpcproc's `protoc-gen-grpcproc`.
- [RELEASING.md](RELEASING.md): how a release is made.

MIT licensed.
