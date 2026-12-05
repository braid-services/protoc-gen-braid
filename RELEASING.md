# Releasing

One module, `braid.services/protoc-gen-braid`, released by a tag on main
and its notes in [CHANGES.md](CHANGES.md), as proc and actor are. No
script: each step below is one command or one check.

Before 1.0, a release that changes the generated API or the options, or
refuses a contract the last one took, is a minor one (v0.N.0), and its
notes say how to move; one that does none of these is a patch (v0.N.M).

## Before the tag

1. **The notes.** CHANGES.md's section for the release, its heading the
   version and the date, says what broke and how to move, what was added,
   and what was fixed. A change to the code the plugin writes is a change
   to an application's API, and a change to `options.proto` one to every
   application's copy of it: the notes say so. Pushed to main first, so
   that the checks below run on the commit to tag.
2. **proc and actor are releases.** `go.mod` requires tagged versions of
   both, not commits of their main: the test protos' generated code
   compiles against them, and an application that installs the plugin
   gets at least those.
3. **The slow checks** pass on the commit to tag, as CI does, the README
   followed in a new module (`scripts/readme.sh`) included: both mutation
   passes (`gh workflow run mutation.yml --ref main`), with no survivor
   unexplained.
4. **The import path is served.** From a clean module outside the
   repository, `GOPROXY=direct go list -m braid.services/protoc-gen-braid@main`
   resolves, and
   `curl -fsS 'https://braid.services/protoc-gen-braid?go-get=1'` answers
   with `<meta name="go-import" content="braid.services/protoc-gen-braid
   git https://github.com/braid-services/protoc-gen-braid">`.

## The tag

The commit tagged is the one the checks ran on, which each run's page
names; it is main's head, or a change landed meanwhile and the checks it
touches run again.

```sh
git fetch origin
git tag -a vX.Y.Z -m vX.Y.Z <commit>
git push origin vX.Y.Z
```

Never tag a version not meant to exist: the module proxy keeps every
version it has fetched, and deleting or moving the tag changes nothing
there. A release that was a mistake is retracted by the next one, with a
`retract` directive in `go.mod`.

## After the tag

- The GitHub release, with the notes:
  `gh release create vX.Y.Z --verify-tag --title vX.Y.Z --notes-file notes.md`
  (`--verify-tag`, or a tag missing from origin is made from main), the
  file holding CHANGES.md's section with its links made absolute
  (`https://github.com/braid-services/protoc-gen-braid/blob/vX.Y.Z/docs/DESIGN.md`):
  a release page resolves a relative one under `/releases`.
- The proxy fetches it, after which pkg.go.dev lists it:
  `GOPROXY=https://proxy.golang.org go list -m braid.services/protoc-gen-braid@vX.Y.Z`.
- Each module of the organization that requires the plugin moves to the
  release with `go get -tool braid.services/protoc-gen-braid@vX.Y.Z`,
  copies the release's `proto/braid/v1/options.proto` over its own
  `third_party/braid/v1/options.proto`, and runs `buf generate`; from the
  organization's checkout, `find . -name go.mod -not -path
  '*/node_modules/*' -exec grep -l 'braid\.services/protoc-gen-braid v' {} +`
  lists them, the site's docs module included.
- The site, braid-services/site, gives the release: `src/modules.ts`'s
  `release` for the plugin names the version, in place of its
  `prerelease` at the first one, and its pages that say which version is
  out say so, as do the READMEs of the modules above. Pushing its main
  publishes braid.services.
