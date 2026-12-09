# Phase 160 — a smaller image

**Status:** planned 2026-12-09, from the author's request and the survey
below, and reviewed the same day ("The review"). Subtask 1 (the plan,
and stripped builds) done 2026-12-09. Subtask 2 (`gopackages` without
`logon`) done 2026-12-09, tagged `v0.1.6` there and pushed. Subtask 3
(govax on `v0.1.6`) done 2026-12-09. Subtask 4 (compressed embedded
files) done 2026-12-09. Subtask 5 (documents) done 2026-12-09. Subtask 6
(`tools/build.ps1`, added at the author's request) done 2026-12-09,
and the author's checks on Windows ("Hands-on checks by the author") all
passed, 2026-12-09. The phase is done: tools/build's binary is 30.1 MB on macOS,
from 48.7 MB.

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

A govax built by `tools/build` (and `cmd/govax/build.sh`) about a third
smaller, with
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

**D.1 — the build scripts strip.** `tools/build`, the script the README
and `build -i` use, and `cmd/govax/build.sh` build with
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
   one-shot command's time with and without. (done 2026-12-09)
5. Documents and close-out: CLAUDE.md's build notes, PERFORMANCE.md's
   size study, PLAN.md's summary. (done 2026-12-09)
6. `tools/build.ps1`, a PowerShell script that builds a Windows
   `govax.exe` as `tools/build` does (added 2026-12-09 at the author's
   request). (done 2026-12-09; checked on Windows by the author
   2026-12-09)

## Hands-on checks by the author

On a Windows system, from a fresh clone:

1. `tools\build.ps1` builds `govax.exe` (about 31 MB on amd64), and
   `.\govax --version` reports buildver.txt's version.
2. `tools\build.ps1 -i` adds one to buildver.txt; `git diff` shows only
   the number changed (no byte order mark, no CR LF).
3. `tools\build.ps1 -g` builds the larger, unstripped binary.
4. `.\govax` starts a console session, and `HELP COPY` and `SHOW TIME`
   work (the help and the grammar come from the compressed files).
5. Whether the script warned about CR LF line endings. If it did, git's
   `core.autocrlf` is on, and govax's text files will have been built in
   with CR LF; whether govax copes was never tried (none of its
   developers builds on Windows). A clone made with `git clone -c
   core.autocrlf=false` avoids it.

**Result (2026-12-09):** all passed, on an ARM Windows system. The
script warned about CR LF line endings in the author's first clone
(`core.autocrlf` on); recloned with `-c core.autocrlf=false`, the build
and the ad hoc checks went fine. The arm64 `govax.exe` was 29,602,304
bytes, within a kilobyte of the cross-build from macOS (29,601,280).
The author also tried the build in the first clone, CR LF and all: `go
generate` failed, govax's FORTRAN compiler rejecting each line of FCALC's
sources (`%FORT-E-BADCHAR, the character "\r" is not allowed here`). So a
`.gitattributes` of `* -text` now keeps every file as committed, whatever a
clone's `core.autocrlf`; see the log.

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
- **2026-12-09 — subtask 3.** With the author's leave, `gopackages`'
  commit and tag `v0.1.6` were pushed.
  `GOWORK=off go get github.com/tucats/gopackages@v0.1.6` and `go mod
  tidy` pinned it and dropped `resty` and `golang.org/x/net` from
  govax's `go.mod`; `GOWORK=off go build ./...` and `cmd/govax`'s tests
  pass. `main.go`'s `MakePrivate("logon")` and `MakePrivate("insecure")`
  went: the entries they hid no longer exist. No document named them.
- **2026-12-09 — subtask 4.** `internal/embedzip` (a leaf): `Build`
  makes an archive of an `fs.FS`'s files, in name order with no time
  stamps, deflated at the best level; `Open` serves one through
  `archive/zip`'s reader, which is an `fs.FS` with the implied
  directories (`fstest.TestFS` passes). The seven packages
  (`bootdata`, `dclshr`, `fcalc`, `ftnrtl`, `pcalc`, `plirtl`, `what`)
  each have `embed_files.go` (`!govax_zip`, their old `//go:embed`) and
  `embed_zip.go` (`govax_zip`, `embed.zip`); `Files` is an `fs.FS` now,
  read with `fs.ReadFile` and `fs.ReadDir` (`sysvol`, two tests).
  `internal/embedzip/gen` reads each package's files through the package,
  so the patterns stay in one place, and writes its archive only when it
  changes: 5,162,896 bytes of files in 1,725,861. It refuses to run in a
  tagged build, where its tests skip. `TestArchivesMatchFiles` holds each
  archive to its files byte for byte, and `TestTargetsComplete` holds
  gen's list to the packages with an `embed_zip.go`. `.gitignore` has
  `internal/*/embed.zip`.
  The surprise: `tools/build`, not `cmd/govax/build.sh`, is the script
  the README, the user's guide, and `build -i` use. Both now run the
  generator after `go generate ./...`, and build stripped with the tag;
  both take `-g`. tools/build's whole run takes 4.4 seconds.
  The whole suite passes both with and without `-tags govax_zip` (99
  packages; the tagged run found that gen's first check, a panic in
  `init`, stopped its own test binary, so it became a check in `run`).
  tools/build's binary is 30,097,570 bytes, from 33,472,834 (−3.38 M).
  A MACRO object made by each build is the same bytes.
  A one-shot command's cost, the median of 20 runs on the author's
  machine, the raw build against the compressed: `--version` 9.6 against
  10.4 ms; `macro hello.mar` with no system volume (the macro library read
  from the embedded files) 22.1 against 24.8 ms; a console session's
  `SHOW TIME` and `EXIT` with no system volume 23.9 against 25.2 ms. Most
  of the cost is the RTL and DCLSHR images, which their packages read
  when govax starts.
- **2026-12-09 — subtask 5.** CLAUDE.md (the overview's phase list,
  Build & test's note on release builds and embedding, the
  architecture's `internal/embedzip`), README.md and USERS-GUIDE.md's
  "Building govax" (stripped, compressed, `-g`, `go install` larger),
  tools/README.md, PERFORMANCE.md's study of the size, and PLAN.md's
  summary.
- **2026-12-09 — subtask 6.** At the author's request, `tools/build.ps1`:
  the version and the UTC build time injected, `go generate ./...` (or
  `-NoGenerate`), the archives, and a stripped `-trimpath` build with the
  tag for `GOOS=windows`, the architecture `go env GOARCH`'s unless
  `-Arch`; `-i` increments buildver.txt (UTF-8 with no byte order mark,
  LF), `-g` keeps the symbols, `-o` names the output. It warns when the
  checkout has CR LF line endings. Tried here with PowerShell 7 (`pwsh`)
  on macOS, which cross-builds: amd64 31.4 MB and arm64 28.2 MB (38.9 MB
  with `-g`), each a PE32+ console executable with the version and time
  in it; `-i` changed only the number. Windows PowerShell 5.1 itself and
  a run on Windows are the author's checks.
- **2026-12-09 — the author's checks on Windows.** All passed (the
  result is under "Hands-on checks by the author"): the build, `-i`,
  `-g`, and a console session, from a clone made with `core.autocrlf`
  off after the script warned about the first.
- **2026-12-09 — `.gitattributes`.** The author's build in a CR LF
  checkout failed in `go generate` (FCALC's sources, `%FORT-E-BADCHAR` on
  each line's `\r`). The repository now has a `.gitattributes` of `* -text`:
  git converts no file's line endings, so a clone is the committed bytes
  whatever `core.autocrlf` says, and the 123 oracle logs and listings
  that hold carriage returns on purpose, and `reference/eVAX`'s CR LF
  file, keep them too (an LF-only conversion would have changed those).
  Checked with a clone with `core.autocrlf` true: the sources and grammar
  LF, the eVAX file CR LF, `git status` clean, every file `attr/-text`.
  The files already committed are unchanged; diffs and merges still
  treat them as text. `build.ps1`'s warning stays, for a clone made
  before, and now says to clone again; the docs' "clone with
  `core.autocrlf=false`" went.
- **2026-12-09 — `.gitattributes` on Windows.** The author pushed it and
  cloned afresh on Windows, `core.autocrlf` as before: no warning from
  `build.ps1`, and the build and the tests ran cleanly.
