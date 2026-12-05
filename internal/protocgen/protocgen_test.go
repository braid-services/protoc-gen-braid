package protocgen_test

import (
	"os"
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
func TestGenerate(t *testing.T) {
	resp := run(t, request(t, nil))
	if resp.Error != nil {
		t.Fatal(resp.GetError())
	}
	if f := pluginpb.CodeGeneratorResponse_Feature(resp.GetSupportedFeatures()); f&pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL == 0 || f&pluginpb.CodeGeneratorResponse_FEATURE_SUPPORTS_EDITIONS == 0 {
		t.Errorf("supported features %v", f)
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
		"Count(p *proc.Process[proto.Message], m proc.Msg[proto.Message]) (*Pong, error)",
		"type UnimplementedEchoHandler struct{}", "func (UnimplementedEchoHandler) Ping(",
		"func RoomProcess(id string) string { return \"room:\" + id }", "func RoomAt(node, id string) RoomAddr", "func RoomGlobal(id string) RoomAddr",
		"func RoomAddrOf(", "func SinkAddrOf(",
		"func HandleSinkCall(s SinkHandler, p *proc.Process[proto.Message], m proc.Msg[proto.Message]) (proto.Message, error) {\n\treturn nil, proc.ErrType",
		"switch m.Body.(type) {\n\tcase *Clear:\n\t\treturn s.Flush(p, m)",
		"func (UnimplementedEchoHandler) Ping(*proc.Process[proto.Message], proc.Msg[proto.Message], *Ping) (*Pong, error)",
		"// Ping is answered with a Pong of the same n. The message's name is the\n// rpc's, so it is qualified.\nfunc (c EchoAddr) Ping(",
		"func RunEcho(h EchoHandler) func(*proc.Process[proto.Message]) error {\n\treturn actor.Serve(h, HandleEchoCall, HandleEchoMessage)",
		"\tactor.Initializer[proto.Message]\n\tactor.Terminator[proto.Message]\n\tactor.DownHandler[proto.Message]\n\tactor.ExitedHandler[proto.Message]\n}",
		"func (UnimplementedEchoHandler) Init(*proc.Process[proto.Message]) error { return nil }",
		"func (UnimplementedSinkHandler) Terminate(*proc.Process[proto.Message], error) {}",
		"func EchoChild[H EchoHandler](newHandler func() H, opts ...proc.SpawnOption) actor.ChildSpec {\n\treturn actor.ChildFunc(EchoProcess, ",
		"func RoomChild[H RoomHandler](id string, newHandler func() H, opts ...proc.SpawnOption) actor.ChildSpec {\n\treturn actor.ChildFunc(RoomProcess(id), ",
		"func SinkChild[H SinkHandler](name string, newHandler func() H, opts ...proc.SpawnOption) actor.ChildSpec {\n\treturn actor.ChildFunc(name, ",
	} {
		if !strings.Contains(code, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, wrong := range []string{"Plain", "RoomProcessAddr", "SinkAt(", "SinkProcess", "SinkGlobal", "_ = req", "_, _ = p, m"} {
		if strings.Contains(code, wrong) {
			t.Errorf("generated %q: a gRPC service, the proto name of a renamed one, or a name for a process with none", wrong)
		}
	}
}

// What the rules leave alone: an rpc named CallLink, which is no method of
// proc.Addr, and a call named as a send with After after it, neither of
// which declares anything twice; and a request with an extension range,
// which carries something though it has no fields.
func TestGenerateAllows(t *testing.T) {
	resp := run(t, request(t, func(f *descriptorpb.FileDescriptorProto) {
		method(t, f, "Bounce").Name = new("CallLink")
		f.Service[0].Method = append(f.Service[0].Method, &descriptorpb.MethodDescriptorProto{Name: new("ClearAfter"), InputType: new(".braid.protocgen.test.v1.Note"), OutputType: new(".braid.protocgen.test.v1.Pong")})
		f.Syntax = new("proto2") // where an extension range may be declared
		for _, m := range f.MessageType {
			if m.GetName() == "Clear" {
				m.ExtensionRange = append(m.ExtensionRange, &descriptorpb.DescriptorProto_ExtensionRange{Start: new(int32(100)), End: new(int32(200))})
			}
		}
	}))
	if resp.Error != nil {
		t.Fatal(resp.GetError())
	}
	code := resp.File[0].GetContent()
	for _, want := range []string{"func (c RoomAddr) CallLink(ctx", "func (c EchoAddr) ClearAfter(ctx", "func (c EchoAddr) Clear(ctx context.Context, from proc.Caller, req *Clear) error"} {
		if !strings.Contains(code, want) {
			t.Errorf("missing %q", want)
		}
	}
}

// What would not compile, run or dispatch is refused, with the rpc or the
// service that would.
func TestGenerateRefuses(t *testing.T) {
	for _, tc := range []struct {
		edit func(*descriptorpb.FileDescriptorProto)
		want string
	}{
		{func(f *descriptorpb.FileDescriptorProto) { method(t, f, "Bounce").ServerStreaming = new(true) }, "RoomProcess.Bounce: a process takes messages and answers calls: no streaming"},
		{func(f *descriptorpb.FileDescriptorProto) {
			method(t, f, "Note").OutputType = new(".braid.protocgen.test.v1.Pong")
		}, "Echo.Note: a send answers nothing: it returns google.protobuf.Empty, not braid.protocgen.test.v1.Pong"},
		{func(f *descriptorpb.FileDescriptorProto) { method(t, f, "Bounce").Name = new("Send") }, "RoomProcess.Send: an rpc may not be named as a method of proc.Addr or of an actor"},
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
			proto.SetExtension(f.Service[1].Options, braidv1.E_Process, &braidv1.ProcessOptions{Prefix: "room:", GoName: "Room_"})
		}, "RoomProcess: it would generate Room_Addr, which oneof field braid.protocgen.test.v1.Room.addr is named already"},
		{func(f *descriptorpb.FileDescriptorProto) {
			proto.SetExtension(f.Service[2].Options, braidv1.E_Process, &braidv1.ProcessOptions{Name: "echo"})
		}, "Sink: the Sink process registers as \"echo\", which the Echo process does too"},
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
