# Changes

Each release says what broke and how to move, what was added, and what was
fixed. A change to the code the plugin writes is a change to an
application's API, and says so.

## v0.7.0 (2026-12-21)

The generated API, the accepted contracts and `options.proto` are
unchanged. No regeneration is needed for this upgrade.

Requires [actor v0.7.0](https://github.com/braid-services/actor/releases/tag/v0.7.0).
An actor told to exit finishes its current handler but does not handle
queued messages. Wait for a reply before stopping an actor if the work
must finish.

Requires Go 1.27.5 and [proc v0.7.0](https://github.com/braid-services/proc/releases/tag/v0.7.0).
`Receive` now reports an exit before queued mail. To finish queued work,
ask the process to stop with a message rather than calling `Exit`.

```sh
go get -tool braid.services/protoc-gen-braid@v0.7.0
```

## v0.6.0 (2026-12-16)

Requires actor v0.6.0. The plugin generates the same code and reads the
same options as v0.5.0. No regeneration is needed for this upgrade.

Requires [proc v0.6.0](https://github.com/braid-services/proc/releases/tag/v0.6.0).
Its wire is compatible with v0.5.0, but `proc.Info` now contains a slice.
Compare individual fields and use `proc.PID` rather than `proc.Info` as a map key.

```sh
go get -tool braid.services/protoc-gen-braid@v0.6.0
```

## v0.5.0 (2026-12-12)

For braid.services/proc v0.5.0, whose wire is new: a cluster moves to it all
at once. The code the plugin writes, and the options it reads, are v0.4.0's:
code generated with v0.4.0 builds with actor v0.5.0.

```sh
go get -tool braid.services/protoc-gen-braid@v0.5.0
```

### Breaking

- Requires braid.services/proc v0.5.0 and actor v0.5.0. proc v0.5.0
  changed the wire: a node of proc v0.5 and one of an earlier release refuse
  each other's links. Stop the cluster and start it again on v0.5, or start
  v0.5 nodes as a cluster of their own and move the work to it. [proc's
  notes](https://github.com/braid-services/proc/blob/v0.5.0/CHANGES.md#v050-2026-12-12)
  list what else it breaks.

## v0.4.0 (2026-12-10)

For braid.services/proc v0.4.1, whose wire is v0.4.0's: a cluster moves
to it all at once. The code the plugin writes, and the options it reads,
are v0.3.0's: code generated with v0.3.0 builds with actor v0.4.0. From
this release, the plugin's minor version is proc's.

```sh
go get -tool braid.services/protoc-gen-braid@v0.4.0
```

### Breaking

- Requires braid.services/proc v0.4.1 and actor v0.4.0. proc v0.4.0
  changed the wire: a node of proc v0.4 and one of an earlier release
  refuse each other's links. Stop the cluster and start it again on
  v0.4, or start v0.4 nodes as a cluster of their own and move the work
  to it, as [proc's
  notes](https://github.com/braid-services/proc/blob/v0.4.0/CHANGES.md#v040-2026-12-10)
  say.

## v0.3.0 (2026-12-09)

For braid.services/actor v0.3.0, whose handlers take a context and the
message. The handler a contract's processes implement takes them too, as
protoc-gen-go-grpc's server methods do, and the address gains a stub
bound to its caller. The wire is unchanged.

```sh
go get -tool braid.services/protoc-gen-braid@v0.3.0
```

### Breaking

- Requires braid.services/actor v0.3.0 and braid.services/proc v0.3.0.
- `SHandler`'s methods take `ctx` and the request:

  | v0.2 | v0.3 |
  |---|---|
  | `Ping(p *proc.Process[proto.Message], m proc.Msg[proto.Message], req *Ping) (*Pong, error)` | `Ping(ctx context.Context, req *Ping) (*Pong, error)` |
  | `Clear(p *proc.Process[proto.Message], m proc.Msg[proto.Message]) error` | `Clear(ctx context.Context) error` |
  | `Init(p *proc.Process[proto.Message]) error`, and the other lifecycle methods | `Init(ctx context.Context) error`, as actor v0.3.0's |

  What used `p` uses `proc.Self(ctx)`, what used `m.From`
  `proc.Sender(ctx)`, and what used `m.Context(p.Context())` `ctx`.
- An rpc may not be named `From`, which the address now has.

### Added

- `SStub`, the address bound to the node or process it calls as:
  `SAddr.From(from)`, whose methods take only `ctx` and the request.

## v0.2.0 (2026-12-08)

For braid.services/proc v0.2.0, whose `Hooks` is a struct of funcs, and
actor v0.2.0. The code the plugin writes, and the options it reads, are
v0.1.0's.

```sh
go get -tool braid.services/protoc-gen-braid@v0.2.0
```

### Breaking

- Requires braid.services/actor v0.2.0 and braid.services/proc v0.2.1.
  proc v0.2.0 made `Hooks` a struct of funcs and removed `NopHooks` and
  `JoinHooks`: code that implements proc's `Hooks`, or uses either, moves
  as
  [proc's notes](https://github.com/braid-services/proc/blob/v0.2.0/CHANGES.md#v020-2026-12-08)
  say.

### Fixed

- The README copied `options.proto` with `cp`, which gave the copy the
  module cache's read-only mode, so the next copy over it, an upgrade's,
  failed with "Permission denied". It copies with `cp -f`.

## v0.1.0 (2026-12-05)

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

- The generated code is written over braid.services/proc and
  braid.services/actor: a handler's methods take `*proc.Process`,
  `proc.Msg` and `proc.Caller` in place of grpcproc's. Move the
  application to them first, as
  [proc's notes](https://github.com/braid-services/proc/blob/v0.1.0/CHANGES.md)
  and
  [actor's](https://github.com/braid-services/actor/blob/v0.1.0/CHANGES.md)
  say.
- Install `braid.services/protoc-gen-braid` in place of
  `github.com/floatdrop/grpcproc/cmd/protoc-gen-grpcproc` (`go get -tool
  github.com/floatdrop/grpcproc/cmd/protoc-gen-grpcproc@none` removes the
  old one), and in
  `buf.gen.yaml` run `["go", "tool", "protoc-gen-braid"]`. It writes
  `<name>_braid.pb.go`: delete the `_grpcproc.pb.go` files.
- The options are `braid/v1/options.proto`'s: `(braid.v1.process)` and
  `(braid.v1.send)`, in place of `grpcproc.v1`'s, their fields as they
  were. Copy the file in place of `grpcproc/v1/options.proto` as the
  README says, into a buf module the generation leaves out. Their numbers
  are 51101, not 51001, so a proto still marked with the old options gets
  nothing.
- Topics are not generated: the `(grpcproc.v1.topic)` option is gone
  until pubsub moves to braid, and braid has no pubsub yet. A contract
  with topics stays on grpcproc, or drops them for sends the application
  fans out itself.
- A send's `<Rpc>After` is gone, with the process timer proc no longer
  has: `t := time.AfterFunc(d, func() { _ = addr.Note(ctx, p, req) })`,
  with `t` kept on the handler and stopped in its `Terminate`, so that it
  stops when the process ends, not when the method that set it returns.
- `Handle<S>Call` and `Handle<S>Message` are unexported: run a handler
  with `Run<S>(h)`, or `<S>Child` under a supervisor (`<S>Child(newHandler)`
  for a process with a name, `(id, newHandler)` with a prefix,
  `(name, newHandler)` with neither), in place
  of an actor whose `HandleCall` and `HandleMessage` hand to them. A
  message the process takes other than through its address is declared
  as a send of the contract.
- `<S>Handler` embeds actor's `Initializer`, `Terminator`, `DownHandler`
  and `ExitedHandler`: an implementation embeds
  `Unimplemented<S>Handler`, by value, or writes all four. One that embeds
  a nil `*Unimplemented<S>Handler`, harmless at v0.17.0 while it
  implemented every rpc, compiles and panics in `Init` at every start.
- `Run<S>` and `<S>Child` are new names in the Go package: an identifier
  of the package already so named is refused, and is renamed, or the
  service given a `go_name`.
- An rpc may be named `HandleCall`, `HandleMessage`, `CallLink` or
  `CallMonitor`, or `<Send>After` beside a send, which no longer collide
  with anything.

### Added

- `Run<S>(h)`, which runs a handler as an actor through actor's `Serve`,
  its `Init`, `Terminate`, `HandleDown` and `HandleExited` included, and
  `<S>Child`, a supervisor's child registered under the name the process
  is addressed by, that builds its handler afresh at every start.
- `Unimplemented<S>Handler`'s `Init`, `Terminate`, `HandleDown` and
  `HandleExited`, which do what an actor without them does.

### Fixed

What v0.17.0 let through, generated code that did not compile or
addressed the wrong process, and what it refused that is fine:

- Names were checked against one proto file: two files of one Go package
  could declare one identifier, or two of their processes register under
  one name. The package's files in the request are checked now, those
  only imported included (`docs/DESIGN.md`, The checks).
- A process's name under another's prefix (`room:lobby` beside `room:`),
  and a prefix beginning another, registered under names both address.
- A generated identifier could be an enum value's Go name (`Room_Addr` of
  `enum Room { Addr = 0; }`, beside `go_name: "Room_"`), an enum's name or
  value map, a proto2 default's constant, or an extension's variable.
- A generated function's parameter (`c`, `ctx`, `from`, `req`, `s`, `p`,
  `m`) hid a package of that name a request or reply is declared in, which
  its body then could not name.
- A process with no rpcs imported `context`, which nothing used.
- A proto3 `optional` field was taken for a oneof's, so its wrapper's Go
  name, which protoc-gen-go does not write, was refused as declared.
