// Command protoc-gen-braid is a protoc plugin that writes the Go of a
// process's contract: for each service marked with the braid.v1.process
// option, an address whose methods are the service's rpcs (a Call per rpc,
// a Send per one marked braid.v1.send), its constructors by the process's
// name or prefix, a handler interface with one method per rpc and the
// actor's lifecycle methods, RunX and XChild, which run a handler as an
// actor and as a supervisor's child, the HandleXCall and HandleXMessage
// functions that dispatch a message to it, and UnimplementedXHandler to
// embed. The file goes beside protoc-gen-go's, as <name>_braid.pb.go, and
// takes the same module= and paths= parameters.
//
//	go get -tool braid.services/protoc-gen-braid
//
// and in buf.gen.yaml:
//
//	plugins:
//	  - local: ["go", "tool", "protoc-gen-braid"]
//	    out: .
//	    opt: module=example.com/app
package main

import (
	"google.golang.org/protobuf/compiler/protogen"

	"braid.services/protoc-gen-braid/internal/protocgen"
)

func main() {
	protogen.Options{}.Run(protocgen.Generate)
}
