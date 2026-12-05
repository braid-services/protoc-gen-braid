// Command protoc-gen-braid is a protoc plugin that writes the Go of a
// process's contract: for each service marked with the braid.v1.process
// option, an address whose methods are the service's rpcs (a call per rpc,
// a send per one marked braid.v1.send), its constructors by the process's
// name or prefix, a handler interface with one method per rpc and actor's
// lifecycle methods, UnimplementedXHandler to embed, and RunX and XChild,
// which run a handler as an actor and as a supervisor's child. The file
// goes beside protoc-gen-go's, as <name>_braid.pb.go, and takes the same
// module= and paths= parameters.
//
//	go get -tool google.golang.org/protobuf/cmd/protoc-gen-go braid.services/protoc-gen-braid
//
// and in buf.gen.yaml:
//
//	plugins:
//	  - local: ["go", "tool", "protoc-gen-go"]
//	    out: .
//	    opt: module=example.com/app
//	  - local: ["go", "tool", "protoc-gen-braid"]
//	    out: .
//	    opt: module=example.com/app
//
// A contract imports braid/v1/options.proto, which the application copies
// into its proto tree; the README says how, and has a whole program.
package main

import (
	"google.golang.org/protobuf/compiler/protogen"

	"braid.services/protoc-gen-braid/internal/protocgen"
)

func main() {
	protogen.Options{}.Run(protocgen.Generate)
}
