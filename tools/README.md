# tools

Programs that help build and test govax. None of them is part of govax itself.

## build

`tools/build` is a shell script that builds `cmd/govax` with its version
number filled in, optionally for another OS or architecture. Run
`tools/build -h` for its options. `build -i` also adds one to the build
number kept in `cmd/govax/tools/buildver.txt`; it is run after each commit
of a feature or a significant fix, and the changed `buildver.txt` is
committed too.

After `go generate ./...` it runs `go run ./internal/embedzip/gen`, which
writes a compressed copy of each package's embedded files (`embed.zip`,
never committed), and builds with the `govax_zip` tag, which embeds those
copies, stripped (`-s -w -trimpath`); `build -g` keeps the symbol table and
debugging information. See `internal/embedzip` and
`docs/planning/PHASE-160 - a smaller image.md`.

## build.ps1

`tools\build.ps1` is `tools/build` for Windows, in PowerShell: it builds a
stripped `govax.exe` with the version and build time injected, after `go
generate ./...` and the embedded files' archives. `-i` increments the build
number, `-g` keeps the debugging information, `-Arch amd64` or `arm64`
chooses the architecture, `-o` names the output, and `-NoGenerate` skips
`go generate`. `Get-Help tools\build.ps1 -Detailed` (or `-h`) describes it.
With PowerShell 7 (`pwsh`) on macOS or Linux it cross-builds the Windows
executable. The repository's `.gitattributes` (`* -text`) keeps every
file's line endings as committed, whatever git's `core.autocrlf`; the script
warns if a checkout has CR LF anyway (a clone made before that file).

## odscheck

`tools/odscheck` checks an ODS-2 container's structure from its raw blocks,
as VMS's ANALYZE/DISK_STRUCTURE does, without mounting it through govax. It
is a Go module of its own, since only `internal/rms` may import `ods2`:

    cd tools/odscheck
    GOWORK=off go run . [-free] [-dirs] [-map] [-blocks N] CONTAINER

Its `main.go` describes the checks and the options.

## flake

`tools/flake` runs one test many times under stress, to reproduce a failure
that comes only on a loaded host (`docs/planning/PHASE-208 - flaky
tests.md`):

    go run ./tools/flake -run '^TestName$' -n 200 -p 36 ./internal/webline

`-p` is how many copies run at once, `-stall 300ms` stops each copy at
random for up to that long, `-procs` sets each copy's GOMAXPROCS, `-race`
builds with the race detector, and `-first` stops at the first failure. The
output of every failed copy is kept. It runs on macOS and Linux.

## ttdriven

`tools/ttdriven` puts the host's terminal on a driven Terminal, govax its
terminal driver, for trying the line editing and the output queue by
hand at a real terminal emulator (`docs/planning/PHASE-143 - terminal line
editing.md`, "Hands-on checks by the author"). It is a test hook: until the
multiuser console, nothing else in govax is driven.

    go run ./tools/ttdriven

At its `$ ` prompt it reads a line as DCL's reads are read (recalling the
last 20) and shows what it got between angle brackets. `TYPE [n]` writes n
lines, paced by the output queue (Ctrl/S, Ctrl/Q, Ctrl/O act on them);
`WIDE` writes a line of 200 characters; `TAB`, a line with tabs; `SET
[NO]name` changes a characteristic by SET TERMINAL's qualifier name, and
`SET WIDTH=n` or `SET PAGE=n` the size; `SHOW` lists the characteristics;
`WAIT n` sleeps, for typing ahead; `EXIT` or Ctrl/Z on an empty line
leaves. Its `main.go` has the details.

## ttconvert

`tools/ttconvert` turns a ttprobe.py script, the form probes were typed at
VMS in before Phase 178 (`testdata/tt143/ttprobe.py`), into a terminal
script, the form `govax probe` and `govax script` run
(`docs/planning/PHASE-178 - running probes.md`, Decision 6):

    go run ./tools/ttconvert [-o FILE] [-until ID] [-gap SECONDS] SCRIPT

Each ttprobe CASE becomes a CASE block; SEND becomes TYPE (text and a
Return), KEY (one key), or SEND; WAIT, WAITRE, SENDF, WAITOR, and SLEEP
their counterparts (`WAIT ... TIMEOUT`, `WAIT MATCH`, `<$1>`, a `WAIT
FIRST`, `SLEEP`). A case that NEEDS a key is left out, with a comment.
`-gap` is the SLEEP after each send, ttprobe's own `--gap` (0.05 seconds;
0 for none); `-until` stops before the case it names. The result is a
start: give it the LOGIN, SETUP, and RECOVER a probe needs, then `govax
script --check` it. The conversion is termscript's `ConvertTTProbe`, which
tt143's test uses too.

## testtimes

`tools/testtimes` reads the output of `go test -json` and lists the tests
that ran longer than a limit, slowest first. It checks the 30-second rule
of the PL/I program (`docs/planning/PHASE-119 - PLI support.md`, Decision
20): no single test or subtest should run longer than 30 seconds on the
development machine. Each PL/I phase's close-out runs it on the PL/I tests
and splits any test it lists. It is part of the govax module, so
`go test ./...` runs its tests.

    go test -json -count=1 ./internal/pli/... | go run ./tools/testtimes
    go run ./tools/testtimes [-limit 30s] [-top n] [-parents] [-fail] [file ...]

It reads the files named, one after another, or else standard input.

| Option | Meaning |
|---|---|
| `-limit d` | list tests that ran longer than `d`, a Go duration (`30s`, `1m`, `500ms`). Default `30s`; `-limit 0` lists every test that took any measurable time. |
| `-top n` | list at most the `n` slowest (default 0, all). |
| `-parents` | also judge tests that have subtests. Left out by default: a parent's time includes the time spent waiting for its subtests, which says nothing about any one piece of work. |
| `-fail` | exit with status 1 if any test is over the limit or never ended. |

Use `-count=1` so that Go runs the tests again instead of repeating a cached
run's times. A test that started and never ended (its package timed out, or
the test binary crashed) is listed separately, since its time is unknown,
and `-fail` counts it as over the limit. Exit status 2 means a bad option or
a file that couldn't be read.

For a close-out's check on the PL/I program's tests:

    (go test -json -count=1 ./internal/pli/... ./internal/plirtl/... ;
     go test -json -count=1 -run PLI ./internal/dclcmd ./internal/console ./cmd/govax) \
      > pli.json
    go run ./tools/testtimes -fail pli.json

The time is Go's own `Elapsed` figure for the test, which leaves out the
time a parallel test spent waiting to start. The `Time` stamps in the JSON
are when each line was printed, and Go can print a parallel test's result
well after the test ended, so the tool ignores them.

## look

`tools/look` runs a short session at govax's web terminal in a real
browser and leaves screenshots to look at, for the author's eyes or
Claude's (`docs/planning/PHASE-182 - web browser under test.md`; the
harness is `internal/browsertest`):

    go run ./tools/look [-out DIR] [-govax PATH] [-width W] [-height H] [-visible] [-keep] [SCRIPT | -script FILE]

It builds govax from the tree (or runs `-govax`'s), makes a fresh system
in a scratch directory (`HOME` there, so nothing of your own govax is
touched), gives SYSTEM a random password, and starts the system headless
with a web listener at a free loopback port. Then it starts the browser
(headless Chrome; Safari with `GOVAX_BROWSER=safari`), opens the page at
a window of `-width` by `-height` pixels (1024 by 768), and runs the
script. Each `SHOT name` leaves `NN-name.png`, the window, and
`NN-name.txt`, the emulator's screen as text in vtscreen's picture form;
`session.txt` has govax's log, the bytes the page received, and the
page's errors. With no `-out`, the files go to a new temporary directory,
named at the end.

A script has a statement a line; `#` begins a comment, and strings are in
double quotes with Go's escapes (`"\r"`, `"\""`):

| Statement | What it does |
|---|---|
| `LOGIN [user]` | Return, the username, the password; waits for DCL's prompt. SYSTEM unless named; another account's password is `GOVAX_LOOK_PASSWORD`'s |
| `TYPE "text"` | Types text, a key a character |
| `KEY name ...` | Presses named keys, as terminal scripts name them: `RETURN`, `PF1`, `KP7`, `UP`, `CTRL/Z` |
| `DCL "command"` | Types the command and Return, and waits for DCL's next `$ ` |
| `WAIT "text" [seconds]` | Waits until the text is on the screen (10 seconds) |
| `PAUSE ms` | Waits |
| `SIZE width height` | Resizes the window, and waits for the screen to follow |
| `SHOT name` | A screenshot and the screen's text |
| `CLICK "selector"` | Clicks the page's element a CSS selector finds: `"#keypad-button"` shows the on-screen keypad, `"#settings-button"` opens the settings, `"#fullscreen-button"` asks for full screen |
| `SCROLL lines` | Turns the wheel over the screen: the view `lines` back through the scrollback, or forward if negative |
| `LOGOUT` | Types LOGOUT and waits for the session's end |

With no script, the session is `LOGIN`, `SHOT login`, `DCL "SHOW
TERMINAL"`, `SHOT show-terminal`. For example:

    LOGIN
    SIZE 700 400
    DCL "SHOW TERMINAL"
    SHOT small
    TYPE "WRITE SYS$OUTPUT \"HELLO\""
    KEY RETURN
    WAIT "HELLO"
    SHOT typed
    LOGOUT

`-script FILE` runs a terminal script (`docs/SCRIPTING.md`) at the page
instead, by the built-in `web-govax` connection (TRANSPORT BROWSER): its
KEYs and TYPEs are key events, its EXPECTs and WAITs read what the page
received. Its capture is `FILE`'s name with `.capture` in the output
directory, beside a last screenshot, `NN-end.png`. LOGIN SYSTEM types
the password look gave SYSTEM; another account's is
`GOVAX_LOOK_PASSWORD`'s. With no host to ask whether govax is reading,
a SYNC waits for its text, as at VMS.

## dockertest

`tools/dockertest/run.sh` runs govax's tests on Linux (Debian), in a
Docker container, from a Mac or any host with Docker running. It catches
what a Mac hides: a case-sensitive host file system, and the timing of a
different kernel's pseudo-terminals.

    tools/dockertest/run.sh [-c] [-s] [-l FILE] [GO-TEST-ARGUMENT ...]

With no arguments it runs `go test -count=1 ./...`; any arguments after
the script's own options are go test's:

    tools/dockertest/run.sh -count=1 -run TestLexicalHostFiles ./internal/dclshell
    tools/dockertest/run.sh -l linux.log -count=1 -v ./...

`-l FILE` also writes go test's output to FILE, `-c` tests the committed
tree (`git archive HEAD`) instead of the working tree, and `-s` starts a
shell in the container, the source in place, to look around or run go
test by hand.

The script builds the image from `tools/dockertest/Dockerfile` (Go's
Debian image, node 22 for the web terminal's JavaScript tests, and a
user, `tester`; no browser, so the browser tests skip) and copies the
source into the container's own file system as a tar stream. It never
mounts the tree: a directory mounted from macOS keeps macOS's case-blind
file system. Only the files git knows of are sent, tracked files as they
stand in the working tree and untracked files that aren't ignored, so
nothing `.gitignore` keeps out of the repository leaves the machine's own
file system. The tests run as `tester`, not root, since root passes host
permission checks that some tests expect to be refused, and in UTC (no
`TZ`), which catches a test that counts on the host's time zone. There is no
`go.work` in the container: the sibling modules are the tagged releases
`go.mod` names, and `GOTOOLCHAIN=auto` fetches the toolchain `go.mod`
names. The module and build caches are Docker volumes
(`govax-dockertest-gomod`, `govax-dockertest-gobuild`), kept between
runs; `docker volume rm` them to start clean.
