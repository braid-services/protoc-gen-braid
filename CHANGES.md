# Changes

Each release says what broke and how to move, what was added, and what was
fixed. A change to the code the plugin writes is a change to an
application's API, and says so.

## v0.1.0 (unreleased)

The first release of `braid.services/protoc-gen-braid`: a protoc plugin
that writes, from a protobuf service marked as a process's contract, the
process's typed address, a handler interface with a method per rpc, and
the actor and supervisor's child that run a handler, over
braid.services/proc and braid.services/actor.

It is pre-1.0: a minor release may change the generated API, and its
notes say how to move. It requires proc v0.1.0 and actor v0.1.0.

```sh
go get -tool braid.services/protoc-gen-braid@v0.1.0
```

[docs/DESIGN.md](docs/DESIGN.md) says why each part is as it is, and
[docs/INVARIANTS.md](docs/INVARIANTS.md) what the plugin promises.

### Coming from floatdrop/grpcproc v0.17.0

The plugin is `protoc-gen-grpcproc` at v0.17.0, moved onto proc and
actor. To move:

- Install `braid.services/protoc-gen-braid` in place of
  `github.com/floatdrop/grpcproc/cmd/protoc-gen-grpcproc`, and in
  `buf.gen.yaml` run `["go", "tool", "protoc-gen-braid"]`. It writes
  `<name>_braid.pb.go`: delete the `_grpcproc.pb.go` files.
- The options are `braid/v1/options.proto`'s: `(braid.v1.process)` and
  `(braid.v1.send)`, in place of `grpcproc.v1`'s, their fields as they
  were. Copy the file in place of `grpcproc/v1/options.proto` as the
  README says, into a buf module the generation leaves out. Their numbers are 51101, not 51001, so a proto still marked with
  the old options gets nothing.
- Topics are not generated (D7): the `(grpcproc.v1.topic)` option is gone
  until pubsub moves to braid. Drop the rpc, and name the topic by hand.
- A send's `<Rpc>After` is gone, with the process timer proc no longer
  has (D8): `t := time.AfterFunc(d, func() { _ = addr.Note(ctx, p, req) })`,
  and `defer t.Stop()` in the process function.
- `Handle<S>Call` and `Handle<S>Message` are unexported: run a handler
  with `Run<S>(h)`, or `<S>Child(newHandler)` under a supervisor, in place
  of an actor whose `HandleCall` and `HandleMessage` hand to them. A
  message the process takes other than through its address is declared
  as a send of the contract.
- `<S>Handler` embeds actor's `Initializer`, `Terminator`, `DownHandler`
  and `ExitedHandler` (D12): an implementation embeds
  `Unimplemented<S>Handler`, by value, or writes all four.
- An rpc may be named `HandleCall`, `HandleMessage`, `CallLink` or
  `CallMonitor`, which no longer collide with anything.

### Added

- `Run<S>(h)`, which runs a handler as an actor through actor's `Serve`,
  its `Init`, `Terminate`, `HandleDown` and `HandleExited` included, and
  `<S>Child`, a supervisor's child registered under the process's name
  that builds its handler afresh at every start.

### Fixed

What v0.17.0 let through, all of it generated code that did not compile
or addressed the wrong process:

- Names were checked against one proto file: two files of one Go package
  could declare one identifier, or two of their processes register under
  one name. The Go package is checked now, its files only imported
  included.
- A process's name under another's prefix (`room:lobby` beside `room:`),
  and a prefix beginning another, registered under names both address.
- A generated identifier could be an enum value's Go name (`Room_Addr` of
  `enum Room { Addr = 0; }`, beside `go_name: "Room_"`), an enum's name or
  value map, a proto2 default's constant, or an extension's variable.
- A generated function's parameter (`c`, `ctx`, `from`, `req`, `s`, `p`,
  `m`) hid a package of that name a request or reply is declared in, which
  its body then could not name.
- A process with no rpcs imported `context`, which nothing used.
