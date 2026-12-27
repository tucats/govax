// Package termscript runs terminal scripts. A terminal script types at a
// terminal session as a person does, waits for the output that it expects, and
// records everything that the session displays in a file, the capture.
//
// govax must behave as VMS does, so its developers need to compare the two.
// They run one script at a real VMS system (usually a VAX simulated by SIMH)
// and at govax, and compare the captures. A test that replays a recording from
// VMS in this way is called an oracle, and a script that is written to discover
// how VMS behaves is called a probe. Scripts are also useful for ordinary
// automated tests. This one types a DCL command and checks its output:
//
//	TYPE "SHOW DEFAULT"
//	SYNC "$ "
//	EXPECT "[SMITH]"
//
// docs/SCRIPTING.md is the manual of the language, and a new maintainer should
// read its tutorial first. This documentation describes the implementation.
//
// The package knows nothing of the console, the machine, or VMS services. It
// imports only leaf packages: internal/vtscreen (a model of a VT100 screen),
// internal/hostpty (host pseudo-terminals), internal/hostpath, and, in a
// release build, internal/embedzip. Its main callers are cmd/govax (the option
// --script and the subcommands "govax script" and "govax probe") and the tests
// in internal/multitest.
//
// # Organization
//
// A script passes through two stages:
//
//  1. Loading. [ParseWith] reads the text and produces a [Script], which is a
//     flat list of statements. Every error that can be found without a
//     session is found here, before anything starts.
//  2. Running. [Script.Run] carries out the list on a [Session], which drives a
//     [Terminal].
//
// The files, by subject:
//
//   - script.go, expand.go, include.go, typefile.go, lint.go: loading. script.go
//     holds the table of statements.
//   - session.go, cases.go, flow.go, ends.go: running.
//   - terminal.go, host.go: the interface to a session, and a host program as
//     one.
//   - notation.go, capture.go, compare.go, record.go: the text form of keys and
//     output, and the captures.
//   - edtkeys.go: the names that EDT, the VMS editor, has for keypad keys.
//   - library.go and the directory library: the procedures and connections that
//     are built in.
//   - connection.go, login.go: how a run reaches a system and logs in.
//   - probe.go, proberun.go, receive.go, reels.go: probes, and the files that
//     they exchange with VMS.
//   - reelload.go, diskload.go: tapes and disks that a script loads in a drive.
//   - ttconvert.go: converts scripts of ttprobe, an older format
//     (tools/ttconvert).
//
// # Notation
//
// The strings of a script and the output in a capture have the same notation,
// so that text can be copied from a capture into a script. A printable ASCII
// character represents itself, except "<", which is written <LT>. Any other
// byte is a name in angle brackets: <ESC>, <CR>, <DEL>, or <x9C> for a byte
// without a name. An escape sequence has no special form. It is written as it
// was sent, for example <ESC>[24;1H. A script can also write <^Z> for Ctrl/Z.
//
// # The capture
//
// The output of a program that fills the screen has few line ends. A capture
// therefore adds line breaks, and the first character of each line records
// what kind of line it is:
//
//	|  output that the session ended with CR LF
//	:  output that the capture broke, which continues on the next line
//	#  an event: a statement, a failure, or a picture of the screen
//
// The capture breaks a line before a sequence that moves the cursor or erases,
// after a lone line feed, at CaptureWidth characters, and before an event. No
// information is lost: [DecodeCapture] returns the exact bytes that the session
// sent.
//
// # Following the output
//
// A Terminal keeps all the output of its session. Before each statement, and
// repeatedly during a wait, [Session.Pump] takes the bytes that it has not yet
// seen and does three things with them:
//
//   - It writes them to a vtscreen.Screen, so that EXPECT SCREEN and similar
//     statements know what the user would see.
//   - It copies them to the terminal of the operator, if one is watching.
//   - It types the reply if the program asked the terminal a question, such as
//     the position of the cursor. If the Terminal is a [SelfAnswerer], as a
//     real browser is, the reply is only noted.
//
// The capture is written later than the output arrives. An event first writes
// the output up to the place where the event belongs. A wait is therefore
// recorded just after the text that satisfied it, even if more output had
// already arrived. Preserve this order when you add an event, because oracles
// compare captures.
//
// # Waiting
//
// A wait for text looks only at output after the mark. The mark is the end of
// the last match, or the point at which keys were last typed, whichever is
// later. Old output thus cannot satisfy a new wait.
//
// WAIT INPUT is different: it waits until the session is ready for a key. Only
// some Terminals can tell. For a session of govax, corevms.ScriptTerminal
// reports that a read is waiting, that all output has been sent, and that the
// machine is idle. A capture of govax is therefore the same in every run. A
// host program gives no such information, so [HostTerminal] implements
// [InputKnower] to report that it does not know, and WAIT INPUT fails at once.
//
// SYNC "text" lets one script serve both. It marks the end of a step. On a
// Terminal that knows, it is WAIT INPUT, and on another it is WAIT "text". Use
// it instead of WAIT in any script that is to run on both govax and VMS.
//
// # Loading a script
//
// Loading expands INCLUDE, PROCEDURE and its calls, FOR, REPEAT, IF, LOGIN, and
// LOGOUT into plain statements. The first pass (collect) reads all the files,
// checks that each block is closed, and records the procedures. The second pass
// (expandLines) repeats the body of a loop, replaces a call by the body of its
// procedure, and substitutes values for <$name>.
//
// Each statement keeps a label that names its origin in captures and messages:
//
//	40                  line 40 of the script
//	40.3                line 3 of the procedure that line 40 calls
//	simh.connection:12  line 12 of a connection file
//
// Lint then looks for likely mistakes, such as a wait that the echo of the
// typed keys would satisfy. Its warnings do not prevent a run.
//
// # Running a script
//
// Statements that decide something during the run stay in the list, and the
// runner jumps over those that do not apply. A span records where each block
// begins and ends. These are the constructs:
//
//   - CASE groups statements into a named test. A failure ends only its case,
//     and the [Result] lists the outcome of each one.
//   - SETUP runs once, before the first case that runs. RECOVER runs after a
//     failed case, to bring the session back to a known state.
//   - WAIT with ELSE, and WAIT FIRST with its WHEN arms, choose what to do by
//     what the session displays.
//   - WATCH looks for a text during the whole run, such as the message of a
//     system crash. Its appearance is a failure.
//   - CLEANUP runs when the script ends, for any reason.
//
// SET FAILURE decides whether a failure stops the script or lets it continue.
// The mode of the runner changes this for a case and for RECOVER. When a
// script stops and an operator is present, the operator receives the keyboard.
//
// # Connections
//
// A connection describes how a run reaches a system and leaves it, so that a
// script need not contain anything specific to one system. It is a file,
// NAME.connection. Its TRANSPORT is one of these:
//
//   - GOVAX: govax itself.
//   - COMMAND: a host program, such as a simulator or a telnet client.
//   - BROWSER: the web terminal in a real browser. Only tests and tools/look
//     support it (internal/browsertest).
//
// Its CONNECT block runs before the script. Its DISCONNECT block runs afterward
// however the script ended, unless the session is gone. If the text of a WATCH
// HALTED appears, the target no longer runs, and nothing more is typed at it.
// The HALTED block then runs in place of DISCONNECT. FORBID KEY names keys that
// a script must never type, such as the one that interrupts a simulator.
//
// LOGIN and LOGOUT expand to calls of LOGIN_DIALOG and LOGOUT_DIALOG, two
// procedures in library/vms.inc that a connection can replace. The statement
// TYPE PASSWORD types a password that Options.Passwords supplies
// (internal/credential). Only a login dialog may contain it. A password must
// never appear in a capture, a message, or a [Failure].
//
// # Probes
//
// A probe is a directory with a file NAME.probe, which lists the scripts to
// run, the files to send to VMS and to fetch from it, and any tapes and disks.
// [LoadProbe] loads it, and [ProbeRun] runs one or more in a single session.
// The steps around the scripts come from library/probe.inc: mount the volume of
// files, copy them in, run the scripts, copy the results out, and dismount.
//
// The EXCHANGE line of the connection chooses how files travel. A CONTAINER is
// a disk volume in a host file that both systems can use (internal/exchange).
// TYPED sends a text file as typed lines and fetches one by displaying it
// between markers (receive.go). It needs nothing but the terminal, but cannot
// carry binary files.
//
// A tape or a disk goes through the TAPE_LOAD and DISK_LOAD procedures of the
// connection, because each system loads a drive in its own way. At govax they
// use ATTACH REEL and ATTACH DISK, which a Terminal supports by implementing
// [ReelLoader] and [DiskLoader].
//
// [ReadRecord] reads the capture of a probe as a [Record], its cases with the
// output of each step. Oracles use it to compare the results of VMS with those
// of govax.
//
// # Common changes
//
// To add a statement:
//
//  1. Write a method of Session that carries it out. Call begin first, which
//     takes the output and records the statement.
//  2. Add a row to the table statements in script.go, with its words,
//     arguments, qualifiers, and method.
//  3. Add it to TestKeywords, and test it with the substitute Terminal of
//     fake_test.go.
//  4. Describe it in section 7 of docs/SCRIPTING.md.
//
// To add a word that begins a block, add it to blockWords, checkBlocks,
// matchEnd, and block in expand.go.
//
// To add a line to connection files, add a case to readConnection, the word to
// connectionWords, a field to [Connection], and a case to TestConnectionErrors.
//
// To add a procedure to the library:
//
//  1. Write it in the file of library for its subject. The first line of its
//     comment starts with its name, and is what "--check --procedures"
//     displays (TestLibraryProcedures).
//  2. End each step with SYNC, so that it works on both kinds of Terminal. Test
//     it on both, as TestLibraryDCLKnowing and TestLibraryDCLBlind do.
//  3. Describe it in section 8 of docs/SCRIPTING.md. Add a new file to
//     TestLibraryFiles.
//
// # Testing and further reading
//
// The tests here use a substitute Terminal and need no system. In
// internal/multitest, TestScriptCorpus runs the scripts of testdata/scripts at
// a whole govax, and TestScriptTutorial runs those of the tutorial.
// TestExit175Oracle is a good model of an oracle that runs a probe.
//
// The designs are in docs/planning: PHASE-165 - terminal scripts.md,
// PHASE-176 - script language.md, PHASE-177 - connections.md, and
// PHASE-178 - running probes.md.
package termscript
