# protoc-gen-braid — design

What a contract is, what the plugin writes from it, and why each part of
it is there. [INVARIANTS.md](INVARIANTS.md) says what it promises and
which tests hold it to that.

## Contracts as services

A process's protocol is a proto `service` marked with an option, and the
Go of it is generated, as gRPC's stubs are:

```proto
service Runner {
  option (braid.v1.process) = {name: "tools"};
  rpc Run(tools.v1.Run) returns (Ran);                       // a call, answered with Ran
  rpc Note(tools.v1.Note) returns (google.protobuf.Empty) {  // a send: nothing answers it
    option (braid.v1.send) = true;
  }
}
```

The rest of what an application would write by hand has a form in the
service:

- A process named per instance, a room as `"room:" + id`, says
  `{prefix: "room:"}` instead of a name, and gets `RoomProcess(id)`,
  `RoomAt(node, id)` and `RoomGlobal(id)`. One with neither is addressed
  by PID, or by the name the application gives its child.
- A request with no fields is left out of the signatures: `Clear(ctx,
  from)` on the address, and `Clear(p, m)` on the handler. A field added
  later changes them, which is when callers should notice.
- A service may not share a name with a message in protobuf, so
  `{go_name: "Relay"}` lets the proto say `RelayProcess` while the Go is
  `RelayAddr`.
- An rpc named as its request is, `Run` and `Note` above, names the
  message qualified, `tools.v1.Run`: inside the service the bare name is
  the rpc's.
- A message the process takes from elsewhere, one it sends itself after a
  `time.AfterFunc` say, is declared as a send, and dispatched like one.
- A service without the option is left alone, so a gRPC service and a
  process can share a file.

A message's full protobuf name is part of the protocol: proc sends a body
under it, and the receiving node looks it up in its registry, so renaming
a message, `Relay` to `RelayEndpoint` say, breaks the wire between nodes of
the two versions even with its fields unchanged: a send of it is a dead
letter there, a call of it is answered `proc.ErrType`. `buf breaking` with
the `FILE` category reports a rename as a deleted message, which is the
signal to watch for. Renaming an rpc changes the Go and not the wire, as
no rpc's name travels.

**Why a service and not a message with a `oneof` of operations.** A
service already states each request with its reply, which is what a
hand-written address repeats and gets out of step with; `buf lint` and
every proto tool understand it; and it has a server side, so a forgotten
rpc is a compile error in the handler rather than a case missing from a
switch. The cost is that the process's mailbox is `proto.Message`: each
request travels as its own message, and the type check moves from the
node's delivery, which checks a typed mailbox's one type, to the
generated dispatch, which answers `proc.ErrType` to a stranger. What a
caller sees is the same. What the service cannot say is written by hand
around the generated types.

## What is generated, and why

Each identifier the plugin declares earns its place: something an
application could not write in a few lines over proc and actor, or would
get wrong. For a service `S` marked `braid.v1.process`:

- **`SAddr`**, an address embedding `proc.Addr[proto.Message]`, with a
  method per rpc. A call written by hand,
  `addr.Call[*Pong](ctx, from, &Ping{})`, names the reply at every call,
  and nothing checks it against what the process answers, nor the request
  against what it takes, since the mailbox is `proto.Message`. The method
  names both once, from the proto: `Ping(ctx, from, *Ping) (*Pong, error)`.
- **`SStub`**, `SAddr.From(from)`: the address bound to the node or
  process it calls as, whose methods are the address's without `from`,
  `Ping(ctx, *Ping) (*Pong, error)`. What holds a process's address, an
  HTTP handler or a struct of an application's, holds a stub and calls it
  as it would a gRPC client; a handler binds `proc.Self(ctx)`. A stub
  never bound, or bound to `proc.Self` of a context of no process, fails
  each call and send with proc's error for a nil `Caller`. `Stub`, not
  `Client`, which protoc-gen-go-grpc writes for a service of the same
  name.
- **`SAddrOf(t)`**, the address of a PID, a `Name` or a `Global`. It is the
  one way to address a process the plugin does not name, and what `SAt`
  and `SGlobal` are written over, so the address's representation stays
  the plugin's.
- **`SProcess`, `SAt` and `SGlobal`**, for a process with a name: the
  name, and the address of the process on a node and of the one holding
  the global name; for a process with a prefix, the same taking an id. The
  name is written once, in the proto, so the address and the child that
  registers it cannot disagree (I10).
- **`SHandler`**, the process's side: a method per rpc, its signature fixed
  by the proto, and actor's four lifecycle interfaces, so a forgotten rpc,
  or an `Init` of another signature, is a compile error (I12). A method
  takes the message's context and its request: a call's,
  `Ping(ctx, *Ping) (*Pong, error)`, is the signature protoc-gen-go-grpc
  writes for the rpc's server method, so a gRPC method's body moves into a
  process unchanged. Two differ: a request with no fields is left out
  (I11), and a send returns only an error, where gRPC's returns `Empty`
  too. What a method needs of the process and the message is in `ctx`
  (`proc.Self`, `proc.Sender`, the metadata and the caller's deadline).
- **`UnimplementedSHandler`**, to embed: it answers `proc.ErrType` to the
  calls an implementation leaves out and logs and drops the sends, so an
  rpc added to the contract breaks no implementation; and it has the
  lifecycle methods `SHandler` requires, doing what an actor without them
  does.
- **`RunS(h)` and `SChild`**, which run a handler as an actor, over
  `actor.Serve`, and as a supervisor's child registered under the
  process's name, its handler built afresh at every start. They are how a
  handler runs: an application writes no `HandleCall` or `HandleMessage`.
- **`handleSCall` and `handleSMessage`**, unexported: the dispatch from a
  message's type to the handler's method, which `RunS` hands
  `actor.Serve`. grpcproc exported them, for an actor's own `HandleCall`
  and `HandleMessage` to hand to; with `RunS` there is no such actor to
  write, and unexported they are no API to keep. A message the process
  takes other than through its address, one it sends itself after a
  `time.AfterFunc` say, is declared as a send of the contract and
  dispatched like one.

And each option says what the service cannot:

- **`name`** and **`prefix`**: what a process registers under on its node,
  one name, or one per instance, `prefix + id`. A process with neither is
  addressed by PID or by a name the application gives `SChild`.
- **`go_name`**: protobuf allows no service and message of one name in a
  package, so a service `RoomProcess` beside a message `Room` says
  `go_name: "Room"`, and its Go is `RoomAddr`, not `RoomProcessAddr`.
- **`send`**: an rpc nothing answers, which returns `google.protobuf.Empty`.

What grpcproc's plugin wrote and this one does not: a send's
`<Rpc>After`, over the process timer proc no longer has, and a topic's
address and name, until pubsub moves to braid, for which number 51102 of
`MethodOptions` stays free.

The options' numbers are 51101, of `ServiceOptions` for `process` and of
`MethodOptions` for `send`, not grpcproc's 51001: protobuf-go panics at
init on two extensions of one message under one number, so a binary may
link grpcproc's contracts and braid's, as a bridge between an old cluster
and a new one would. They are in the range that protobuf's global
extension registry asks a public project not to use, and braid takes no
number from the registry: another project's option at 51101 of either
message cannot be linked into one binary with a contract of braid's.
Moving to registered numbers would change `options.proto` and every
application's copy of it, and every contract would be generated again: a
release that changes the options.

## The checks

What would not compile, or would run other than the proto says, is
refused, naming the rpc or the service; [INVARIANTS.md](INVARIANTS.md) has
each rule and its tests.

- **The scope is the Go package.** The files of one Go package declare
  into one namespace, and their processes run on the same nodes, so the
  identifiers and the registered names are checked across the package's
  files in the request, the files asked for and those only imported alike
  (I02, I09). Two packages' processes may share a name: they are the
  application's to keep apart. A file only imported counts as its code
  would be generated, beside the file asked for, in the same package; a
  process of it that would be refused is passed over, as no code of it can
  exist, and is refused in the run that asks for its file. protoc and buf
  hand a plugin the files of one directory at a time, which a Go package
  usually is; a file of the package that is neither asked for nor
  imported is not seen.
- **What protoc-gen-go declares.** A message's Go name, nested or not, an
  enum's and its `_name` and `_value` maps, an enum value's, a oneof
  field's wrapper (not proto3's `optional`, whose oneof has none), a proto2 default's `Default_` constant and an
  extension's `E_` variable may collide with a generated identifier,
  through `go_name` or a message named so: `RunHue_name`, `RunS` of
  `go_name: "Hue_name"`, is the name map of an enum `RunHue`. Its
  `File_..._proto` variable cannot, as no generated identifier both begins
  with `File_` and ends in `_proto`.
- **Registered names.** Two names alike collide, and so does a name under
  a prefix, `room:lobby` beside `room:`, which `RoomProcess("lobby")`
  registers too, and two prefixes one of which begins the other. A name
  beside a prefix it is not under, `room` beside `room:`, does not.
- **Reserved names.** An rpc is not named as a method of `proc.Addr`,
  which the address embeds (`Addr`, `Call`, `Name`, `Node`, `PID`, `Send`,
  `String`): its method would shadow `Call` and `Send`, which the address's
  methods call, and change what the others mean. Nor `From`, the
  address's own, which makes its stub. Nor as a lifecycle
  method, `Init`, `Terminate`, `HandleDown` or `HandleExited`, which the
  handler interface embeds. `HandleCall` and `HandleMessage` are free: the
  handler is no `actor.Handler`, and `Serve` looks for neither on it.
- **Locals.** The name a package is imported under is protogen's, the last
  element of its import path, which may be any word: `m` or `req` say. A
  generated function's parameters and variables take a `_` after their
  name until no import has it, as they would hide the package from the
  function (I16). The file imports what its code names and nothing else,
  `context` always, which the lifecycle methods take.
- **Dispatch by type.** A message is handed to an rpc by its type, so no
  two rpcs of one kind take one message; a call and a send may (I07).
- **What a process is.** No streaming, and a send returns `Empty` (I06); a
  process has a name, a prefix or neither (I09).

## Installing

The plugin is a tool of the application's module, `go get -tool`, as
protoc-gen-go is: generated code is written against proc's and actor's
API, which the plugin's `go.mod` requires, so the version that generates
is the version the application builds with, and `buf generate` runs the
same plugin on every machine, through `go tool`.

The options are `braid/v1/options.proto`, which a contract imports, and
whose Go, `braidv1`, is the plugin module's. buf resolves an import
from the files of its workspace or from the Buf Schema Registry, where
this repository does not publish, so an application copies the one file,
which imports only `descriptor.proto`, into a directory of its own,
`third_party`, a module of its `buf.yaml` that lint ignores and
`buf.gen.yaml` does not name as an input, so nothing generates its Go
twice. The copy is checked against the module's in CI with `diff`,
so an upgrade of the plugin that changes the options fails the build
rather than generating from a stale copy. The README has the commands and
both files, and `scripts/readme.sh` follows them in CI.

buf's `STANDARD` lint rules are written for gRPC, and a contract breaks
four of them by design, which the README's `buf.yaml` excepts:
`SERVICE_SUFFIX` (a `Runner`, not a `RunnerService`),
`RPC_REQUEST_STANDARD_NAME` and `RPC_RESPONSE_STANDARD_NAME` (a request
is the message, not `RunRequest`), and `RPC_REQUEST_RESPONSE_UNIQUE`
(every send returns `Empty`).
