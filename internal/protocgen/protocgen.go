// Package protocgen writes the Go of a process's contract: for a service
// marked with braid.v1.process, an address whose methods are its rpcs, a
// handler interface with one per rpc, and the dispatch from a message to
// it. The command at the module's root runs it.
package protocgen

import (
	"fmt"
	"go/token"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"

	braidv1 "braid.services/protoc-gen-braid/proto/braid/v1"
)

// Suffix is what a generated file's name ends with, after the proto's.
const Suffix = "_braid.pb.go"

const (
	procPkg    = protogen.GoImportPath("braid.services/proc")
	actorPkg   = protogen.GoImportPath("braid.services/actor")
	contextPkg = protogen.GoImportPath("context")
	protoPkg   = protogen.GoImportPath("google.golang.org/protobuf/proto")
)

const emptyMessage protoreflect.FullName = "google.protobuf.Empty"

// lifecycle are the actor's interfaces a handler interface embeds, whose
// methods Unimplemented<S>Handler has.
var lifecycle = []string{"Initializer", "Terminator", "DownHandler", "ExitedHandler"}

// reserved are the names an rpc may not have: proc.Addr's methods, which a
// generated address method would shadow, the address's own From, and the
// methods of the lifecycle interfaces, which a handler method would collide
// with in its interface.
var reserved = []string{
	"Addr", "Call", "From", "Name", "Node", "PID", "Send", "String",
	"HandleDown", "HandleExited", "Init", "Terminate",
}

// Generate writes a file for each file given that has a service marked as
// a process, beside protoc-gen-go's. It is what protogen.Options.Run is
// given.
func Generate(gen *protogen.Plugin) error {
	gen.SupportedFeatures = uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL | pluginpb.CodeGeneratorResponse_FEATURE_SUPPORTS_EDITIONS)
	gen.SupportedEditionsMinimum = descriptorpb.Edition_EDITION_PROTO2
	gen.SupportedEditionsMaximum = descriptorpb.Edition_EDITION_2023
	var paths []protogen.GoImportPath // the Go packages of the files asked for
	for _, f := range gen.Files {
		if f.Generate && !slices.Contains(paths, f.GoImportPath) {
			paths = append(paths, f.GoImportPath)
		}
	}
	for _, path := range paths {
		services, err := checkPackage(gen.Files, path)
		if err != nil {
			return err
		}
		for _, f := range gen.Files {
			if f.Generate && len(services[f]) > 0 {
				generateFile(gen, f, services[f])
			}
		}
	}
	return nil
}

// checkPackage checks the processes of the files of the Go package path,
// those asked for and those only imported alike, as their code shares the
// package's identifiers with protoc-gen-go's, and their processes run on
// the same nodes; but a process of a file only imported that would be
// refused is passed over, as no code of it can exist. It returns each
// file's processes, checked.
func checkPackage(files []*protogen.File, path protogen.GoImportPath) (map[*protogen.File][]*service, error) {
	taken := map[string]string{} // by Go identifier: what has it
	var pkg []*protogen.File
	for _, f := range files {
		if f.GoImportPath == path {
			pkg = append(pkg, f)
			declared(taken, f)
		}
	}
	out := map[*protogen.File][]*service{}
	var named []*service // the processes checked so far with a name or a prefix
	for _, f := range pkg {
		for _, s := range f.Services {
			if !proto.HasExtension(s.Desc.Options(), braidv1.E_Process) {
				continue
			}
			svc, err := check(s)
			if err != nil && !f.Generate {
				continue // no code of it exists: it is refused where it is asked for
			}
			if err != nil {
				return nil, err
			}
			for _, ident := range svc.idents() {
				if by, ok := taken[ident]; ok {
					return nil, fmt.Errorf("%s: it would generate %s, which %s already", s.Desc.FullName(), ident, by)
				}
				taken[ident] = "service " + string(s.Desc.FullName()) + " generates"
			}
			if svc.fixed != "" || svc.prefix != "" {
				for _, other := range named {
					if svc.overlaps(other) {
						return nil, fmt.Errorf("%s: %s and %s would share a registered name", s.Desc.FullName(), svc.registers(), other.registers())
					}
				}
				named = append(named, svc)
			}
			out[f] = append(out[f], svc)
		}
	}
	return out, nil
}

// declared adds to taken the Go names protoc-gen-go gives f's messages,
// nested or not, enums and their maps, enum values, oneof fields' wrappers,
// proto2 defaults and extensions.
func declared(taken map[string]string, f *protogen.File) {
	enums := func(es []*protogen.Enum) {
		for _, e := range es {
			taken[e.GoIdent.GoName] = "enum " + string(e.Desc.FullName()) + " is named"
			taken[e.GoIdent.GoName+"_name"] = "enum " + string(e.Desc.FullName()) + "'s name map is named"
			taken[e.GoIdent.GoName+"_value"] = "enum " + string(e.Desc.FullName()) + "'s value map is named"
			for _, v := range e.Values {
				taken[v.GoIdent.GoName] = "enum value " + string(v.Desc.FullName()) + " is named"
			}
		}
	}
	extensions := func(xs []*protogen.Extension) {
		for _, x := range xs {
			taken["E_"+x.GoIdent.GoName] = "extension " + string(x.Desc.FullName()) + " is named"
		}
	}
	var messages func([]*protogen.Message)
	messages = func(ms []*protogen.Message) {
		for _, m := range ms {
			taken[m.GoIdent.GoName] = "message " + string(m.Desc.FullName()) + " is named"
			for _, field := range m.Fields {
				if field.Desc.HasDefault() {
					taken["Default_"+m.GoIdent.GoName+"_"+field.GoName] = "field " + string(field.Desc.FullName()) + "'s default is named"
				}
			}
			enums(m.Enums)
			extensions(m.Extensions)
			for _, o := range m.Oneofs {
				if !o.Desc.IsSynthetic() { // proto3's optional has no wrapper
					for _, field := range o.Fields {
						taken[field.GoIdent.GoName] = "oneof field " + string(field.Desc.FullName()) + " is named"
					}
				}
			}
			messages(m.Messages)
		}
	}
	messages(f.Messages)
	enums(f.Enums)
	extensions(f.Extensions)
}

// generateFile writes f's file: the code of its processes, services.
func generateFile(gen *protogen.Plugin, f *protogen.File, services []*service) {
	g := gen.NewGeneratedFile(f.GeneratedFilenamePrefix+Suffix, f.GoImportPath)
	g.P("// Code generated by protoc-gen-braid. DO NOT EDIT.")
	g.P("// source: ", f.Desc.Path())
	g.P()
	g.P("package ", f.GoPackageName)
	l := newLocals(g, services)
	for _, svc := range services {
		generateService(g, svc, l)
	}
}

// locals are the names of the parameters and variables the code declares.
type locals struct {
	c, ctx, from, req, s, p, m, h, t, node, id, name, newHandler, opts, handler string
}

// newLocals imports the packages the file's code names, its own first, so
// that one of the application's named proto, proc, actor or context takes
// the digit, and names its locals after them: each as itself, or with "_"
// after it until no import has its name, which it would hide from the
// function it is declared in.
func newLocals(g *protogen.GeneratedFile, services []*service) locals {
	imported := map[string]bool{}
	use := func(ident protogen.GoIdent) {
		if pkg, _, ok := strings.CutLast(g.QualifiedGoIdent(ident), "."); ok {
			imported[pkg] = true
		}
	}
	use(protoPkg.Ident("Message"))
	use(procPkg.Ident("Process"))
	use(actorPkg.Ident("Serve"))
	use(contextPkg.Ident("Context"))
	for _, svc := range services {
		for _, r := range svc.rpcs {
			use(r.m.Input.GoIdent)
			if r.kind == call {
				use(r.m.Output.GoIdent)
			}
		}
	}
	local := func(name string) string {
		for imported[name] {
			name += "_"
		}
		return name
	}
	return locals{
		c: local("c"), ctx: local("ctx"), from: local("from"), req: local("req"),
		s: local("s"), p: local("p"), m: local("m"), h: local("h"), t: local("t"),
		node: local("node"), id: local("id"), name: local("name"),
		newHandler: local("newHandler"), opts: local("opts"), handler: local("H"),
	}
}

// kind is what an rpc stands for.
type kind int

const (
	call kind = iota // answered with its response
	send             // taken, and answered nothing
)

// rpc is one method of a service, checked.
type rpc struct {
	m     *protogen.Method
	kind  kind
	empty bool // the request has no fields: it is left out of the signatures
}

// service is a service marked as a process, checked: what the generated
// identifiers are made from and how its processes are named.
type service struct {
	s      *protogen.Service
	name   string // the Go name
	fixed  string // the registered name, for a process with one
	prefix string // the prefix of the registered names, for processes named per instance
	rpcs   []rpc
}

func check(s *protogen.Service) (*service, error) {
	opts, _ := proto.GetExtension(s.Desc.Options(), braidv1.E_Process).(*braidv1.ProcessOptions)
	if opts.GetName() != "" && opts.GetPrefix() != "" {
		return nil, fmt.Errorf("%s: a process has a name or a prefix, not both", s.Desc.FullName())
	}
	out := &service{s: s, name: s.GoName, fixed: opts.GetName(), prefix: opts.GetPrefix()}
	if goName := opts.GetGoName(); goName != "" {
		if !token.IsIdentifier(goName) || !token.IsExported(goName) {
			return nil, fmt.Errorf("%s: go_name %q is not an exported Go identifier", s.Desc.FullName(), goName)
		}
		out.name = goName
	}
	inputs := map[kind]map[protoreflect.FullName]string{call: {}, send: {}} // by kind: the rpc that takes each message
	methods := map[string]string{}                                          // by method of the address: the rpc
	for _, m := range s.Methods {
		if m.Desc.IsStreamingClient() || m.Desc.IsStreamingServer() {
			return nil, fmt.Errorf("%s: a process takes messages and answers calls: no streaming", m.Desc.FullName())
		}
		r := rpc{m: m, empty: m.Desc.Input().Fields().Len() == 0 && m.Desc.Input().ExtensionRanges().Len() == 0}
		if slices.Contains(reserved, m.GoName) {
			return nil, fmt.Errorf("%s: an rpc may not be named as a method of the address or of a lifecycle interface: %s", m.Desc.FullName(), strings.Join(reserved, ", "))
		}
		if isSend, _ := proto.GetExtension(m.Desc.Options(), braidv1.E_Send).(bool); isSend {
			if m.Desc.Output().FullName() != emptyMessage {
				return nil, fmt.Errorf("%s: a send answers nothing: it returns %s, not %s", m.Desc.FullName(), emptyMessage, m.Desc.Output().FullName())
			}
			r.kind = send
		}
		// Two rpcs of one service may have one Go name: foo_bar and FooBar.
		if other, ok := methods[m.GoName]; ok {
			return nil, fmt.Errorf("%s: it would generate the method %s, which %s does too", m.Desc.FullName(), m.GoName, other)
		}
		methods[m.GoName] = string(m.Desc.Name())
		if other, taken := inputs[r.kind][m.Desc.Input().FullName()]; taken {
			return nil, fmt.Errorf("%s: %s takes %s too: a message is dispatched by its type, to one rpc", m.Desc.FullName(), other, m.Desc.Input().FullName())
		}
		inputs[r.kind][m.Desc.Input().FullName()] = m.GoName
		out.rpcs = append(out.rpcs, r)
	}
	return out, nil
}

// idents are the identifiers the service's code declares in its package.
func (svc *service) idents() []string {
	name := svc.name
	out := []string{name + "Addr", name + "AddrOf", name + "Stub", name + "Handler", "handle" + name + "Call", "handle" + name + "Message", "Unimplemented" + name + "Handler", "Run" + name, name + "Child"}
	if svc.fixed != "" || svc.prefix != "" {
		out = append(out, name+"Process", name+"At", name+"Global")
	}
	return out
}

// overlaps reports whether a process of svc and one of other may register
// under one name: two names alike, a name under a prefix, or a prefix that
// begins with the other. Each has a name or a prefix.
func (svc *service) overlaps(other *service) bool {
	switch {
	case svc.fixed != "" && other.fixed != "":
		return svc.fixed == other.fixed
	case svc.fixed != "":
		return strings.HasPrefix(svc.fixed, other.prefix)
	case other.fixed != "":
		return strings.HasPrefix(other.fixed, svc.prefix)
	}
	return strings.HasPrefix(svc.prefix, other.prefix) || strings.HasPrefix(other.prefix, svc.prefix)
}

// registers says, for an error, what a process of svc registers under.
func (svc *service) registers() string {
	if svc.prefix != "" {
		return fmt.Sprintf("the %s process, %q + id,", svc.name, svc.prefix)
	}
	return fmt.Sprintf("the %s process, %q,", svc.name, svc.fixed)
}

// names are the Go identifiers a service's code is written with.
type names struct {
	addr, process, caller, context, message string
}

// generateService writes svc's code. The printer puts a blank line before
// each declaration with a doc comment, and g.P() before the others.
func generateService(g *protogen.GeneratedFile, svc *service, l locals) {
	s := svc.s
	name := svc.name
	client, stub, server := name+"Addr", name+"Stub", name+"Handler"
	handleCall, handleMessage := "handle"+name+"Call", "handle"+name+"Message"
	msg := g.QualifiedGoIdent(protoPkg.Ident("Message"))
	id := names{
		addr:    g.QualifiedGoIdent(procPkg.Ident("Addr")) + "[" + msg + "]",
		process: g.QualifiedGoIdent(procPkg.Ident("Process")) + "[" + msg + "]",
		caller:  g.QualifiedGoIdent(procPkg.Ident("Caller")),
		context: g.QualifiedGoIdent(contextPkg.Ident("Context")),
		message: msg,
	}

	// The registered names, and the constructors from them.
	switch {
	case svc.fixed != "":
		g.P("// ", name, "Process is the name a process of the ", name, " service is registered under on its node.")
		g.P("const ", name, "Process = ", fmt.Sprintf("%q", svc.fixed))
	case svc.prefix != "":
		g.P("// ", name, "Process is the name the process of the ", name, " service for ", l.id, " is registered under on its node.")
		g.P("func ", name, "Process(", l.id, " string) string { return ", fmt.Sprintf("%q", svc.prefix), " + ", l.id, " }")
	}
	g.P("// ", client, " addresses a process of the ", name, " service; its methods are its rpcs.")
	doc(g, s.Comments)
	g.P("type ", client, " struct{ ", id.addr, " }")
	g.P("// ", client, "Of addresses ", l.t, ", a PID, a Name or a global name, as a process of the ", name, " service.")
	g.P("func ", client, "Of(", l.t, " ", g.QualifiedGoIdent(procPkg.Ident("Target")), ") ", client, " {")
	g.P("return ", client, "{", g.QualifiedGoIdent(procPkg.Ident("AddrOf")), "[", id.message, "](", l.t, ")}")
	g.P("}")
	named, global := g.QualifiedGoIdent(procPkg.Ident("Name")), g.QualifiedGoIdent(procPkg.Ident("Global"))
	switch {
	case svc.fixed != "":
		g.P("// ", name, "At addresses the process of the ", name, " service on ", l.node, ", registered as ", name, "Process.")
		g.P("func ", name, "At(", l.node, " string) ", client, " {")
		g.P("return ", client, "Of(", named, "{Node: ", l.node, ", Name: ", name, "Process})")
		g.P("}")
		g.P("// ", name, "Global addresses the process of the ", name, " service that holds the global name ", name, "Process, wherever it runs.")
		g.P("func ", name, "Global() ", client, " {")
		g.P("return ", client, "Of(", global, "{Name: ", name, "Process})")
		g.P("}")
	case svc.prefix != "":
		g.P("// ", name, "At addresses the process of the ", name, " service for ", l.id, " on ", l.node, ", registered as ", name, "Process(", l.id, ").")
		g.P("func ", name, "At(", l.node, ", ", l.id, " string) ", client, " {")
		g.P("return ", client, "Of(", named, "{Node: ", l.node, ", Name: ", name, "Process(", l.id, ")})")
		g.P("}")
		g.P("// ", name, "Global addresses the process of the ", name, " service that holds the global name ", name, "Process(", l.id, "), wherever it runs.")
		g.P("func ", name, "Global(", l.id, " string) ", client, " {")
		g.P("return ", client, "Of(", global, "{Name: ", name, "Process(", l.id, ")})")
		g.P("}")
	}

	// The address's methods, and the stub's, which call them.
	ctx := l.ctx + " " + id.context
	for _, r := range svc.rpcs {
		in := g.QualifiedGoIdent(r.m.Input.GoIdent)
		req, arg := ", "+l.req+" *"+in, l.req
		if r.empty {
			req, arg = "", "&"+in+"{}"
		}
		if r.kind == send {
			g.P(leading(r.m.Comments, "// "+r.m.GoName+" sends "+describe(r, l)+" to the process, which answers nothing."))
			g.P("func (", l.c, " ", client, ") ", r.m.GoName, "(", ctx, ", ", l.from, " ", id.caller, req, ") error {")
			g.P("return ", l.c, ".Send(", l.ctx, ", ", l.from, ", ", arg, ")")
		} else {
			out := g.QualifiedGoIdent(r.m.Output.GoIdent)
			g.P(leading(r.m.Comments, "// "+r.m.GoName+" calls the process with "+describe(r, l)+" and waits for its "+r.m.Output.GoIdent.GoName+"."))
			g.P("func (", l.c, " ", client, ") ", r.m.GoName, "(", ctx, ", ", l.from, " ", id.caller, req, ") (*", out, ", error) {")
			g.P("return ", l.c, ".Call[*", out, "](", l.ctx, ", ", l.from, ", ", arg, ")")
		}
		g.P("}")
	}
	g.P("// ", stub, " is an address bound to the node or process its calls and sends")
	g.P("// are made as: ", client, "'s methods, without from.")
	g.P("type ", stub, " struct {")
	g.P("addr ", client)
	g.P("from ", id.caller)
	g.P("}")
	g.P("// From binds ", l.c, " to ", l.from, ", the node or process its calls and sends are made as.")
	g.P("func (", l.c, " ", client, ") From(", l.from, " ", id.caller, ") ", stub, " {")
	g.P("return ", stub, "{", l.c, ", ", l.from, "}")
	g.P("}")
	for _, r := range svc.rpcs {
		req, arg := handlerReq(g, r, l.req), ""
		if !r.empty {
			arg = ", " + l.req
		}
		g.P("// ", r.m.GoName, " is ", client, ".", r.m.GoName, ", from the stub's node or process.")
		g.P("func (", l.c, " ", stub, ") ", r.m.GoName, "(", ctx, req, ") ", handlerResult(g, r), " {")
		g.P("return ", l.c, ".addr.", r.m.GoName, "(", l.ctx, ", ", l.c, ".from", arg, ")")
		g.P("}")
	}

	// The handler, its dispatch, and the implementation of nothing.
	logged := g.QualifiedGoIdent(actorPkg.Ident("Log")) + "(" + l.ctx + ").Warn"
	sender := g.QualifiedGoIdent(procPkg.Ident("Sender")) + "(" + l.ctx + ")"
	g.P("// ", server, " is what a process of the ", name, " service does with what it is")
	g.P("// sent: a method per call, whose result is the reply, as actor.CallHandler's")
	g.P("// is, and one per send, each given the message's context; and the actor's")
	g.P("// Init, Terminate, HandleDown and HandleExited, so that one of another")
	g.P("// signature does not compile. Run", name, " and ", name, "Child run it as an actor;")
	g.P("// Unimplemented", server, " answers for the methods an implementation leaves out.")
	g.P("type ", server, " interface {")
	for _, r := range svc.rpcs {
		g.P(r.m.GoName, "(", ctx, handlerReq(g, r, l.req), ") ", handlerResult(g, r))
	}
	for _, i := range lifecycle {
		g.P(g.QualifiedGoIdent(actorPkg.Ident(i)))
	}
	g.P("}")
	cm := ctx + ", " + l.m + " " + id.message
	g.P("// ", handleCall, " answers a call to a process of the ", name, " service through ", l.s, ";")
	g.P("// a call of another type is answered proc.ErrType.")
	g.P("func ", handleCall, "(", l.s, " ", server, ", ", cm, ") (", id.message, ", error) {")
	dispatch(g, svc.rpcs, call, l)
	g.P("return nil, ", g.QualifiedGoIdent(procPkg.Ident("ErrType")))
	g.P("}")
	g.P("// ", handleMessage, " takes a send to a process of the ", name, " service through ", l.s, ";")
	g.P("// a message of another type is logged and dropped, as actor.CallsOnly drops")
	g.P("// one. A message the process is sent other than through its address is")
	g.P("// declared as a send too.")
	g.P("func ", handleMessage, "(", l.s, " ", server, ", ", cm, ") error {")
	dispatch(g, svc.rpcs, send, l)
	g.P(logged, `("`, lowerFirst(name), `: dropped a message that is not one of its sends", "from", `, sender, `, "type", `, g.QualifiedGoIdent(protoPkg.Ident("MessageName")), "(", l.m, "))")
	g.P("return nil")
	g.P("}")
	g.P("// Unimplemented", server, " answers proc.ErrType to every call, drops every send,")
	g.P("// and does nothing in Init, Terminate, HandleDown and HandleExited, as an actor")
	g.P("// without them does: for an implementation to embed, by value, and override")
	g.P("// what it handles. Embedded as a nil pointer, its methods panic, Init at")
	g.P("// every start.")
	g.P("type Unimplemented", server, " struct{}")
	unimplemented := "func (Unimplemented" + server + ") "
	for _, r := range svc.rpcs {
		if r.kind == send {
			g.P(unimplemented, r.m.GoName, "(", ctx, handlerReq(g, r, "_"), ") error {")
			g.P(logged, `("`, lowerFirst(name), `: dropped `, r.m.GoName, `, which is not implemented", "from", `, sender, ")")
			g.P("return nil")
		} else {
			g.P(unimplemented, r.m.GoName, "(", id.context, handlerReq(g, r, ""), ") ", handlerResult(g, r), " {")
			g.P("return nil, ", g.QualifiedGoIdent(procPkg.Ident("ErrType")))
		}
		g.P("}")
		g.P()
	}
	g.P(unimplemented, "Init(", id.context, ") error { return nil }")
	g.P()
	g.P(unimplemented, "Terminate(", id.context, ", error) {}")
	g.P()
	g.P(unimplemented, "HandleDown(", id.context, ", ", g.QualifiedGoIdent(procPkg.Ident("Down")), ") error { return nil }")
	g.P()
	g.P(unimplemented, "HandleExited(", id.context, ", ", g.QualifiedGoIdent(procPkg.Ident("Exited")), ") error { return nil }")

	// The actor, and a supervisor's child of it.
	fn := "func(*" + id.process + ") error"
	g.P("// Run", name, " runs ", l.h, " as an actor of the ", name, " service, for Node.Spawn,")
	g.P("// Process.Spawn or Process.SpawnMonitor: its calls and sends go to ", l.h, "'s")
	g.P("// methods for them, and its Init, Terminate, HandleDown and HandleExited")
	g.P("// run as under actor.Run.")
	g.P("func Run", name, "(", l.h, " ", server, ") ", fn, " {")
	g.P("return ", g.QualifiedGoIdent(actorPkg.Ident("Serve")), "(", l.h, ", ", handleCall, ", ", handleMessage, ")")
	g.P("}")
	spec, opts := g.QualifiedGoIdent(actorPkg.Ident("ChildSpec")), l.opts+" ..."+g.QualifiedGoIdent(procPkg.Ident("SpawnOption"))
	var param, registered string
	switch {
	case svc.fixed != "":
		g.P("// ", name, "Child is a supervisor's child of the ", name, " service, registered as")
		g.P("// ", name, "Process, that runs a handler ", l.newHandler, " builds afresh at every start.")
		registered = name + "Process"
	case svc.prefix != "":
		g.P("// ", name, "Child is a supervisor's child of the ", name, " service for ", l.id, ", registered")
		g.P("// as ", name, "Process(", l.id, "), that runs a handler ", l.newHandler, " builds afresh at every start.")
		param, registered = l.id+" string, ", name+"Process("+l.id+")"
	default:
		g.P("// ", name, "Child is a supervisor's child of the ", name, " service, registered as ", l.name, ",")
		g.P("// or anonymous for \"\", that runs a handler ", l.newHandler, " builds afresh at every start.")
		param, registered = l.name+" string, ", l.name
	}
	g.P("// ", l.opts, " are as for actor.ChildFunc.")
	g.P("func ", name, "Child[", l.handler, " ", server, "](", param, l.newHandler, " func() ", l.handler, ", ", opts, ") ", spec, " {")
	g.P("return ", g.QualifiedGoIdent(actorPkg.Ident("ChildFunc")), "(", registered, ", func(", l.p, " *", id.process, ") error {")
	g.P("return Run", name, "(", l.newHandler, "())(", l.p, ")")
	g.P("}, ", l.opts, "...)")
	g.P("}")
}

// handlerReq is the request parameter of a handler method, named req, or
// not when req is "": none for a request with no fields.
func handlerReq(g *protogen.GeneratedFile, r rpc, req string) string {
	if r.empty {
		return ""
	}
	return ", " + req + " *" + g.QualifiedGoIdent(r.m.Input.GoIdent)
}

// handlerResult is what a handler method returns: the reply for a call.
func handlerResult(g *protogen.GeneratedFile, r rpc) string {
	if r.kind == send {
		return "error"
	}
	return "(*" + g.QualifiedGoIdent(r.m.Output.GoIdent) + ", error)"
}

// describe says what a method sends: req, or the message's name when it
// has no fields and is not passed.
func describe(r rpc, l locals) string {
	if r.empty {
		return "a " + r.m.Input.GoIdent.GoName
	}
	return l.req
}

// dispatch writes the type switch over the message's body that hands the
// rpcs of kind k to the handler; nothing when there are none.
func dispatch(g *protogen.GeneratedFile, rpcs []rpc, k kind, l locals) {
	var cases []rpc
	for _, r := range rpcs {
		if r.kind == k {
			cases = append(cases, r)
		}
	}
	if len(cases) == 0 {
		return
	}
	if slices.ContainsFunc(cases, func(r rpc) bool { return !r.empty }) {
		g.P("switch ", l.req, " := ", l.m, ".(type) {")
	} else {
		g.P("switch ", l.m, ".(type) {")
	}
	for _, r := range cases {
		g.P("case *", g.QualifiedGoIdent(r.m.Input.GoIdent), ":")
		if r.empty {
			g.P("return ", l.s, ".", r.m.GoName, "(", l.ctx, ")")
		} else {
			g.P("return ", l.s, ".", r.m.GoName, "(", l.ctx, ", ", l.req, ")")
		}
	}
	g.P("}")
}

// doc writes c's leading comment as a further paragraph of a doc comment.
func doc(g *protogen.GeneratedFile, c protogen.CommentSet) {
	if text := trimmed(c); text != "" {
		g.P("//")
		g.P(text)
	}
}

// trimmed is c's leading comment as Go comment lines, "" when there is
// none.
func trimmed(c protogen.CommentSet) string {
	if strings.TrimSpace(string(c.Leading)) == "" {
		return ""
	}
	return strings.TrimSuffix(c.Leading.String(), "\n")
}

// leading is the comment a declaration gets: the proto's leading comment,
// or fallback when it has none.
func leading(c protogen.CommentSet, fallback string) string {
	if text := trimmed(c); text != "" {
		return text
	}
	return fallback
}

func lowerFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToLower(r)) + s[n:]
}
