package testpb_test

import (
	"os"
	"strings"
	"testing"
)

// The README's program is readme_test.go, as an application would write
// it: a main package, the generated code its own, and Example its main. So
// the program builds against what the plugin writes and prints what it
// says.
func TestREADME(t *testing.T) {
	readme, err := os.ReadFile("../../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	crlf := strings.NewReplacer("\r\n", "\n")
	_, block, ok := strings.Cut(crlf.Replace(string(readme)), "```go\npackage main\n")
	if !ok {
		t.Fatal("README.md has no Go block of package main")
	}
	block, _, ok = strings.Cut(block, "```\n")
	if !ok {
		t.Fatal("README.md's Go block of package main does not end")
	}
	self, err := os.ReadFile("readme_test.go")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer(
		"package testpb_test\n", "",
		`echov1 "braid.services/protoc-gen-braid/internal/protocgen/testpb"`, `echov1 "example.com/app/gen/echo/v1"`,
		"func Example() {", "func main() {",
		"\t// Output:\n", "\t// It prints:\n",
	).Replace(crlf.Replace(string(self)))
	if block != want {
		t.Errorf("README.md's program is not readme_test.go's; it should read:\n%s", want)
	}
}
