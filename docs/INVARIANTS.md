# Invariants

What `protoc-gen-braid` promises, a section each, as the code keeps it
now. Each says where the code keeps the promise and which tests fail when
it does not: every test named under **Guards** failed when the invariant
was broken on purpose (the edit is under **Broken on purpose**), and says
so in the line above its func (`// Guards I07.`). `scripts/invariants.sh`
fails CI when an invariant has no guard, or a guard names none.

IDs are stable: an invariant that goes keeps its number retired, and a new
one takes the next.

The breaks were made on 2026-12-05 (I03's `From` and I17's on
2026-12-08), each an edit of
`internal/protocgen/protocgen.go`, run and undone. After each edit the
test protos' code was generated again (`buf generate`), as a change to the
generator is committed, so `TestGenerate`'s comparison with
`testpb/gen_braid.pb.go` held and what failed is what checks the code's
meaning. "testpb does not build" is a break whose code does not compile
against the tests that use it.

- [I01](#i01-a-file-gets-code-for-its-processes-and-nothing-else): A file gets code for its processes, and nothing else
- [I02](#i02-nothing-generated-is-named-as-what-its-go-package-declares): Nothing generated is named as what its Go package declares
- [I03](#i03-an-rpc-is-not-named-as-a-method-the-generated-code-needs): An rpc is not named as a method the generated code needs
- [I04](#i04-each-rpc-has-a-method-of-its-own): Each rpc has a method of its own
- [I05](#i05-go_name-is-an-exported-go-identifier): `go_name` is an exported Go identifier
- [I06](#i06-a-contract-is-what-a-process-does-no-streaming-and-a-send-answers-nothing): A contract is what a process does: no streaming, and a send answers nothing
- [I07](#i07-a-message-is-dispatched-by-its-type-to-one-rpc-of-each-kind): A message is dispatched by its type, to one rpc of each kind
- [I08](#i08-what-no-rpc-takes-is-answered-errtype-or-dropped): What no rpc takes is answered `ErrType`, or dropped
- [I09](#i09-a-process-is-named-one-way-and-no-two-of-a-go-package-may-share-a-name): A process is named one way, and no two of a Go package may share a name
- [I10](#i10-an-address-and-a-child-agree-on-the-registered-name): An address and a child agree on the registered name
- [I11](#i11-a-request-with-no-fields-is-left-out-of-the-signatures): A request with no fields is left out of the signatures
- [I12](#i12-a-handler-runs-as-an-actor-its-lifecycle-methods-part-of-its-interface): A handler runs as an actor, its lifecycle methods part of its interface
- [I13](#i13-a-proto-comment-is-the-doc-of-what-it-declares): A proto comment is the doc of what it declares
- [I14](#i14-the-same-input-writes-the-same-code): The same input writes the same code
- [I15](#i15-the-plugin-takes-proto2-proto3-and-editions-to-2023): The plugin takes proto2, proto3 and editions to 2023
- [I16](#i16-no-local-hides-an-import-and-every-import-is-used): No local hides an import, and every import is used
- [I17](#i17-a-stub-calls-as-what-it-is-bound-to): A stub calls as what it is bound to

## I01 A file gets code for its processes, and nothing else

A file protoc asks for gets `<name>_braid.pb.go` when a service of it is
marked `braid.v1.process`, with the code of those services only; a file
with none gets no file, and a file only imported gets none, processes and
all.

- **Enforced by:** `Generate` (`f.Generate`, the files with processes),
  `checkPackage` (the services marked)
- **Guards:** TestGenerate, TestGenerateNothingElse
- **Broken on purpose:** a file only imported generated:
  TestGenerateNothingElse. A file with no process given a file: testpb and
  the options' package do not build, since that file imports what it does
  not use; run against the committed code, TestGenerate,
  TestGenerateNothingElse and five others. The service without the option
  generated: TestGenerate.

## I02 Nothing generated is named as what its Go package declares

An identifier a service's code declares (`service.idents`) is not one
protoc-gen-go declares for a file of its Go package, the files asked for
and those only imported alike: a message's, nested or not, an enum's or
its `_name` or `_value` map, an enum value's, a oneof field's wrapper, a
proto2 default's (`Default_`) or an extension's (`E_`); nor one another
service of the package declares. The service is refused, naming the
identifier and what has it. A process with no name or prefix declares no
`SProcess`, `SAt` or `SGlobal`, so a message may be named so; proto3's
`optional`, whose oneof is synthetic, has no wrapper; and a process of a
file only imported that would be refused is passed over, as no code of it
can exist.

- **Enforced by:** `checkPackage` (`taken`), `declared`, `service.idents`
- **Guards:** TestGenerateRefuses, TestGenerateAllows,
  TestGenerateChecksThePackage
- **Broken on purpose:** `taken` not looked up, or another service's code
  not in it: TestGenerateChecksThePackage, TestGenerateRefuses. No nested
  message, nested enum, oneof wrapper, enum value, enum's name or value map, default,
  extension or nested extension in it: TestGenerateRefuses each. Only the
  files asked for checked, or each file alone, or a refused process of a
  file only imported refusing the run, every process of such a file
  passed over, or those after the refused one, another package only
  imported checked, or proto3's optional taken for a wrapper:
  TestGenerateChecksThePackage each. A process with no name
  declaring `SProcess`, `SAt` and `SGlobal`: TestGenerateAllows.

## I03 An rpc is not named as a method the generated code needs

An rpc is not named as a method of `proc.Addr`, which the address embeds
and whose `Call` and `Send` its methods call, nor as the address's own
`From`, which makes its stub, nor as one of the lifecycle
interfaces the handler interface embeds, `Init`, `Terminate`,
`HandleDown` and `HandleExited` (`reserved`); other names, `CallLink`,
`HandleCall` or `HandleMessage` say, are left alone.

- **Enforced by:** `check` (`reserved`)
- **Guards:** TestGenerateRefuses, TestGenerateAllows
- **Broken on purpose:** `reserved` not checked: TestGenerateRefuses.
  `From` not reserved: TestGenerateRefuses.
  `CallLink` reserved, or `HandleCall`: TestGenerateAllows each.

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

`handleSCall` hands a call to the call rpc that takes its type, and
`handleSMessage` a send to the send rpc that does; so no two rpcs of one
kind take one message, and a call and a send may.

- **Enforced by:** `check` (`inputs`), `dispatch`
- **Guards:** TestGenerateRefuses, TestGenerateAllows,
  TestRunUnderASupervisor
- **Broken on purpose:** two rpcs of one kind taking one message:
  TestGenerateRefuses. A call and a send refused for one: TestGenerateAllows,
  TestGenerateHidesNoImport.
  Each kind's first rpc dispatched only: TestGenerateAllows,
  TestRunUnderASupervisor.

## I08 What no rpc takes is answered `ErrType`, or dropped

A call of a type the service has no call for is answered `proc.ErrType`;
a message of a type it has no send for is logged and dropped, and the
process goes on. `UnimplementedSHandler` answers its calls `proc.ErrType`
and logs and drops its sends.

- **Enforced by:** `generateService` (`handleSCall`'s and
  `handleSMessage`'s ends, `UnimplementedSHandler`)
- **Guards:** TestGenerate, TestRunUnderASupervisor
- **Broken on purpose:** a call of no call's type answered
  `context.Canceled`: TestGenerate, TestRunUnderASupervisor. A message of
  no send's type ending the process: TestRunUnderASupervisor.
  `Unimplemented`'s call answered `context.Canceled`, or its send ending
  the process: TestRunUnderASupervisor each.

## I09 A process is named one way, and no two of a Go package may share a name

A process has a `name` or a `prefix`, or neither, not both. No two
processes of a Go package may register under one name: two names alike, a
name under a prefix (`room:lobby` beside `room:`), or two prefixes one of
which begins the other; a name beside a prefix it is not under (`room`
beside `room:`) may. A process with neither registers as the application
says, which is not checked.

- **Enforced by:** `check`, `checkPackage` (`named`), `service.overlaps`
- **Guards:** TestGenerateRefuses, TestGenerateChecksThePackage
- **Broken on purpose:** a name and a prefix both: TestGenerateRefuses. Two
  names alike: TestGenerateRefuses. A name under a prefix:
  TestGenerateChecksThePackage, TestGenerateRefuses. A prefix over a name,
  or a prefix under a prefix checked one way: TestGenerateRefuses each. A
  name refused beside a prefix it begins, and not under one:
  TestGenerateChecksThePackage, TestGenerateRefuses. A name after a prefix
  it is not under refused: TestGenerateChecksThePackage.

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
`HandleDown` and `HandleExited` run as under `actor.Run`, and each rpc's
method is handed the message's context and its request; `SHandler`
embeds actor's `Initializer`, `Terminator`, `DownHandler` and
`ExitedHandler`, so one of another signature does not compile, and
`UnimplementedSHandler` does nothing in them. `SChild` builds a handler
afresh at every start.

- **Enforced by:** `generateService`, `lifecycle`
- **Guards:** TestGenerate, TestRunUnderASupervisor
- **Broken on purpose:** the interfaces not embedded, nor written on
  `Unimplemented`: TestGenerate. One handler built for every start:
  TestGenerate, TestGenerateHidesNoImport, TestRunUnderASupervisor.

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
  TestGenerateIsStable. A package's files generated once for each of its
  files asked for: TestGenerate and five others.

## I15 The plugin takes proto2, proto3 and editions to 2023

It declares proto3's optional fields and editions from proto2 to 2023,
so protoc and buf hand it files of each.

- **Enforced by:** `Generate`
- **Guards:** TestGenerate
- **Broken on purpose:** editions ending at proto3: TestGenerate. Proto3's
  optional not declared: TestGenerate.

## I16 No local hides an import, and every import is used

A parameter, type parameter or variable the code declares is not named as
a package the file imports, which it would hide from its function, so a
package of an rpc's messages may be named `m` or `req`: the local takes a
`_` after its name until no import has it. A package of the
application's named `proto`, `proc`, `actor` or `context` is imported as
`proto1`, say, so the plugin's own keep their names. The file imports what it uses
and nothing else: `context` always, which the lifecycle methods take, and
a send's `google.protobuf.Empty` not at all, so a process with no rpcs
compiles.

- **Enforced by:** `newLocals`, `generateService`
- **Guards:** TestGenerateHidesNoImport
- **Broken on purpose:** locals named as themselves whatever is imported,
  or the type parameter so: TestGenerateHidesNoImport each. `proto`,
  `proc`, `actor` or `context` not imported before the application's:
  TestGenerateHidesNoImport each. A send's reply type
  imported: TestGenerateHidesNoImport, and testpb does not build. The
  package of a request, or of a response, not imported before the locals are
  named: nothing failed, as the other's was the same;
  TestGenerateHidesNoImport has each alone.

## I17 A stub calls as what it is bound to

`SAddr.From(from)` is an `SStub` with a method per rpc, each the address's
of the same name, called with `from` as its sender: `from`'s metadata goes
with it, and the handler's `proc.Sender` is `from`.

- **Enforced by:** `generateService` (the stub)
- **Guards:** TestGenerate, TestRunUnderASupervisor
- **Broken on purpose:** `From` binding nothing, so each method called
  with a nil `Caller`: TestGenerate, and a panic in
  TestRunUnderASupervisor.
