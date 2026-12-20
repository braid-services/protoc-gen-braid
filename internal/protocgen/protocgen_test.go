package protocgen_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/encoding/prototext"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/pluginpb"

	"braid.services/protoc-gen-braid/internal/protocgen"
	braidv1 "braid.services/protoc-gen-braid/proto/braid/v1"
)

// request is what protoc would hand the plugin for the test protos: their
// descriptors as buf build wrote them to testdata, comments included, after
// what they import, with gen.proto changed by edit, if any.
func request(t *testing.T, edit func(*descriptorpb.FileDescriptorProto)) *pluginpb.CodeGeneratorRequest {
	t.Helper()
	text, err := os.ReadFile("testdata/image.txtpb")
	if err != nil {
		t.Fatal(err)
	}
	var set descriptorpb.FileDescriptorSet
	if err := prototext.Unmarshal(text, &set); err != nil {
		t.Fatal(err)
	}
	req := &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"protocgen/testpb/gen.proto", "protocgen/testpb/nosvc.proto"},
		Parameter:      new("module=braid.services/protoc-gen-braid"),
		ProtoFile: append([]*descriptorpb.FileDescriptorProto{
			protodesc.ToFileDescriptorProto(descriptorpb.File_google_protobuf_descriptor_proto),
			protodesc.ToFileDescriptorProto(emptypb.File_google_protobuf_empty_proto),
			protodesc.ToFileDescriptorProto(braidv1.File_braid_v1_options_proto),
		}, set.File...),
	}
	for _, f := range set.File {
		if f.GetName() == "protocgen/testpb/gen.proto" && edit != nil {
			edit(f)
		}
	}
	return req
}

// generated is the one file the plugin writes for req, failing t if it
// writes anything else.
func generated(t *testing.T, req *pluginpb.CodeGeneratorRequest) string {
	t.Helper()
	resp := run(t, req)
	if resp.Error != nil || len(resp.File) != 1 {
		t.Fatalf("error %q, files %v", resp.GetError(), resp.File)
	}
	return resp.File[0].GetContent()
}

func run(t *testing.T, req *pluginpb.CodeGeneratorRequest) *pluginpb.CodeGeneratorResponse {
	t.Helper()
	gen, err := protogen.Options{}.New(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := protocgen.Generate(gen); err != nil {
		gen.Error(err)
	}
	return gen.Response()
}

// method is the rpc named name, in whichever service of f has it first.
func method(t *testing.T, f *descriptorpb.FileDescriptorProto, name string) *descriptorpb.MethodDescriptorProto {
	t.Helper()
	for _, s := range f.Service {
		for _, m := range s.Method {
			if m.GetName() == name {
				return m
			}
		}
	}
	t.Fatalf("no rpc %s", name)
	return nil
}

// The plugin writes what is checked in beside the test protos, which buf
// generate keeps current: one file, for the file with processes in it.
// Guards I01, I08, I10, I11, I12, I13, I15, I17.
func TestGenerate(t *testing.T) {
	resp := run(t, request(t, nil))
	if resp.Error != nil {
		t.Fatal(resp.GetError())
	}
	if f := pluginpb.CodeGeneratorResponse_Feature(resp.GetSupportedFeatures()); f&pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL == 0 || f&pluginpb.CodeGeneratorResponse_FEATURE_SUPPORTS_EDITIONS == 0 {
		t.Errorf("supported features %v", f)
	}
	if lo, hi := descriptorpb.Edition(resp.GetMinimumEdition()), descriptorpb.Edition(resp.GetMaximumEdition()); lo != descriptorpb.Edition_EDITION_PROTO2 || hi != descriptorpb.Edition_EDITION_2023 {
		t.Errorf("editions %v to %v, want proto2 to 2023", lo, hi)
	}
	if len(resp.File) != 1 || resp.File[0].GetName() != "internal/protocgen/testpb/gen_braid.pb.go" {
		t.Fatalf("files: %v", resp.File)
	}
	want, err := os.ReadFile("testpb/gen_braid.pb.go")
	if err != nil {
		t.Fatal(err)
	}
	if got := resp.File[0].GetContent(); got != string(want) {
		t.Fatalf("generated code differs from testpb/gen_braid.pb.go: run buf generate\n%s", got)
	}
	code := resp.File[0].GetContent()
	for _, want := range []string{
		"const EchoProcess = \"echo\"", "func EchoAt(node string) EchoAddr", "func EchoGlobal() EchoAddr",
		"func (c EchoAddr) Note(", "case *Note:",
		"func (c EchoAddr) Count(ctx context.Context, from proc.Caller) (*Pong, error)", "func (c EchoAddr) Clear(ctx context.Context, from proc.Caller) error",
		"Count(ctx context.Context) (*Pong, error)",
		"func (c EchoAddr) From(from proc.Caller) EchoStub {\n\treturn EchoStub{c, from}",
		"func (c EchoStub) Ping(ctx context.Context, req *Ping) (*Pong, error) {\n\treturn c.addr.Ping(ctx, c.from, req)",
		"func (c EchoStub) Clear(ctx context.Context) error {\n\treturn c.addr.Clear(ctx, c.from)",
		"type UnimplementedEchoHandler struct{}", "func (UnimplementedEchoHandler) Ping(",
		"func RoomProcess(id string) string { return \"room:\" + id }", "func RoomAt(node, id string) RoomAddr", "func RoomGlobal(id string) RoomAddr",
		"func RoomAddrOf(", "func SinkAddrOf(",
		"func handleSinkCall(s SinkHandler, ctx context.Context, m proto.Message) (proto.Message, error) {\n\treturn nil, proc.ErrType",
		"switch m.(type) {\n\tcase *Clear:\n\t\treturn s.Flush(ctx)",
		"func (UnimplementedEchoHandler) Ping(context.Context, *Ping) (*Pong, error)",
		"func (UnimplementedEchoHandler) Note(ctx context.Context, _ *Note) error {\n\tactor.Log(ctx).Warn(\"echo: dropped Note, which is not implemented\", \"from\", proc.Sender(ctx))",
		"// Ping is answered with a Pong of the same n. The message's name is the\n// rpc's, so it is qualified.\nfunc (c EchoAddr) Ping(",
		"func RunEcho(h EchoHandler) func(*proc.Process[proto.Message]) error {\n\treturn actor.Serve(h, handleEchoCall, handleEchoMessage)",
		"\tactor.Initializer\n\tactor.Terminator\n\tactor.DownHandler\n\tactor.ExitedHandler\n}",
		"func (UnimplementedEchoHandler) Init(context.Context) error { return nil }",
		"func (UnimplementedSinkHandler) Terminate(context.Context, error) {}",
		"func EchoChild[H EchoHandler](newHandler func() H, opts ...proc.SpawnOption) actor.ChildSpec {\n\treturn actor.ChildFunc(EchoProcess, ",
		"func RoomChild[H RoomHandler](id string, newHandler func() H, opts ...proc.SpawnOption) actor.ChildSpec {\n\treturn actor.ChildFunc(RoomProcess(id), ",
		"func SinkChild[H SinkHandler](name string, newHandler func() H, opts ...proc.SpawnOption) actor.ChildSpec {\n\treturn actor.ChildFunc(name, ",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, wrong := range []string{"Plain", "RoomProcessAddr", "SinkAt(", "SinkProcess", "SinkGlobal", "_ = req", "_, _ = p, m", "HandleEchoCall", "proc.Msg", "[proto.Message]\n"} {
		if strings.Contains(code, wrong) {
			t.Errorf("generated %q: a gRPC service, the proto name of a renamed one, a name for a process with none, or a handler given the message", wrong)
		}
	}
}

// A file only imported, not asked for, gets nothing, processes and all:
// here gen.proto, imported by nosvc.proto.
// Guards I01.
func TestGenerateNothingElse(t *testing.T) {
	req := request(t, nil)
	req.FileToGenerate = []string{"protocgen/testpb/nosvc.proto"}
	for _, f := range req.ProtoFile {
		if f.GetName() == "protocgen/testpb/nosvc.proto" {
			f.Dependency = append(f.Dependency, "protocgen/testpb/gen.proto")
		}
	}
	if resp := run(t, req); resp.Error != nil || len(resp.File) != 0 {
		t.Fatalf("error %q, files %v", resp.GetError(), resp.File)
	}
}

// Generating again writes the same bytes.
// Guards I14.
func TestGenerateIsStable(t *testing.T) {
	first := generated(t, request(t, nil))
	for range 20 {
		if got := generated(t, request(t, nil)); got != first {
			t.Fatalf("a second run wrote other code:\n%s", got)
		}
	}
}

// An rpc's proto comment is its method's doc, and a service's a paragraph
// of its address's doc; a blank one is none.
// Guards I13.
func TestGenerateDocs(t *testing.T) {
	code := generated(t, request(t, func(f *descriptorpb.FileDescriptorProto) {
		for _, l := range f.GetSourceCodeInfo().GetLocation() {
			if slices.Equal(l.Path, []int32{6, 0, 2, 0}) { // Echo.Ping
				l.LeadingComments = new(" \n")
			}
		}
	}))
	for _, want := range []string{
		"// Ping calls the process with req and waits for its Pong.\nfunc (c EchoAddr) Ping(",
		"// EchoAddr addresses a process of the Echo service; its methods are its rpcs.\n//\n// Echo answers pings, and takes notes.\ntype EchoAddr struct",
		"// Note is kept; nothing answers it.\nfunc (c EchoAddr) Note(",
		"// Count calls the process with a Count and waits for its Pong.\n",
		"// Clear sends a Clear to the process, which answers nothing.\n",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("missing %q", want)
		}
	}
}

// What the rules leave alone: rpcs named CallLink, HandleCall and
// HandleMessage, no method of proc.Addr or of the lifecycle interfaces,
// and a call named as a send with After after it, none of which declares
// anything twice; a call and a send that take one message; messages named
// as what a process with a name would generate, beside one with none; a
// name beside a prefix it is not under, "room" and "room:"; and a request
// with an extension range, which carries something though it has no
// fields. A gRPC service first is passed over.
// Guards I02, I03, I07, I11.
func TestGenerateAllows(t *testing.T) {
	code := generated(t, request(t, func(f *descriptorpb.FileDescriptorProto) {
		method(t, f, "Bounce").Name = new("CallLink")
		f.Service[0].Method = append(f.Service[0].Method,
			&descriptorpb.MethodDescriptorProto{Name: new("ClearAfter"), InputType: new(".braid.protocgen.test.v1.Note"), OutputType: new(".braid.protocgen.test.v1.Pong")},
			&descriptorpb.MethodDescriptorProto{Name: new("HandleCall"), InputType: new(".braid.protocgen.test.v1.Pong"), OutputType: new(".braid.protocgen.test.v1.Pong")},
			&descriptorpb.MethodDescriptorProto{Name: new("HandleMessage"), InputType: new(".braid.protocgen.test.v1.Pong"), OutputType: new(".google.protobuf.Empty"), Options: sendOption()},
		)
		proto.SetExtension(f.Service[0].Options, braidv1.E_Process, &braidv1.ProcessOptions{Name: "room"})
		f.Service = append(f.Service[3:], f.Service[:3]...) // Plain, a gRPC service, first
		for _, name := range []string{"SinkProcess", "SinkAt", "SinkGlobal"} {
			f.MessageType = append(f.MessageType, &descriptorpb.DescriptorProto{Name: new(name)})
		}
		f.Syntax = new("proto2") // where an extension range may be declared
		for _, m := range f.MessageType {
			if m.GetName() == "Clear" {
				m.ExtensionRange = append(m.ExtensionRange, &descriptorpb.DescriptorProto_ExtensionRange{Start: new(int32(100)), End: new(int32(200))})
			}
		}
	}))
	for _, want := range []string{
		"func (c RoomAddr) CallLink(ctx", "func (c EchoAddr) ClearAfter(ctx", "func (c EchoAddr) Clear(ctx context.Context, from proc.Caller, req *Clear) error",
		"func (c EchoAddr) HandleCall(ctx", "func (c EchoAddr) HandleMessage(ctx", "const EchoProcess = \"room\"", "func SinkAddrOf(",
		"\tcase *Note:\n\t\treturn s.ClearAfter(ctx, req)", "\tcase *Note:\n\t\treturn s.Note(ctx, req)",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("missing %q", want)
		}
	}
}

// What would not compile, run or dispatch is refused, with the rpc or the
// service that would.
// Guards I02, I03, I04, I05, I06, I07, I09.
func TestGenerateRefuses(t *testing.T) {
	for _, tc := range []struct {
		edit func(*descriptorpb.FileDescriptorProto)
		want string
	}{
		{func(f *descriptorpb.FileDescriptorProto) { method(t, f, "Bounce").ServerStreaming = new(true) }, "RoomProcess.Bounce: a process takes messages and answers calls: no streaming"},
		{func(f *descriptorpb.FileDescriptorProto) { method(t, f, "Bounce").ClientStreaming = new(true) }, "RoomProcess.Bounce: a process takes messages and answers calls: no streaming"},
		{func(f *descriptorpb.FileDescriptorProto) {
			method(t, f, "Note").OutputType = new(".braid.protocgen.test.v1.Pong")
		}, "Echo.Note: a send answers nothing: it returns google.protobuf.Empty, not braid.protocgen.test.v1.Pong"},
		{func(f *descriptorpb.FileDescriptorProto) { method(t, f, "Bounce").Name = new("Send") }, "RoomProcess.Send: an rpc may not be named as a method of the address or of a lifecycle interface"},
		{func(f *descriptorpb.FileDescriptorProto) { method(t, f, "Bounce").Name = new("From") }, "RoomProcess.From: an rpc may not be named"},
		{func(f *descriptorpb.FileDescriptorProto) { method(t, f, "Bounce").Name = new("Init") }, "RoomProcess.Init: an rpc may not be named"},
		{func(f *descriptorpb.FileDescriptorProto) { method(t, f, "Bounce").Name = new("Addr") }, "RoomProcess.Addr: an rpc may not be named"},
		{func(f *descriptorpb.FileDescriptorProto) {
			proto.SetExtension(f.Service[0].Options, braidv1.E_Process, &braidv1.ProcessOptions{Name: "echo", Prefix: "echo:"})
		}, "Echo: a process has a name or a prefix, not both"},
		{func(f *descriptorpb.FileDescriptorProto) {
			s := f.Service[0]
			s.Method = append(s.Method, &descriptorpb.MethodDescriptorProto{Name: new("note"), InputType: new(".braid.protocgen.test.v1.Ping"), OutputType: new(".braid.protocgen.test.v1.Pong")})
		}, "Echo.note: it would generate the method Note, which Note does too"},
		{func(f *descriptorpb.FileDescriptorProto) {
			f.MessageType = append(f.MessageType, &descriptorpb.DescriptorProto{Name: new("EchoHandler")})
		}, "Echo: it would generate EchoHandler, which message braid.protocgen.test.v1.EchoHandler is named already"},
		{func(f *descriptorpb.FileDescriptorProto) {
			f.MessageType = append(f.MessageType, &descriptorpb.DescriptorProto{Name: new("RunSink")})
		}, "Sink: it would generate RunSink, which message braid.protocgen.test.v1.RunSink is named already"},
		{func(f *descriptorpb.FileDescriptorProto) {
			proto.SetExtension(f.Service[1].Options, braidv1.E_Process, &braidv1.ProcessOptions{Prefix: "room:", GoName: "room"})
		}, "RoomProcess: go_name \"room\" is not an exported Go identifier"},
		{func(f *descriptorpb.FileDescriptorProto) {
			proto.SetExtension(f.Service[1].Options, braidv1.E_Process, &braidv1.ProcessOptions{Prefix: "room:", GoName: "Room-1"})
		}, "RoomProcess: go_name \"Room-1\" is not an exported Go identifier"},
		{func(f *descriptorpb.FileDescriptorProto) {
			f.MessageType = append(f.MessageType, &descriptorpb.DescriptorProto{Name: new("EchoAt")})
		}, "Echo: it would generate EchoAt, which message braid.protocgen.test.v1.EchoAt is named already"},
		{func(f *descriptorpb.FileDescriptorProto) {
			f.MessageType = append(f.MessageType, &descriptorpb.DescriptorProto{Name: new("RoomGlobal")})
		}, "RoomProcess: it would generate RoomGlobal, which message braid.protocgen.test.v1.RoomGlobal is named already"},
		{func(f *descriptorpb.FileDescriptorProto) {
			f.EnumType = append(f.EnumType, &descriptorpb.EnumDescriptorProto{Name: new("SinkChild"), Value: []*descriptorpb.EnumValueDescriptorProto{{Name: new("SINK_CHILD_UNSPECIFIED"), Number: new(int32(0))}}})
		}, "Sink: it would generate SinkChild, which enum braid.protocgen.test.v1.SinkChild is named already"},
		{func(f *descriptorpb.FileDescriptorProto) {
			for _, m := range f.MessageType {
				if m.GetName() == "Note" {
					m.EnumType = append(m.EnumType, &descriptorpb.EnumDescriptorProto{Name: new("Addr"), Value: []*descriptorpb.EnumValueDescriptorProto{{Name: new("ADDR_UNSPECIFIED"), Number: new(int32(0))}}})
				}
			}
			proto.SetExtension(f.Service[2].Options, braidv1.E_Process, &braidv1.ProcessOptions{GoName: "Note_"})
		}, "Sink: it would generate Note_Addr, which enum braid.protocgen.test.v1.Note.Addr is named already"},
		{func(f *descriptorpb.FileDescriptorProto) {
			for _, m := range f.MessageType {
				if m.GetName() == "Note" {
					m.NestedType = append(m.NestedType, &descriptorpb.DescriptorProto{Name: new("Addr")})
				}
			}
			proto.SetExtension(f.Service[2].Options, braidv1.E_Process, &braidv1.ProcessOptions{GoName: "Note_"})
		}, "Sink: it would generate Note_Addr, which message braid.protocgen.test.v1.Note.Addr is named already"},
		{func(f *descriptorpb.FileDescriptorProto) {
			proto.SetExtension(f.Service[2].Options, braidv1.E_Process, &braidv1.ProcessOptions{GoName: "Echo"})
		}, "Sink: it would generate EchoAddr, which service braid.protocgen.test.v1.Echo generates already"},
		{func(f *descriptorpb.FileDescriptorProto) {
			f.EnumType = append(f.EnumType, &descriptorpb.EnumDescriptorProto{Name: new("Hue"), Value: []*descriptorpb.EnumValueDescriptorProto{{Name: new("Addr"), Number: new(int32(0))}}})
			proto.SetExtension(f.Service[2].Options, braidv1.E_Process, &braidv1.ProcessOptions{GoName: "Hue_"})
		}, "Sink: it would generate Hue_Addr, which enum value braid.protocgen.test.v1.Addr is named already"},
		{func(f *descriptorpb.FileDescriptorProto) {
			f.EnumType = append(f.EnumType, &descriptorpb.EnumDescriptorProto{Name: new("RunHue"), Value: []*descriptorpb.EnumValueDescriptorProto{{Name: new("RUN_HUE_UNSPECIFIED"), Number: new(int32(0))}}})
			proto.SetExtension(f.Service[2].Options, braidv1.E_Process, &braidv1.ProcessOptions{GoName: "Hue_name"})
		}, "Sink: it would generate RunHue_name, which enum braid.protocgen.test.v1.RunHue's name map is named already"},
		{func(f *descriptorpb.FileDescriptorProto) {
			f.EnumType = append(f.EnumType, &descriptorpb.EnumDescriptorProto{Name: new("RunHue"), Value: []*descriptorpb.EnumValueDescriptorProto{{Name: new("RUN_HUE_UNSPECIFIED"), Number: new(int32(0))}}})
			proto.SetExtension(f.Service[2].Options, braidv1.E_Process, &braidv1.ProcessOptions{GoName: "Hue_value"})
		}, "Sink: it would generate RunHue_value, which enum braid.protocgen.test.v1.RunHue's value map is named already"},
		{func(f *descriptorpb.FileDescriptorProto) {
			f.Syntax = new("proto2") // where a field may have a default
			for _, m := range f.MessageType {
				if m.GetName() == "Note" {
					m.Field = append(m.Field, &descriptorpb.FieldDescriptorProto{
						Name: new("addr"), Number: new(int32(2)), DefaultValue: new("none"),
						Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
					})
				}
			}
			proto.SetExtension(f.Service[2].Options, braidv1.E_Process, &braidv1.ProcessOptions{GoName: "Default_Note_"})
		}, "Sink: it would generate Default_Note_Addr, which field braid.protocgen.test.v1.Note.addr's default is named already"},
		{func(f *descriptorpb.FileDescriptorProto) {
			f.Dependency = append(f.Dependency, "google/protobuf/descriptor.proto")
			f.Extension = append(f.Extension, extension("echo_addr"))
			proto.SetExtension(f.Service[2].Options, braidv1.E_Process, &braidv1.ProcessOptions{GoName: "E_Echo"})
		}, "Sink: it would generate E_EchoAddr, which extension braid.protocgen.test.v1.echo_addr is named already"},
		{func(f *descriptorpb.FileDescriptorProto) {
			f.Dependency = append(f.Dependency, "google/protobuf/descriptor.proto")
			for _, m := range f.MessageType {
				if m.GetName() == "Note" {
					m.Extension = append(m.Extension, extension("addr"))
				}
			}
			proto.SetExtension(f.Service[2].Options, braidv1.E_Process, &braidv1.ProcessOptions{GoName: "E_Note_"})
		}, "Sink: it would generate E_Note_Addr, which extension braid.protocgen.test.v1.Note.addr is named already"},
		{func(f *descriptorpb.FileDescriptorProto) {
			proto.SetExtension(f.Service[2].Options, braidv1.E_Process, &braidv1.ProcessOptions{Name: "room:lobby"})
		}, "Sink: the Sink process, \"room:lobby\", and the Room process, \"room:\" + id, would share a registered name"},
		{func(f *descriptorpb.FileDescriptorProto) {
			proto.SetExtension(f.Service[1].Options, braidv1.E_Process, &braidv1.ProcessOptions{Prefix: "ec", GoName: "Room"})
		}, "RoomProcess: the Room process, \"ec\" + id, and the Echo process, \"echo\", would share a registered name"},
		{func(f *descriptorpb.FileDescriptorProto) {
			proto.SetExtension(f.Service[2].Options, braidv1.E_Process, &braidv1.ProcessOptions{Prefix: "room:x"})
		}, "Sink: the Sink process, \"room:x\" + id, and the Room process, \"room:\" + id, would share a registered name"},
		{func(f *descriptorpb.FileDescriptorProto) {
			proto.SetExtension(f.Service[2].Options, braidv1.E_Process, &braidv1.ProcessOptions{Prefix: "roo"})
		}, "Sink: the Sink process, \"roo\" + id, and the Room process, \"room:\" + id, would share a registered name"},
		{func(f *descriptorpb.FileDescriptorProto) {
			proto.SetExtension(f.Service[1].Options, braidv1.E_Process, &braidv1.ProcessOptions{Prefix: "room:", GoName: "Room_"})
		}, "RoomProcess: it would generate Room_Addr, which oneof field braid.protocgen.test.v1.Room.addr is named already"},
		{func(f *descriptorpb.FileDescriptorProto) {
			proto.SetExtension(f.Service[2].Options, braidv1.E_Process, &braidv1.ProcessOptions{Name: "echo"})
		}, "Sink: the Sink process, \"echo\", and the Echo process, \"echo\", would share a registered name"},
		{func(f *descriptorpb.FileDescriptorProto) {
			s := f.Service[0]
			s.Method = append(s.Method, &descriptorpb.MethodDescriptorProto{Name: new("Again"), InputType: new(".braid.protocgen.test.v1.Ping"), OutputType: new(".braid.protocgen.test.v1.Pong")})
		}, "Echo.Again: Ping takes braid.protocgen.test.v1.Ping too: a message is dispatched by its type, to one rpc"},
	} {
		resp := run(t, request(t, tc.edit))
		if !strings.Contains(resp.GetError(), tc.want) {
			t.Errorf("error %q, want %q", resp.GetError(), tc.want)
		}
	}
}

// extension is a string extension of MessageOptions named name.
func extension(name string) *descriptorpb.FieldDescriptorProto {
	return &descriptorpb.FieldDescriptorProto{
		Name: new(name), Number: new(int32(51999)),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
		Extendee: new(".google.protobuf.MessageOptions"),
	}
}

// sendOption marks an rpc braid.v1.send.
func sendOption() *descriptorpb.MethodOptions {
	o := &descriptorpb.MethodOptions{}
	proto.SetExtension(o, braidv1.E_Send, true)
	return o
}

// file is a proto file of package pkg and Go package goPackage, which may
// declare processes.
func file(name, pkg, goPackage string) *descriptorpb.FileDescriptorProto {
	return &descriptorpb.FileDescriptorProto{
		Name: new(name), Package: new(pkg), Syntax: new("proto3"),
		Dependency: []string{"braid/v1/options.proto", "google/protobuf/empty.proto"},
		Options:    &descriptorpb.FileOptions{GoPackage: new(goPackage)},
	}
}

// process is a service marked as a process with opts.
func process(name string, opts *braidv1.ProcessOptions) *descriptorpb.ServiceDescriptorProto {
	o := &descriptorpb.ServiceOptions{}
	proto.SetExtension(o, braidv1.E_Process, opts)
	return &descriptorpb.ServiceDescriptorProto{Name: new(name), Options: o}
}

// The checks span the Go package, not one file: a file beside gen.proto in
// its package, asked for or only imported, may not declare what gen.proto's
// processes generate, nor generate it, nor register under a name they do;
// a file of another package may, and a name beside a prefix it is not
// under. A process of a file only imported that would be refused is
// passed over, not those after it; another package only imported is not
// checked; and proto3's optional field has no wrapper to collide with.
// Guards I02, I09.
func TestGenerateChecksThePackage(t *testing.T) {
	const testpb = "braid.services/protoc-gen-braid/internal/protocgen/testpb;testpb"
	for _, tc := range []struct {
		what     string
		sibling  func(f *descriptorpb.FileDescriptorProto)
		goPkg    string
		imported bool // by gen.proto, rather than asked for
		want     string
	}{
		{"a message, asked for", func(f *descriptorpb.FileDescriptorProto) {
			f.MessageType = append(f.MessageType, &descriptorpb.DescriptorProto{Name: new("EchoAddr")})
		}, testpb, false, "Echo: it would generate EchoAddr, which message braid.protocgen.test.v1.EchoAddr is named already"},
		{"a message, imported", func(f *descriptorpb.FileDescriptorProto) {
			f.MessageType = append(f.MessageType, &descriptorpb.DescriptorProto{Name: new("EchoAddr")})
		}, testpb, true, "Echo: it would generate EchoAddr, which message braid.protocgen.test.v1.EchoAddr is named already"},
		{"a process's code", func(f *descriptorpb.FileDescriptorProto) {
			f.Service = append(f.Service, process("Bell", &braidv1.ProcessOptions{GoName: "Echo"}))
		}, testpb, false, "Bell: it would generate EchoAddr, which service braid.protocgen.test.v1.Echo generates already"},
		{"a process's name", func(f *descriptorpb.FileDescriptorProto) {
			f.Service = append(f.Service, process("Bell", &braidv1.ProcessOptions{Name: "room:bell"}))
		}, testpb, false, "Bell: the Bell process, \"room:bell\", and the Room process, \"room:\" + id, would share a registered name"},
		{"a process that would be refused, imported", func(f *descriptorpb.FileDescriptorProto) {
			f.Service = append(f.Service, process("Bell", &braidv1.ProcessOptions{Name: "echo", Prefix: "echo:"}))
		}, testpb, true, ""},
		{"a process after one that would be refused, imported", func(f *descriptorpb.FileDescriptorProto) {
			f.Service = append(f.Service,
				process("Bell", &braidv1.ProcessOptions{Name: "echo", Prefix: "echo:"}),
				process("Horn", &braidv1.ProcessOptions{GoName: "Echo"}))
		}, testpb, true, "Echo: it would generate EchoAddr, which service braid.protocgen.test.v1.Horn generates already"},
		{"another package's processes alike, imported", func(f *descriptorpb.FileDescriptorProto) {
			f.Service = append(f.Service,
				process("Bell", &braidv1.ProcessOptions{Name: "bell"}),
				process("Horn", &braidv1.ProcessOptions{Name: "bell"}))
		}, "braid.services/protoc-gen-braid/internal/protocgen/testpb/bell;bell", true, ""},
		{"proto3's optional, which has no oneof wrapper", func(f *descriptorpb.FileDescriptorProto) {
			f.MessageType = append(f.MessageType, &descriptorpb.DescriptorProto{
				Name: new("Bay"),
				Field: []*descriptorpb.FieldDescriptorProto{{
					Name: new("addr"), Number: new(int32(1)), JsonName: new("addr"), Proto3Optional: new(true), OneofIndex: new(int32(0)),
					Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
				}},
				OneofDecl: []*descriptorpb.OneofDescriptorProto{{Name: new("_addr")}},
			})
			f.Service = append(f.Service, process("Bell", &braidv1.ProcessOptions{GoName: "Bay_"}))
		}, testpb, false, ""},
		{"a name beside a prefix it is not under", func(f *descriptorpb.FileDescriptorProto) {
			f.Service = append(f.Service, process("Bell", &braidv1.ProcessOptions{Name: "room"}))
		}, testpb, false, ""},
		{"another package", func(f *descriptorpb.FileDescriptorProto) {
			f.MessageType = append(f.MessageType, &descriptorpb.DescriptorProto{Name: new("EchoAddr")})
			f.Service = append(f.Service, process("Bell", &braidv1.ProcessOptions{Name: "echo"}))
		}, "braid.services/protoc-gen-braid/internal/protocgen/testpb/bell;bell", false, ""},
	} {
		pkg := "braid.protocgen.test.v1"
		if tc.goPkg != testpb {
			pkg = "braid.protocgen.bell.v1"
		}
		sibling := file("protocgen/testpb/bell.proto", pkg, tc.goPkg)
		tc.sibling(sibling)
		req := request(t, func(f *descriptorpb.FileDescriptorProto) {
			if tc.imported {
				f.Dependency = append(f.Dependency, sibling.GetName())
			}
		})
		req.ProtoFile = append(req.ProtoFile, sibling)
		if !tc.imported {
			req.FileToGenerate = append(req.FileToGenerate, sibling.GetName())
		}
		resp := run(t, req)
		if tc.want == "" {
			files := 2
			if tc.imported {
				files = 1
			}
			if resp.Error != nil || len(resp.File) != files {
				t.Errorf("%s: error %q, files %v", tc.what, resp.GetError(), resp.File)
			}
			continue
		}
		if !strings.Contains(resp.GetError(), tc.want) {
			t.Errorf("%s: error %q, want %q", tc.what, resp.GetError(), tc.want)
		}
	}
}

// No parameter or variable of the code is named as a package the file
// imports, which it would hide from the function, whatever the package of
// an rpc's request, its response or both is named, and one named as the plugin's own takes the
// digit; and every package imported is used, in a file whose one process
// has no rpcs too.
// Guards I16.
func TestGenerateHidesNoImport(t *testing.T) {
	const thing = ".braid.protocgen.other.v1.Thing"
	drop := &descriptorpb.MethodDescriptorProto{Name: new("Drop"), InputType: new(thing), OutputType: new(".google.protobuf.Empty"), Options: sendOption()}
	for what, rpcs := range map[string][]*descriptorpb.MethodDescriptorProto{
		"a request":  {drop},
		"a response": {{Name: new("Take"), InputType: new(".braid.protocgen.test.v1.Note"), OutputType: new(thing)}},
		"both": {
			{Name: new("Take"), InputType: new(thing), OutputType: new(thing)},
			{Name: new("Tick"), InputType: new(".braid.protocgen.other.v1.Nil"), OutputType: new(thing)},
			drop,
		},
	} {
		for _, pkg := range []string{"c", "ctx", "from", "req", "s", "p", "m", "h", "t", "node", "id", "name", "newHandler", "opts", "H", "proto", "proc", "actor", "context"} {
			other := file("other.proto", "braid.protocgen.other.v1", "example.com/other/"+pkg)
			other.MessageType = []*descriptorpb.DescriptorProto{
				{Name: new("Thing"), Field: []*descriptorpb.FieldDescriptorProto{{
					Name: new("n"), Number: new(int32(1)), JsonName: new("n"),
					Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(), Type: descriptorpb.FieldDescriptorProto_TYPE_INT64.Enum(),
				}}},
				{Name: new("Nil")},
			}
			req := request(t, func(f *descriptorpb.FileDescriptorProto) {
				f.Dependency = append(f.Dependency, "other.proto")
				sink := f.Service[2] // with no name, so its Child takes one
				sink.Method = append(sink.Method, rpcs...)
			})
			req.ProtoFile = append(req.ProtoFile, other)
			code := generated(t, req)
			as := pkg // the plugin's own packages keep their names
			if slices.Contains([]string{"proto", "proc", "actor", "context"}, pkg) {
				as += "1"
			}
			if !strings.Contains(code, as+` "example.com/other/`+pkg+`"`) {
				t.Fatalf("%s of %s: no import of example.com/other/%s as %s:\n%s", what, pkg, pkg, as, code)
			}
			checkScopes(t, what+" of "+pkg, code)
		}
	}

	idle := file("protocgen/testpb/idle/idle.proto", "braid.protocgen.idle.v1", "braid.services/protoc-gen-braid/internal/protocgen/testpb/idle;idle")
	idle.Service = append(idle.Service, process("Idle", &braidv1.ProcessOptions{Name: "idle"}))
	req := request(t, nil)
	req.ProtoFile = append(req.ProtoFile, idle)
	req.FileToGenerate = []string{idle.GetName()}
	code := generated(t, req)
	checkScopes(t, "a process with no rpcs", code)
	if !strings.Contains(code, `context "context"`) {
		t.Errorf("a process with no rpcs does not import context, which its lifecycle methods take:\n%s", code)
	}
}

// checkScopes fails t when a parameter, a type parameter or a variable
// code declares is named as a package it imports, or when a package it
// imports is not used.
func checkScopes(t *testing.T, what, code string) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", code, 0)
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	used := map[string]bool{} // by the name of each import: whether a selector names it
	for _, spec := range f.Imports {
		name := path.Base(strings.Trim(spec.Path.Value, `"`))
		if spec.Name != nil {
			name = spec.Name.Name
		}
		used[name] = false
	}
	declares := func(id *ast.Ident) {
		if _, ok := used[id.Name]; ok {
			t.Errorf("%s: %v declares %s, which hides the import", what, fset.Position(id.Pos()), id.Name)
		}
	}
	fields := func(l *ast.FieldList) {
		for _, field := range l.List {
			for _, id := range field.Names {
				declares(id)
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			if n.Recv != nil {
				fields(n.Recv)
			}
		case *ast.FuncType:
			if n.TypeParams != nil {
				fields(n.TypeParams)
			}
			fields(n.Params)
			if n.Results != nil {
				fields(n.Results)
			}
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				if id, ok := lhs.(*ast.Ident); ok && n.Tok == token.DEFINE {
					declares(id)
				}
			}
		case *ast.SelectorExpr:
			if id, ok := n.X.(*ast.Ident); ok {
				if _, ok := used[id.Name]; ok {
					used[id.Name] = true
				}
			}
		}
		return true
	})
	for name, ok := range used {
		if !ok {
			t.Errorf("%s: imports %s, which nothing uses", what, name)
		}
	}
}
