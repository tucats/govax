# Phase 160 — a smaller image

**Status:** planned 2026-12-09, from the author's request and the survey
below, and reviewed the same day ("The review"). Subtask 1 (the plan,
and stripped builds) done 2026-12-09. Subtask 2 (`gopackages` without
`logon`) done 2026-12-09, tagged `v0.1.6` there and pushed. Subtask 3
(govax on `v0.1.6`) done 2026-12-09.

The author's request (2026-12-09): the govax executable has grown to
48–49 MB, depending on the platform. Survey where the space goes in the
macOS build, and say whether the embedded files hold anything that
doesn't belong, whether they should be compressed, and what else might
help. After the survey the author chose its first three
recommendations: strip release builds, compress the embedded files, and
drop the HTTP and TLS packages that `gopackages` brings in. The author
added that `gopackages`' `logon` command, which talks to a kind of server
no user of `gopackages` has, can go, and `gopackages` be retagged leaner
for every consumer. A one-shot command will pay a little to decompress
what it reads; the author expects that cost to be small.

## Goal

A govax built by `cmd/govax/build.sh` about a third smaller, with
nothing lost to a user: every embedded file still on the system volume
and still readable with no volume, panics' tracebacks and
`--cpu-profile` still symbolized, and a plain `go build`, `go test`, or
`go install` still working from a fresh clone.

## Survey (2026-12-09)

### S.1 How it was measured

`go build ./cmd/govax` on macOS (arm64, Go 1.26.0), then `size -m` for
the Mach-O sections, `go tool nm -size -sort size` summed by package,
and a search of the binary for each embedded file's bytes. The build was
48,733,426 bytes.

### S.2 Where the bytes go

| Part | Bytes | Share | What it is |
|---|---:|---:|---|
| Machine code (`__text`) | 14.2 M | 29% | govax's own packages are 10.1 M of it |
| `__gopclntab` | 10.6 M | 22% | Go's tables for stack traces, the garbage collector, and profiles; grows with the code, can't be removed |
| DWARF | 10.3 M | 21% | debug information (already compressed); `-ldflags=-s` or `-w` drops it |
| Symbol table (`__LINKEDIT`) | 3.6 M | 7% | `-ldflags=-s` drops it |
| String data | 6.0 M | 12% | 5.16 M of embedded files, about 0.85 M of string literals |
| Type descriptors, itabs, function metadata | 3.2 M | 7% | |
| Initialized data | 0.7 M | 1% | |

On darwin `-s` alone drops DWARF too: `-s` and `-s -w` both gave
35,939,042 bytes.

govax's own code: the FORTRAN compiler 2.4 M, PL/I 1.7 M, `corevms`
0.8 M, `rms` 0.7 M, `dclcmd` 0.6 M, `dclshell`, `librtl`, `debugger`,
`mthrtl`, and `asm` about 0.3 M each, then a long tail. Code size tracks
line counts (`fortran/sema`, the largest package at 1.1 M, has 45,000
lines); generic instantiations are only 0.4 M. Nothing in it is unusual.

### S.3 The embedded files

Every embedded file is stored as is: all 5,156,534 bytes are found
verbatim in the binary.

| Group | Raw | Deflate (per file) |
|---|---:|---:|
| FTNRTL's and PLIGRTL's `.mar` sources | 840 K | 287 K |
| FCALC's and PCALC's sources | 757 K | 223 K |
| HELPLIB.HLB | 605 K | 203 K |
| The `.exe` images (the RTLs, FCALC, PCALC, TYPE, DCLSHR, WHAT) | 599 K | 272 K |
| `help/*.hlp` | 570 K | 214 K |
| The system macro library and its two `.mar` sources | 853 K | 198 K |
| The debugger's help, `default.rom`, the grammars, the kernel, the rest | ~950 K | ~280 K |
| **All** | **5.16 M** | **1.68 M** (1.48 M with xz) |

Nothing doesn't belong. `internal/sysvol/files.go` puts every group on
the system volume on purpose (SYS$SOURCES, the help sources, the
examples), so the system can rebuild its own libraries. The only
redundancy is a `.hlb` or `.mlb` next to the sources it's built from;
compressed, that costs about 0.4 M, not worth building the libraries at
boot instead.

### S.4 What `gopackages` brings in

`gopackages/app-cli/app` imports `gopackages/rest` for its `logon`
command and its `--insecure` option, and `rest` imports
`gopkg.in/resty.v1`, which brings `net/http`, `crypto/tls`, cookiejar,
`golang.org/x/net/publicsuffix`, and `encoding/xml`. govax makes no HTTP
call. That chain measured 0.77 M of code and 0.15 M of data, with a
share of pclntab besides: about 1.5 M in all, an estimate (SSH keeps some
of `crypto/x509`). No consumer of `gopackages` in the author's tree
(`csv`, `blockprint`, `weather`, govax) uses `rest`, `Logon`, or
`InsecureAction`.

### S.5 Smaller items, not taken now

- Map literals' initializers: `vmserrors`' `init` functions about
  180 K of code, `corevms.init` 80 K, `mthrtl.init` 57 K, `rms.init`
  47 K, `cpu.init` 31 K. As static sorted tables they would be data, with
  less pclntab and a slightly faster start: perhaps 0.3–0.5 M.
- `cmd/govax` imports `golang.org/x/text/message` and `language` to
  format numbers; a small formatter would drop about 0.25 M.
- Not worth it: UPX (unreliable on arm64 macOS, breaks code signing),
  shrinking pclntab (can't be done), removing generics (0.4 M).

## Proposed decisions

**D.1 — build.sh strips.** `cmd/govax/build.sh` builds with
`-trimpath` and `-ldflags=-s -w` (both flags, for Linux, where `-s`
alone may leave DWARF). `-g` (`--debug`) keeps the symbols and DWARF,
for a debugger. Nothing govax does at run time reads the symbol table:
panics' tracebacks and `--cpu-profile` use pclntab, which stays.
`-trimpath` also keeps the build machine's directories out of the
binary. A plain `go build` is unchanged.

**D.2 — `gopackages` without `logon`.** Delete `app-cli/app/logon.go`,
the `logon` subcommand and the `--insecure` option from the application
grammar, `InsecureAction`, and the `rest` package; drop `resty` from its
`go.mod`; remove `util.AcceptedMediaType`, a server's helper no consumer
calls (`ego` and `egox` have their own), which is `gopackages`' last
import of `net/http`; remove the message texts only they used. `defs`' logon
settings keys and `errors`' logon errors stay: they cost nothing, and a
consumer's settings file may hold the keys. Tagged `v0.1.6`. Removing a
package is a breaking change, but no consumer uses it (S.4).

**D.3 — compressed embedded files, by a build tag.** Go can't compress
at build time, so a compressed copy has to be made before the build.
Committing zips as generated files would mean every edit to
`console.dcl` or a help file needs a `go generate` before the tests see
it, and a stale archive would be easy to ship. Instead:

- Each package that embeds files keeps its `//go:embed` of the raw
  files in a file built `//go:build !govax_zip`, and gets a second file,
  `//go:build govax_zip`, that embeds one `embed.zip` and opens it with
  `archive/zip`, whose reader is an `fs.FS`. The packages: `bootdata`,
  `fcalc`, `pcalc`, `ftnrtl`, `plirtl`, `dclshr`, `what` (`pli/sysdef`'s
  9 K is left raw).
- Their exported file systems become `fs.FS` (some are `embed.FS`
  today), read with `fs.ReadFile` and `fs.ReadDir`.
- A generator, `go run ./tools/embedzip`, built without the tag,
  imports those packages, walks each one's file system, and writes its
  `embed.zip`: members in sorted order, deflated, with fixed times, so
  the same files give the same archive. The archives are gitignored.
- build.sh runs the generator and builds with `-tags govax_zip`. `go
  build`, `go test`, and `go install` don't use the tag and embed the
  raw files as today, so nothing is ever stale and nothing new is
  committed.
- A test (untagged) builds each archive in memory with the generator's
  code and holds every member equal to the raw file it came from, so
  the tagged build serves the same bytes.

The cost: the tagged path is exercised only by build.sh and that test,
not by the whole suite, and `go install` gives the larger binary. Each
open of an embedded file decompresses it (the grammar, 117 K, is read
once at start; about a millisecond).

## The review (2026-12-09)

The author took D.1–D.3, and on D.3 added that a generate step a build
must run is fine, so long as the archives aren't in the repository, only
the files they're made from. D.3 keeps that, and keeps a build without
the step working too: without the tag the files are embedded raw.

## Subtasks

1. The survey, this plan, and stripped builds in build.sh (D.1).
   (done 2026-12-09)
2. `gopackages` without `logon` and `rest` (D.2), committed and tagged
   `v0.1.6` in its own repository; the author pushes the tag.
   (done 2026-12-09)
3. govax on `gopackages` `v0.1.6`: `go.mod` pinned, `GOWORK=off go build
   ./...` checked, the size measured. (done 2026-12-09)
4. Compressed embedded files (D.3): the build-tagged files, the
   generator, build.sh, the round-trip test; the size measured, and a
   one-shot command's time with and without.
5. Documents and close-out: CLAUDE.md's build notes, PERFORMANCE.md's
   size study, PLAN.md's summary.

## Progress log

- **2026-12-09 — subtask 1.** The survey (S.1–S.5) from a fresh build.
  build.sh now builds with `-trimpath -ldflags "-s -w ..."`; `-g` keeps
  the debug information. Its binary measured 35,839,954 bytes, from
  48,733,426 (−26%). `govax --version` reports the build, a panic's
  traceback still names functions and lines (pclntab stays; checked
  with a small program built the same way).
- **2026-12-09 — subtask 2.** In `gopackages` (`2ea697d`, tagged
  `v0.1.6`, a lightweight tag as the earlier ones are): `logon.go`, the
  `logon` and `--insecure` entries of the application grammar,
  `InsecureAction`, the `rest` package, `util.AcceptedMediaType`, and
  seven message texts (`app.logon`, `label.password.prompt`,
  `msg.logged.in`, `opt.insecure`, `opt.logon.server`, `opt.password`,
  `opt.username`) removed; `go mod tidy` dropped `resty` and
  `golang.org/x/net`. Its build, vet, and tests pass. Through `go.work`,
  govax no longer depends on `net/http`, `crypto/tls`, `encoding/xml`,
  cookiejar, publicsuffix, or `resty`, and build.sh's binary measured
  33,472,834 bytes, from 35,839,970 (−2.37 M, more than S.4's estimate).
  govax's `go.mod` still names `v0.1.5` until the tag is pushed
  (subtask 3).
- **2026-12-09 — subtask 3.** The author pushed nothing by hand: with
  the author's leave, `gopackages`' commit and tag `v0.1.6` were pushed.
  `GOWORK=off go get github.com/tucats/gopackages@v0.1.6` and `go mod
  tidy` pinned it and dropped `resty` and `golang.org/x/net` from
  govax's `go.mod`; `GOWORK=off go build ./...` and `cmd/govax`'s tests
  pass. `main.go`'s `MakePrivate("logon")` and `MakePrivate("insecure")`
  went: the entries they hid no longer exist. No document named them.
