# CLAUDE.md

Guidance for Claude Code (claude.ai/code) working in this repository.

`braid.services/protoc-gen-braid` is a protoc plugin: from a protobuf
service marked as a process's contract, it writes the Go of the process's
typed address, a handler interface with a method per rpc, and the dispatch
from a message to it, over braid.services/proc.

The code is moving here from floatdrop/grpcproc v0.17.0's
`protoc-gen-grpcproc`, which is frozen: nothing is fixed there.
[`PLAN.md`](PLAN.md) is the plan. Its decisions are settled; its phases say
what comes next and when each is done. Read it before starting work, and
keep it current: an open question that is settled moves into the decisions
table, and a phase's step that changes is changed there first.

The layout: `main.go` is the command, `protogen.Options{}.Run` over
`internal/protocgen`, which checks each service marked `braid.v1.process`
and writes its file. `proto/braid/v1/options.proto` is the options a
contract sets, `braid.v1.process` on a service and `braid.v1.send` on an
rpc. `internal/protocgen/testpb` holds the test protos and the Go
generated from them, the plugin's output among it, which compiles against
the proc and actor `go.mod` requires, and `actor_test.go`, which runs that
output under a supervisor on `proctest` nodes;
`internal/protocgen/testdata/image.txtpb` is their descriptors, comments
included, as `buf build` writes them, which the tests hand the plugin as
protoc would. The README's program is `testpb/readme_test.go`'s example,
which `TestREADME` keeps equal to it, and `scripts/readme.sh` follows the
README's setup in a new module, as CI does.

## Working rules

- **Target modern Go.** Invoke the `modern-go-guidelines:use-modern-go` skill
  before writing Go here, and follow it: prefer `slices`, `maps`, `cmp`,
  range-over-func, and the rest of what Go 1.27 offers over legacy patterns.
  (If the skill is not listed, install it:
  `/plugin install modern-go-guidelines@goland-claude-marketplace`.)
- **Never reimplement the standard library.** No hand-rolled `max`/`min`,
  `slices.Contains`, `slices.SortFunc`, `maps.Keys`, `cmp.Or`, `errors.Join`,
  `sync.OnceValue`. If a builtin or stdlib function does it, call it.
- **Dependencies are the standard library, protobuf, braid.services/proc
  and braid.services/actor** (D4), the APIs the generated code is written
  against. What generated code needs of them is changed in them, in
  github.com/braid-services/proc and github.com/braid-services/actor, not
  worked around here.
- **Names on the wire say `braid`** (D5): the options are `braid.v1`, a
  generated file is `<file>_braid.pb.go`.
- **Comments are short.** State what the code does or which invariant it
  carries, in one line where possible. Do not narrate the change, justify the
  edit, compare with the previous version, or record history: the deep
  rationale belongs in `docs/DESIGN.md` and in commit messages.
- **Review every change before committing it.** Run the gate below, then run
  the `code-review` skill over the diff, uncommitted changes included, and act
  on its findings; re-run it after a large follow-up change. A change is not
  finished, and not committed, until both pass. Only a trivial edit to prose
  or a test may skip the review.
- **Check behaviour claims against the code.** A README, godoc or DESIGN
  sentence about what the plugin does is a claim a reviewer verifies line by
  line; write it as one.
- **Before 1.0, prefer the cleaner generated API.** A minor release may
  break it. The release notes say how to move.
- **Before pushing:** fetch `origin/main` and rebase on it, then run the
  gate.

## Commands

```sh
go test -race -count=1 ./...                         # the suite; always with -race
go test -race -count=1 -run '^TestGenerateRefuses$' ./internal/protocgen  # one test
go vet ./... && golangci-lint run ./...              # lint (config in .golangci.yml)
test -z "$(gofmt -l .)"                              # formatting gate
buf lint && buf generate                             # after editing a .proto or the generator
go run github.com/bufbuild/buf/cmd/buf@v1.76.0 build --as-file-descriptor-set --exclude-imports --path internal/protocgen/testpb -o internal/protocgen/testdata/image.txtpb  # after editing the test protos
```

After editing the README's contract, setup or program:

```sh
BUF="go run github.com/bufbuild/buf/cmd/buf@v1.76.0" scripts/readme.sh  # follows it in a new module
```

`buf generate` needs `protoc-gen-go` v1.36.12, the version CI regenerates
with, and runs this checkout's plugin with `go run .`. The test image is
built with buf v1.76.0, which CI pins: another version may record the
options' source spans differently. The plugin reads the
options through `proto/braid/v1/options.pb.go`, so after editing
`options.proto` run `buf generate` twice: the first run rewrites that file
while the plugin may be built from the old one.

The gate, as CI runs it. Run it before committing:

```sh
test -z "$(gofmt -l .)" && go vet ./... && golangci-lint run ./... \
  && scripts/invariants.sh && go test -race -count=1 ./...
```

Then coverage of the generator, which must stay at 100%: the check lists
the statements no test runs, and prints nothing when there are none.

```sh
go test -count=1 -coverprofile=coverage.out -coverpkg=./internal/protocgen ./internal/protocgen >/dev/null \
  && awk 'NR > 1 && $2 > 0 { runs[$1] += $NF } END { for (b in runs) if (runs[b] == 0) print b }' coverage.out
```

To work on the plugin with proc or actor, a `go.work` (ignored by git) in
this directory with `use . ../proc ../actor` builds against the checkouts
beside it.

## Architecture

**A contract is a service.** A service marked `braid.v1.process` is what a
process accepts and answers: each rpc a call, answered with its response,
or a send, marked `braid.v1.send`, which returns `google.protobuf.Empty`. A
service without the option is left alone, so a gRPC service and a process
can share a file. A file with no process gets no file.

**What is written, per service `S`.** `SAddr`, an address embedding
`proc.Addr[proto.Message]` with a method per rpc, and `SAddrOf(Target)`;
for a process with a `name`, `SProcess`, `SAt(node)` and `SGlobal()`, and
for one with a `prefix`, the same taking an id. The process's side is
`SHandler`, an interface with a method per rpc; `handleSCall` and
`handleSMessage`, unexported, which dispatch a message to it by its type;
and `UnimplementedSHandler`,
which answers `proc.ErrType` to every call, logs and drops every send, and
does nothing in the lifecycle methods, for a handler to embed by value.
`SHandler` embeds actor's `Initializer`, `Terminator`, `DownHandler` and
`ExitedHandler` (D12), so a lifecycle method of the wrong signature does
not compile. A request with no fields is left out of the signatures. A
call of a type the service has no call for is answered `proc.ErrType`; a
send of one is logged and dropped. `RunS(h)` runs a handler as an actor,
through `actor.Serve` with `handleSCall` and `handleSMessage`; `SChild` is a
supervisor's child registered as the process's name, `SChild(newHandler)`,
`SChild(id, newHandler)` or `SChild(name, newHandler)` as the process has a
name, a prefix or neither, building its handler afresh at every start.

**Refused, with the rpc or service named.** Streaming; a send that returns
anything but `Empty`; an rpc named as a method of `proc.Addr` or of a
lifecycle interface (`reserved`); two rpcs of one kind taking one message,
since a message is dispatched by its type; two rpcs of one Go name; a
`go_name` that is not an exported identifier; a process with both a name
and a prefix. Across the Go package (`checkPackage`), its files asked for
and only imported: a generated identifier the package declares already
(`declared`), and two processes that may register under one name, a name
under a prefix included (`service.overlaps`). A generated function's
locals take a `_` until no import of the file has their name
(`newLocals`).

## Testing strategy

- **`docs/INVARIANTS.md` is what the plugin promises**, a section each,
  with the code that keeps it and the tests that fail when it is broken on
  purpose, which carry `// Guards I07.` above their func;
  `scripts/invariants.sh` fails CI when an invariant has no guard. A break
  regenerates the test protos' code (`buf generate`), as a change is
  committed, so what fails is what checks the code's meaning, not
  `TestGenerate`'s comparison with the committed file.
- **Two levels.** `internal/protocgen`'s tests hand the plugin the test
  image, edited per case, and check what it writes or refuses;
  `testpb/actor_test.go` runs what it wrote, under a supervisor on
  `proctest` nodes in a `testing/synctest` bubble.
- **Coverage of the generator is at 100% and CI fails below it.**
- **Mutation testing checks that a test fails when the generator
  changes**, which coverage cannot. Weekly (`mutation.yml`), over
  `internal/protocgen`, in proc's two passes: gremlins flips arithmetic,
  comparisons and `++`/`--`; `scripts/mutate.sh` runs go-mutesting's
  mutants that turn a statement into a no-op, empty a branch, or weaken a
  condition (the script's header lists them). Each job fails on a mutant
  that lives unmarked. A survivor gets a test that kills it, or its code is
  deleted, or, when nothing observable changes, it is marked equivalent:
  for gremlins `//nomutant:<type> <reason>` on its line, for the script its
  key and why in `testdata/mutation/equivalent.txt`. Both run locally as
  the workflow runs them:

```sh
ALLOW=testdata/mutation/equivalent.txt scripts/mutate.sh . "$TMPDIR/mutation"
go run github.com/go-gremlins/gremlins/cmd/gremlins@v0.7.0 unleash --exclude-files '/' \
  --timeout-min 60s --threshold-efficacy 100 ./internal/protocgen
```

## Conventions

- **Generated code is generated.** `.pb.go` files come from `buf generate`
  (`buf.yaml`, `buf.gen.yaml`), the `_braid.pb.go` one from this
  checkout's plugin; CI regenerates them and the test image, and fails on
  a diff. `TestGenerate` compares the plugin's output with the committed
  file, so a change to the generator changes `gen_braid.pb.go` in the same
  commit.

## Tooling caveats

- **Generic methods need Go 1.27** (`go.mod` says 1.27.1): the generated
  address calls `Addr.Call[R]`.
- **golangci-lint v2** (CI pins v2.15.0) with `revive`'s `unused-receiver`
  and `unused-parameter` only, and `revive` excluded for `_test.go`.
