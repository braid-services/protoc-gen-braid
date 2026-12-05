# protoc-gen-braid

A protoc plugin for [braid.services/proc](https://github.com/braid-services/proc):
from a protobuf service marked as a process's contract, it writes the
process's typed address, a handler interface with a method per rpc, and the
dispatch from a message to it.

It is moving here from
[floatdrop/grpcproc](https://github.com/floatdrop/grpcproc) v0.17.0's
`protoc-gen-grpcproc`, onto proc's API. The plugin is here, but neither
its documentation nor a release is yet; [PLAN.md](PLAN.md) says what comes
and in what order.
