# Invariants

What `protoc-gen-braid` promises, a section each, as the code keeps it
now. Each says where the code keeps the promise and which tests fail when
it does not: every test named under **Guards** failed when the invariant
was broken on purpose (the edit is under **Broken on purpose**), and says
so in the line above its func (`// Guards I07.`). `scripts/invariants.sh`
fails CI when an invariant has no guard, or a guard names none.

IDs are stable: an invariant that goes keeps its number retired, and a new
one takes the next.

The breaks were made on 2026-12-05, each an edit of
`internal/protocgen/protocgen.go`, run and undone. After each edit the
test protos' code was generated again (`buf generate`), as a change to the
generator is committed, so `TestGenerate`'s comparison with
`testpb/gen_braid.pb.go` held and what failed is what checks the code's
meaning. "testpb does not build" is a break whose code does not compile
against the tests that use it.

- [I01](#i01-a-file-gets-code-for-its-processes-and-nothing-else): A file gets code for its processes, and nothing else
- [I02](#i02-nothing-generated-is-named-as-what-the-file-declares): Nothing generated is named as what the file declares
- [I03](#i03-an-rpc-is-not-named-as-a-method-the-generated-code-needs): An rpc is not named as a method the generated code needs
- [I04](#i04-each-rpc-has-a-method-of-its-own): Each rpc has a method of its own
- [I05](#i05-go_name-is-an-exported-go-identifier): `go_name` is an exported Go identifier
- [I06](#i06-a-contract-is-what-a-process-does-no-streaming-and-a-send-answers-nothing): A contract is what a process does: no streaming, and a send answers nothing
- [I07](#i07-a-message-is-dispatched-by-its-type-to-one-rpc-of-each-kind): A message is dispatched by its type, to one rpc of each kind
- [I08](#i08-what-no-rpc-takes-is-answered-errtype-or-dropped): What no rpc takes is answered `ErrType`, or dropped
- [I09](#i09-a-process-is-named-one-way-and-no-two-of-a-file-alike): A process is named one way, and no two of a file alike
- [I10](#i10-an-address-and-a-child-agree-on-the-registered-name): An address and a child agree on the registered name
- [I11](#i11-a-request-with-no-fields-is-left-out-of-the-signatures): A request with no fields is left out of the signatures
- [I12](#i12-a-handler-runs-as-an-actor-its-lifecycle-methods-part-of-its-interface): A handler runs as an actor, its lifecycle methods part of its interface
- [I13](#i13-a-proto-comment-is-the-doc-of-what-it-declares): A proto comment is the doc of what it declares
- [I14](#i14-the-same-input-writes-the-same-code): The same input writes the same code
- [I15](#i15-the-plugin-takes-proto2-proto3-and-editions-to-2023): The plugin takes proto2, proto3 and editions to 2023

## I01 A file gets code for its processes, and nothing else

A file protoc asks for gets `<name>_braid.pb.go` when a service of it is
marked `braid.v1.process`, with the code of those services only; a file
with none gets no file, and a file only imported gets none, processes and
all.

- **Enforced by:** `Generate` (`f.Generate`), `generateFile` (the services
  marked, and none)
- **Guards:** TestGenerate, TestGenerateNothingElse
- **Broken on purpose:** a file only imported generated:
  TestGenerateNothingElse. A file with no process given a file:
  TestGenerate, TestGenerateNothingElse. The service without the option
  generated: TestGenerate.

## I02 Nothing generated is named as what the file declares

An identifier a service's code declares (`service.idents`) is not the Go
name protoc-gen-go gives a message of the file, nested or not, an enum or
a oneof field's wrapper, nor one another service's code declares: the
service is refused, naming the identifier and what has it. A process with
no name or prefix declares no `SProcess`, `SAt` or `SGlobal`, so a message
may be named so.

- **Enforced by:** `generateFile` (`taken`), `service.idents`
- **Guards:** TestGenerateRefuses, TestGenerateAllows
- **Broken on purpose:** `taken` not looked up, or no nested enum, oneof
  wrapper or other service's code in it: TestGenerateRefuses each. A
  process with no name declaring `SProcess`, `SAt` and `SGlobal`:
  TestGenerateAllows.

## I03 An rpc is not named as a method the generated code needs

An rpc is not named as a method of `proc.Addr`, which the address embeds
and whose `Call` and `Send` its methods call, nor as a method of the
actor's (`reserved`); other names, `CallLink` say, are left alone.

- **Enforced by:** `check` (`reserved`)
- **Guards:** TestGenerateRefuses, TestGenerateAllows
- **Broken on purpose:** `reserved` not checked: TestGenerateRefuses.
  `CallLink` reserved: TestGenerateAllows.

## I04 Each rpc has a method of its own

Two rpcs of one service whose Go names are one, `foo_bar` and `FooBar`,
are refused, naming both.

- **Enforced by:** `check` (`methods`)
- **Guards:** TestGenerateRefuses
- **Broken on purpose:** the check dropped: TestGenerateRefuses.

## I05 `go_name` is an exported Go identifier

A service's `go_name`, which its generated identifiers begin with, is an
exported Go identifier, or the service is refused.

- **Enforced by:** `check` (`token.IsIdentifier`, `token.IsExported`)
- **Guards:** TestGenerateRefuses
- **Broken on purpose:** the check dropped: TestGenerateRefuses.

## I06 A contract is what a process does: no streaming, and a send answers nothing

A process takes messages and answers calls, so a streaming rpc, either
way, is refused; and a send, marked `braid.v1.send`, returns
`google.protobuf.Empty`, or is refused.

- **Enforced by:** `check`
- **Guards:** TestGenerateRefuses
- **Broken on purpose:** streaming left alone: TestGenerateRefuses. A send
  returning anything: TestGenerateRefuses.

## I07 A message is dispatched by its type, to one rpc of each kind

`HandleSCall` hands a call to the call rpc that takes its type, and
`HandleSMessage` a send to the send rpc that does; so no two rpcs of one
kind take one message, and a call and a send may.

- **Enforced by:** `check` (`inputs`), `dispatch`
- **Guards:** TestGenerateRefuses, TestGenerateAllows,
  TestRunUnderASupervisor
- **Broken on purpose:** two rpcs of one kind taking one message:
  TestGenerateRefuses. A call and a send refused for one: TestGenerateAllows.
  Each kind's first rpc dispatched only: TestGenerateAllows,
  TestRunUnderASupervisor.

## I08 What no rpc takes is answered `ErrType`, or dropped

A call of a type the service has no call for is answered `proc.ErrType`;
a message of a type it has no send for is logged and dropped, and the
process goes on. `UnimplementedSHandler` answers its calls `proc.ErrType`
and logs and drops its sends.

- **Enforced by:** `generateService` (`HandleSCall`'s and
  `HandleSMessage`'s ends, `UnimplementedSHandler`)
- **Guards:** TestGenerate, TestRunUnderASupervisor
- **Broken on purpose:** a call of no call's type answered
  `context.Canceled`: TestGenerate, TestRunUnderASupervisor. A message of
  no send's type ending the process: TestRunUnderASupervisor.
  `Unimplemented`'s call answered `context.Canceled`, or its send ending
  the process: TestRunUnderASupervisor each.

## I09 A process is named one way, and no two of a file alike

A process has a `name` or a `prefix`, or neither, not both; and two
processes of a file with names do not register under one.

- **Enforced by:** `check`, `generateFile` (`registered`)
- **Guards:** TestGenerateRefuses
- **Broken on purpose:** a name and a prefix both: TestGenerateRefuses.
  Two processes under one name: TestGenerateRefuses.

## I10 An address and a child agree on the registered name

`SAt` addresses, on a node, the name `SChild` registers the process under:
`SProcess`, the `name`, or `SProcess(id)`, the `prefix` and the id; and
`SGlobal` the global name of it. `SChild` of a process with neither
registers under the name it is given.

- **Enforced by:** `generateService`
- **Guards:** TestGenerate, TestRunUnderASupervisor
- **Broken on purpose:** `SAt` addressing the global name:
  TestRunUnderASupervisor. `SChild` of a prefix registering as the id, or
  of a name anonymous: TestGenerate, TestRunUnderASupervisor each.

## I11 A request with no fields is left out of the signatures

An rpc whose request has no fields takes none in its address method, its
handler method or the dispatch, which pass an empty one; a request with
an extension range carries something, and is passed.

- **Enforced by:** `check` (`rpc.empty`), `handlerReq`, `describe`,
  `dispatch`
- **Guards:** TestGenerate, TestGenerateAllows
- **Broken on purpose:** every request passed: TestGenerate,
  TestGenerateDocs, and testpb does not build. A request with an extension
  range left out: TestGenerateAllows.

## I12 A handler runs as an actor, its lifecycle methods part of its interface

`RunS(h)` runs h through `actor.Serve`, so its `Init`, `Terminate`,
`HandleDown` and `HandleExited` run as under `actor.Run`; `SHandler`
embeds actor's `Initializer`, `Terminator`, `DownHandler` and
`ExitedHandler`, so one of another signature does not compile, and
`UnimplementedSHandler` does nothing in them. `SChild` builds a handler
afresh at every start.

- **Enforced by:** `generateService`, `lifecycle`
- **Guards:** TestGenerate, TestRunUnderASupervisor
- **Broken on purpose:** the interfaces not embedded, nor written on
  `Unimplemented`: TestGenerate. One handler built for every start:
  TestGenerate, TestRunUnderASupervisor.

## I13 A proto comment is the doc of what it declares

An rpc's leading comment is its address method's doc, and a service's a
further paragraph of its address's; an rpc with none, or a blank one, gets
a doc that says what the method does.

- **Enforced by:** `leading`, `trimmed`, `doc`
- **Guards:** TestGenerate, TestGenerateDocs
- **Broken on purpose:** the comment never used: TestGenerate,
  TestGenerateDocs. A blank comment used: TestGenerateDocs. The service's
  comment dropped: TestGenerateDocs.

## I14 The same input writes the same code

The code follows the proto: services in the file's order, rpcs in the
service's. A map is only looked up, never ranged over to write.

- **Enforced by:** `generateFile`, `generateService`
- **Guards:** TestGenerateIsStable
- **Broken on purpose:** services written in a map's order:
  TestGenerateIsStable.

## I15 The plugin takes proto2, proto3 and editions to 2023

It declares proto3's optional fields and editions from proto2 to 2023,
so protoc and buf hand it files of each.

- **Enforced by:** `Generate`
- **Guards:** TestGenerate
- **Broken on purpose:** editions ending at proto3: TestGenerate. Proto3's
  optional not declared: TestGenerate.
