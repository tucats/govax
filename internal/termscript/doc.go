// Package termscript scripts a terminal session: it types a script's keys
// at a session, waits for the output the script expects, and writes
// everything the session sends to a capture that a person can read
// (docs/planning/PHASE-165 - terminal scripts.md).
//
// It knows nothing of the console, of corevms, or of the machine: it
// imports only vtscreen and hostpty, both leaves, and, in a release
// build, embedzip, for its built-in library. cmd/govax (the --script
// option) and internal/multitest (Go tests) give it a session to drive,
// and HostTerminal is a host program on a pseudo-terminal (the script
// subcommand).
//
// # The key notation
//
// A script's strings and a capture's output are written in one notation
// (notation.go, the phase doc's Decision 4), so that output can be copied
// from a capture into a script:
//
//   - a printable ASCII character (space to "~") stands for itself,
//     except "<", which is written <LT>;
//   - any other byte is a name in angle brackets: the ASCII names of the
//     control characters (<NUL> ... <ESC> ... <US>), <DEL>, <CSI> and
//     <SS3> for the 8-bit bytes 0x9B and 0x8F, and <xHH> for any other
//     byte from 0x80 up.
//
// A script may also write a control character as <^Z> (Ctrl/Z) and the
// like, any byte as <xHH>, a space as <SP>, and <$1> to <$9> for the
// groups of the last WAIT MATCH. Names are case-blind. A capture always
// writes the ASCII names, in capitals.
//
// An escape sequence has no name of its own: it is <ESC> and the
// characters after it, such as <ESC>[24;1H, exactly as sent.
//
// # The capture
//
// A full-screen program's output has few line ends, so a capture
// (capture.go) makes its own line breaks and records which breaks are
// real. Each line starts with a tag and a space:
//
//	|  output that the session ended with CR LF (the CR LF isn't shown)
//	:  output that the capture broke, with nothing between this line
//	   and the next
//	#  a script event: a statement, a message, a failure, a screen
//
// The capture breaks a line before an escape sequence that moves the
// cursor or erases, after a lone <LF>, when a line reaches CaptureWidth
// characters of notation, and where a script event comes. A space at the
// very end of an output line is written <SP>, so that an editor that
// strips trailing blanks can't change the capture.
//
// With these rules a capture loses nothing: DecodeCapture gives back the
// exact bytes the session sent (the "#" lines are left out).
//
// # Scripts and the engine
//
// Parse (script.go) reads a script into Statements, each tied to a row of
// the statement table: its words, its arguments, its qualifiers, and the
// Session method that carries it out. A Session (session.go) drives a
// Terminal (terminal.go): before each statement it takes the output the
// Terminal holds that it hasn't seen (Pump), feeding it to a vtscreen
// screen, to the capture, and to an operator's terminal, and typing back
// any answer the screen gives. Script.Run calls the methods in turn; a Go
// test may call them itself. Every WAIT and EXPECT that isn't met is a
// Failure, with its line and a reason, in the capture and the Result.
//
// # A byte's way from the line to the capture
//
// The session's line keeps every byte it has been sent; a Terminal's
// Output returns them all, and Changed signals when there may be more.
// Pump takes the bytes it hasn't seen into raw, the session's own copy,
// and feeds them, one at a time, to the screen model, so that the
// answer to a question the program asks (a cursor position report, say)
// is typed back at once and noted right after the question. A copy goes
// to the operator's terminal (Options.Watch).
//
// The capture is written behind: flushTo writes raw into the
// CaptureWriter only up to the point where the next event goes, and an
// event (eventAt) flushes up to its own point first. That is how a WAIT
// is noted where it was met, after the output up to the end of its
// match, though more output may already have been taken. The
// CaptureWriter turns bytes into the notation and the tagged lines;
// while CAPTURE OFF holds, flushTo counts the bytes instead.
//
// # Waiting
//
// A WAIT loops: take the output, test, and if not met, wait on Changed,
// the timeout, or the run's Context (Ctrl/C). WAIT "text" and WAIT MATCH
// look only past the mark, the later of the last match's end and the
// point where keys were last typed, so old output can't meet a new wait.
// WAIT INPUT asks the Terminal's WaitingForInput: for a govax line,
// corevms.ScriptTerminal answers true when a read is armed, the line's
// output has drained, and the machine is idle, which is what makes a
// capture the same from run to run. Once a wait is met the output is
// taken again, so what drained in the meantime is on the screen and in
// the capture before the WAIT's note.
//
// # The Terminals
//
// corevms.ScriptTerminal drives a govax terminal line (the console under
// --script, a multitest user's line); HostTerminal (host.go), a host
// program on a pseudo-terminal; the tests here use a fake (fake_test.go).
// A Terminal that can't tell when the session waits for input answers
// false, and says so as an InputKnower, so WAIT INPUT fails at once and
// its scripts wait for text or WAIT QUIET. A Terminal that is a Resizer
// takes SET SIZE (a govax line's width and page, a pseudo-terminal's
// window), and the screen model is resized with it; one that isn't fails
// the statement. An Operator that is an Interactor can take the keyboard
// for INTERACT.
//
// # Adding a statement
//
// Write its Session method (session.go), starting it with begin so the
// output is taken and the statement noted; add a row to the statement
// table (script.go) with its words, arguments, qualifiers, and a run
// function calling the method; add it to TestKeywords and give it tests
// with the fake; and describe it in docs/SCRIPTING.md (its section 7,
// the language).
//
// # Loading: procedures, includes, and loops
//
// Some constructs shape a script before it runs rather than act while it
// runs (docs/planning/PHASE-176 - script language.md, Decision 2):
// INCLUDE, PROCEDURE and its calls, FOR, REPEAT, and IF. ParseWith
// (expand.go) carries them out as it loads the script, so Run still sees
// a flat list of Statements, the same kind a script without them gives,
// and everything is checked before anything boots.
//
// Pass 1, collect, reads the script and each included file once (an
// Includer finds them; HostIncluder, from the including file's
// directory, by default). It checks that every block is closed by its
// own END (checkBlocks), records each PROCEDURE's body unexpanded, and
// keeps the main script's other lines. Pass 2, expandLines, walks those
// lines: a FOR, REPEAT, or IF runs its body as many times as it says; a
// line whose first word names a procedure is a call, noted as a
// statement of its own and then followed by its body, expanded with the
// arguments bound to the parameters; any other line goes to parseLine.
// Before a line is read, subst puts each parameter's or FOR variable's
// value where <$name> stands, its quotes doubled inside a string;
// <$1> to <$9> stay for the run.
//
// A Statement keeps Line, the line of the main script (for a statement
// from a procedure, the outermost call's), and Label, how the capture and
// the failures name it: "40" in the main script, "40.3" for line 3 of the
// procedure called at line 40 (counted from the PROCEDURE line), "40.3.2"
// a level deeper. A syntax error found while loading names the file and
// line where the wrong text is, and says how the loading got there
// ("in procedure DCL, called from line 40 of probe.script", "included
// from line 1 of probe.script").
//
// A block word goes in blockWords, checkBlocks, matchEnd, and block; a
// word a later statement will need goes in reservedWords, so that no
// procedure can take it.
//
// # Cases
//
// A script may be made of cases (cases.go, Decision 6): CASE id "title"
// ... END CASE, with at most one SETUP ... END SETUP before the first. A
// CASE may come from a procedure or a FOR, so one procedure can make a
// family of cases (CASE V<$n>A), but a case can't hold another, and SETUP
// stands in the main script, outside every block. Unlike FOR or IF, the
// two stay in the expanded list: each is a statement for its first line
// and one for its END, which share a span saying where both are.
//
// Run's loop is the runner. It passes over SETUP where it stands and runs
// it just before the first case that runs, so it runs once, or not at all
// when no case is selected. A case not selected (Script.Select, from a
// Selection: ids and ranges, a first case, and the cases an earlier
// capture records as passed) is noted as skipped and passed over. In a
// case, a failure under SET FAILURE STOP ends the case: its END is noted
// with the outcome, the script's RECOVER block having run first (below),
// and if there is none, or it failed, afterFailure hands the keyboard to
// the operator or, with no one at one, ends the script. Under SET FAILURE CONTINUE the
// case goes on, and ends as failed. Outside a case, SETUP included, a
// failure follows SET FAILURE as it always has. The Result lists every
// case with its outcome, and the capture ends with their counts
// (CaseCounts).
//
// The capture notes a case as `# 12 CASE R01 "title"` and `# 20 END CASE
// R01 passed` (or failed, recovered), and one not selected as `# 12 CASE
// R01 "title" skipped`; PassedCases reads the END lines back for
// --rerun. Under SET TRACE CALLS, a statement whose label has a dot (one
// from a procedure) isn't noted, but its call, its failures, and the
// cases' lines are.
//
// # Run-time control flow
//
// The constructs that decide at the run what happens next (flow.go,
// Decisions 8 and 9) are laid out in the flat list too, so the list still
// shows every statement that can run, and the runner (run) jumps over
// what doesn't:
//
//   - A wait with ELSE (WAIT "$ " TIMEOUT 15 ELSE KEY CTRL/Z) is one
//     statement, noted with its whole line, followed by the ELSE's
//     statements: one statement, or a call and its procedure's. The
//     statement's orElse span says where they end. The runner sets
//     s.otherwise before the wait; a wait that isn't met (its timeout, or
//     the session's end) then calls unmet, which notes "not met at line
//     12: ..., so its ELSE runs" and returns errUnmet instead of
//     recording a failure. Only the WAIT rows take ELSE (stmtDef.orElse).
//   - WAIT FIRST is a block: its statement (with a choice, its arms),
//     each WHEN's statement followed by its arm's statements, and END
//     WAIT. WaitFirst finds the text that begins first after the mark;
//     the runner runs that arm, its WHEN noted, and goes on after END
//     WAIT. WHEN TIMEOUT runs when none is seen, as an ELSE would.
//   - RECOVER, like SETUP, stands in the main script before the first
//     case and is passed over where it stands. When a failure ends a case,
//     runCase runs it before the case's END is noted: if it works, the
//     case is recovered; any failure in it ends it, whatever SET FAILURE
//     says, and the keyboard is next.
//   - WATCH "text" FAIL|STOP adds a watch to the session. The output is
//     looked at for the watches' texts in every wait's loop, in SLEEP, and
//     after each statement (checkWatches); a text seen is a failure of
//     the WATCH, noted where the text ended, and the runner acts on it
//     (s.tripped): FAIL ends the case at once, or follows SET FAILURE
//     outside one; STOP ends the script, the keyboard handed over first.
//     What comes while the operator has the keyboard isn't watched. A
//     connection's WATCH lines (Connection.Watches) are watches the
//     session keeps from CONNECT's end to DISCONNECT's start
//     (s.connWatches): dropWatches, where a script's watches are
//     dropped, leaves them.
//   - WAIT MATCH "re" INTO name keeps the match in s.vars. The expander
//     knows the names INTO has given so far (runVars), so subst leaves
//     <$name> and <$name.n> for the run and refuses a name never set;
//     the notation reads them (values, in notation.go).
//
// The runner's mode says what a failure ends: at the top, SET FAILURE
// decides; in a case, it ends the case under SET FAILURE STOP; in
// RECOVER, it always ends the recovery.
//
// # One script for govax and for VMS
//
// SYNC "text" (Decision 7) says a step's output is complete and the
// session is at its prompt. A Terminal that knows when the session waits
// for input (an InputKnower answering true, or any Terminal that isn't
// one: govax's) makes it WAIT INPUT, the text not looked for, and moves
// the mark to the end of the output; one that can't know (HostTerminal)
// makes it WAIT "text". SYNC QUIET n is WAIT INPUT or WAIT QUIET n. So a
// script written against VMS runs on govax and makes a repeatable
// capture there; the capture, which an oracle compares byte for byte, is
// the check of the text.
//
// TYPE FILE "path" (typefile.go, Decision 11) is read when loading (a
// LoadOptions.ReadFile, HostFile by default, from the main script's
// directory), each line checked against the screen's width less two (as
// SET SIZE statements before it leave it), and laid out as its own
// statement and a TYPE for each line, labelled "12.n". On a Terminal that
// knows, the statement and each line wait for the session to read first,
// for the same reason SYNC does.
//
// # The lint
//
// ParseWith also looks over what it has loaded (lint.go, Decision 13),
// for `govax script --check`: a wait whose text the echo of the keys
// typed since the last wait holds, a line TYPE types too wide for the
// screen (as SET SIZE leaves it), and a procedure the main script defines
// and never calls. Script.Warnings has what it found, each with its
// label; Script.Procedures lists what the script can call, with the first
// line of the comment above each PROCEDURE line. A warning doesn't stop a
// run. To add a check, add a case to lint's walk over the expanded list
// and a line to TestLint.
//
// # The built-in library
//
// library/*.inc (library.go, Decisions 5 and 10) are procedures for the
// steps nearly every script takes, shipped in govax: dcl.inc's DCL,
// DCL_STATUS, DCL_FILE, and DCL_INTERRUPT; edt.inc's EDT_LINE,
// EDT_CHANGE, and EDT_KEYS; utility.inc's UTILITY. Each synchronizes
// with SYNC, so one script runs on govax and on VMS. An INCLUDE looks
// for its file with the Includer first and in the library after it
// (readInclude), so a copy of a library file beside a script is the one
// it reads; a file from the library is named "library:dcl.inc", and an
// INCLUDE in one looks only in the library. The files are embedded by
// the repository's rule (embed_files.go, embed_zip.go, and an entry in
// embedzip/gen's targets), and `govax script --check --library` lists
// them or writes one out. Each procedure's comment says what it is for,
// what it waits for and why, and gives an example: the first line,
// which --procedures shows, starts with the procedure's name.
// TestLibraryProcedures holds the files to that.
//
// The library also holds the built-in connections, library/*.connection
// (below): LibraryConnections lists them and LibraryConnection reads one.
//
// # Connections
//
// A connection (connection.go, docs/planning/PHASE-177 - connections.md,
// Decisions 1 to 4) says how a run reaches a VMS and leaves it: a file,
// NAME.connection, holding one CONNECTION block (its TRANSPORT, TARGET,
// LOGINS, ACCOUNTs, FORBID KEYs, LOGGED IN, and CONNECT and DISCONNECT
// blocks) and, outside it, procedures and INCLUDEs. ParseWith loads it
// with the script when LoadOptions.Connection gives one: the file first
// (loadConnection: its procedures defined, its block read), then
// CONNECT's lines expanded into a list of their own, then the script,
// then DISCONNECT's (expandConnection). Their statements' labels name the
// file ("simh.connection:12"), set from srcLine.conn, and their Source is
// the file, which a Failure carries as File. The connection's TARGET is
// the run's when LoadOptions.Target is "". checkForbidden refuses a
// script statement that types a forbidden key; Session.feed refuses one
// whose keys came from a match, unless the statement is the connection's.
//
// Script.Run runs CONNECT (Session.connect), then the script, then
// DISCONNECT (Session.disconnect), each list through a runner of its own
// in the RECOVER mode, so any failure ends it. A failed CONNECT means the
// script's statements don't run; DISCONNECT runs however the script
// ended, unless the session has ended or the operator stopped the run,
// every watch dropped first, the connection's too. A connection's WATCH
// ... HALTED (Phase 201) says the target no longer runs: where it trips
// (the runner's step) it sets Session.halted, and from then on nothing
// is typed at the target. The CLEANUP, a probe's steps after its scripts,
// and the scripts and probes after it are skipped, each noted in the
// capture, and Session.disconnect runs the connection's HALTED block
// (Connection.Halted) in DISCONNECT's place. The transport is the caller's:
// cmd/govax starts a TRANSPORT COMMAND's program as a HostTerminal, and
// boots govax for TRANSPORT GOVAX. TRANSPORT BROWSER (Phase 184) is govax's
// web terminal in a real browser, which only the test harness drives
// (internal/browsertest's Terminal, by multitest's browser tests and
// tools/look -script); cmd/govax refuses it. Its page answers the host's
// requests itself, so its Terminal is a SelfAnswerer: Pump notes the
// model's answers in the capture but doesn't Feed them.
//
// # Logging in and out, and the ends of a run
//
// LOGIN and LOGOUT (login.go, the phase doc's subtask 6) are expanded
// when the script loads: each is its own statement, followed by calls of
// the login dialogs, LOGIN_DIALOG and LOGOUT_DIALOG, in a synthetic
// frame (labels N.1 and N.2), each call followed by a statement that
// records who is logged in. The dialogs are the library's vms.inc
// unless the connection or the script defines both. The account the
// session starts logged in as (Script.loggedIn) comes from the
// connection's LOGGED IN and ACCOUNT lines, or, at govax's console, from
// LoadOptions.Console. At run time a LOGIN of the account already
// logged in jumps past its dialogs (Session.jump), and a LOGIN of
// another logs out first. A connection that logs in itself takes LOGIN
// of its account only, and its LOGOUT is LOGOUT typed and the session's
// end waited for.
//
// TYPE PASSWORD types an account's password from Options.Passwords
// (internal/credential's Store, whose passwords the operator gave when
// the run started: Script.Passwords lists the accounts), the keys fed
// as a secret, never copied into the capture or a Failure. Only a login
// dialog may type one: the statement stands in the library's vms.inc
// or in the connection file. FAIL ends a case with a reason of the
// script's own.
//
// REQUIRES (ends.go, subtask 7) states what the script needs (LOGINS n,
// TARGET VMS or GOVAX); an unmet one is a RequirementError when the
// script loads. CLEANUP is one block at the top level that runs when
// the script's statements end, however they ended (Session.end), before
// DISCONNECT, unless CONNECT failed, the session ended, or the operator
// stopped the run twice (Options.Abort: the first stop cancels the run's
// context, and CLEANUP and DISCONNECT still run under Abort).
//
// Probes (probe.go, proberun.go, receive.go, docs/planning/PHASE-178 -
// running probes.md) are a script's run with files moved to VMS and
// back. A probe is a directory with NAME.probe, one PROBE block (its
// SCRIPTs, SENDs, FETCHes, CAPTURE, and ACCOUNT); LoadProbe loads it
// with its scripts and the run's connection, refusing a probe whose
// files the connection's EXCHANGE can't carry (none, or a BINARY file
// through a typed one). The probe's own steps are four lists of
// statements, expanded from calls of the library's probe.inc as the
// LOGIN dialogs are, labelled with the probe file's name and numbered
// on from one another: mount (EXCHANGE_MOUNT), in (PROBE_DIRECTORY, or
// TYPED_DIRECTORY and a TYPED_SEND for each file, which types it by
// TYPE FILE into CREATE), out (PROBE_DONE, or a RECEIVE FILE for each
// fetch and TYPED_DONE), and dismount (EXCHANGE_DISMOUNT). RECEIVE FILE
// (receive.go) types a file at VMS between marker lines, the terminal
// set so the driver leaves its records whole, and writes what came
// between them to a host file; like TYPE PASSWORD it stands only in the
// library and a probe's steps. ProbeRun runs one or several probes in
// one session: CONNECT, each probe's mount, in, scripts, out, and
// dismount (a run with Shared mounts before the first and dismounts
// after the last), then DISCONNECT, out and dismount running however
// the scripts ended; Begin is called before each probe, for its own
// capture and Result. The container itself, built before the run and
// emptied after the transport has ended, is internal/exchange's, which
// cmd/govax and multitest call.
//
// Records (record.go): ReadRecord and ParseRecord give a probe's record,
// a capture or a log of the retired ttprobe.py driver (its "#### CASE"
// and "#### SEND" marker lines), as a Record: its cases in order, each
// with the bytes after each statement or SEND that typed keys, a case
// run twice its last run. Oracles compare VMS's record with govax's
// through it. ConvertTTProbe (ttconvert.go, tools/ttconvert) turns a
// ttprobe script into the script language: each CASE a CASE block, SEND
// a TYPE, KEY, or SEND, WAIT a WAIT, WAITRE a WAIT MATCH, WAITOR a WAIT
// FIRST, with ttprobe's pace kept (SET KEYDELAY 50 and a SLEEP after
// each send).
//
// To add a line a CONNECTION may hold, add a case to readConnection's
// switch and to connectionWords, a field to Connection, and a line to
// TestConnectionErrors.
//
// To add a library procedure, write it in the file of its kind, with
// its comment, ending its step with SYNC (or SYNC QUIET) so that it
// works on both kinds of Terminal; give it a test that runs it on the
// fake Terminal as a knowing one and as a blind one, as
// TestLibraryDCLKnowing and TestLibraryDCLBlind do; and add it to
// SCRIPTING.md's section 8. A new file goes in library/ (the embed
// pattern takes it) and in TestLibraryFiles's list.
package termscript
