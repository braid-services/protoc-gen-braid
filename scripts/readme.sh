#!/bin/sh
# readme.sh follows README.md in a new module, example.com/app, with this
# checkout as the plugin: it writes the README's contract, buf.yaml,
# buf.gen.yaml and program, runs its commands that install the plugins,
# the braid one at v0.0.0, which is this checkout, and that copy and check
# the options, and fails unless buf lints and generates, and the program
# prints what the README says it prints.
#
#   scripts/readme.sh [dir]
#
# dir, empty or not there, is where the module is made and kept, a
# temporary one removed at the end by default. buf is $BUF, buf on the
# PATH by default.
set -eu

repo=$(cd "$(dirname "$0")/.." && pwd)
buf=${BUF:-buf}
if [ $# -gt 0 ]; then
	app=$1
	if [ -n "$(ls -A "$app" 2>/dev/null)" ]; then
		echo "$app is not empty" >&2
		exit 1
	fi
else
	app=$(mktemp -d)
	trap 'rm -rf "$app"' EXIT
fi

# block prints the README's block fenced as ```$1 whose first line begins
# with $2, and fails when there is none.
block() {
	awk -v fence="\`\`\`$1" -v first="$2" '
		$0 == fence && !in_block { in_block = 1; n = 0; ok = 0; next }
		in_block && $0 == "```" { if (ok) { found = 1; exit } in_block = 0; next }
		in_block { n++; if (n == 1) ok = index($0, first) == 1; if (ok) print }
		END { exit !found }' "$repo/README.md" || {
		echo "README.md has no \`\`\`$1 block beginning \"$2\"" >&2
		return 1
	}
}

# Each block is read into a variable first, as set -e checks an
# assignment's status and not that of a command's argument.
install=$(block sh 'go get -tool')
copy=$(block sh 'mkdir -p third_party/braid/v1')
check=$(block sh 'diff third_party/braid/v1/options.proto')

mkdir -p "$app"
cd "$app"
go mod init example.com/app
go mod edit -require=braid.services/protoc-gen-braid@v0.0.0 \
	-replace=braid.services/protoc-gen-braid="$repo"
case $install in
*' braid.services/protoc-gen-braid') sh -eu -c "$install@v0.0.0" ;;
*)
	echo "README.md's go get does not end with braid.services/protoc-gen-braid: $install" >&2
	exit 1
	;;
esac

sh -eu -c "$copy"
# A copy from the module cache is read-only, as the cache is: the copy runs
# again over one, as an upgrade does.
chmod a-w third_party/braid/v1/options.proto
sh -eu -c "$copy"
mkdir -p proto/echo/v1
block proto 'syntax = "proto3";' >proto/echo/v1/echo.proto
block yaml '# buf.yaml' >buf.yaml
block yaml '# buf.gen.yaml' >buf.gen.yaml
block go 'package main' >main.go

$buf lint
$buf generate
go mod tidy
go vet ./...
program=$(block go 'package main')
want=$(printf '%s\n' "$program" | awk '/\/\/ It prints:$/ { p = 1; next } p && /^\t\/\/ / { sub(/^\t\/\/ /, ""); print }')
got=$(go run .)
if [ -z "$want" ] || [ "$got" != "$want" ]; then
	printf 'the program printed:\n%s\nREADME.md says it prints:\n%s\n' "$got" "$want" >&2
	exit 1
fi
sh -eu -c "$check"
echo "README.md followed: the program printed what it says"
