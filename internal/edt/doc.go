// Package edt is VMS's EDT editor, which DCL's EDIT/EDT runs in place of
// SYS$SYSTEM:EDT.EXE (docs/planning/PHASE-166 - EDT plan and core.md and
// the phases after it, 167 to 172).
//
// EDT edits text in buffers. A session starts with MAIN, which holds the
// input file's lines, and PASTE; naming another buffer makes it. EDT has
// three ways of taking commands, which share the buffers and one search
// state:
//
//   - line mode, the one it starts in: a "*" prompt, and commands with
//     ranges (TYPE 6 THRU 8, DELETE "afternoon", SUBSTITUTE/a/b/ WHOLE);
//   - nokeypad mode, a screen with terse commands typed at its foot
//     (CUT2PAR=EXTRA, 3(V D+EL)), and hardcopy change mode, the same
//     commands at a C* prompt for a terminal that isn't a screen;
//   - keypad mode, the same screen driven by the VT100's keypad, each key
//     a stored string of nokeypad commands.
//
// The package is plain Go, knowing nothing of the machine, DCL, or RMS. Its
// caller (internal/dclcmd/edt.go) gives it a Terminal, which reads the
// user's lines and writes EDT's output, and the options the command was
// given, and runs it with Run. What it shows is VMS 7.1's EDT V3.12 as the
// phases' probes (testdata/edt166 and on) recorded it, and the OpenVMS EDT
// Reference Manual where no probe has looked; it is never written from
// EDT's code or help text.
//
// # The terminal
//
// A Terminal reads a line after a prompt (ReadLine) and writes EDT's
// output as it is (Write), line mode's CRs and escape sequences included
// (output.go has its rules). At a terminal that can, it reads a key at a
// time (KeyReader), and writes the screen unformatted (RawWriter). At a terminal the
// prompt is written and the line typed is read; in a command procedure
// the line is the procedure's next one, and no prompt is written. A read
// can end five ways (InputKind): a line; the input's end (Ctrl/Z at a
// terminal); cancelled by Ctrl/C, or resumed by DCL's CONTINUE after a
// Ctrl/Y, either of which EDT takes as an empty line (the phase doc's
// Decision 18), saying "CTRL/C ignored" after a Ctrl/C; or stopped, by
// Ctrl/Y and then any other way out of DCL's Ctrl/Y level, or by the
// terminal hanging up, which ends EDT at once, writing nothing.
// Options.Terminal is the kind of terminal EDT starts at: a VT100, a
// VT52, or a hardcopy terminal, where CHANGE is hardcopy change mode.
//
// # This phase
//
// Phase 166's subtask 2 gives the package its frame: the Terminal, the
// options, and a line-mode loop that knows QUIT alone. Subtask 3 gives it
// the buffer model, package internal/edt/buffer: buffers, their lines and
// EDT line numbers, and the operations every mode shares. Subtask 4 gives
// it its files (files.go): a FileSystem the caller gives it, which reads
// the input when the session starts and makes the file EXIT writes, and
// what EDT says of each. Subtask 5 gives line mode its frame (line.go):
// the parser, the range specifier as far as the probe went, TYPE and the
// implied TYPE, INSERT, EXIT, QUIT, and SET and SHOW SUMMARY, with
// VMS's bytes at a terminal (output.go). Subtask 6 holds it to the
// probe: internal/multitest's TestEDT166Oracle types the probe's keys at
// govax and compares what EDT shows with what VMS's did, case by case;
// this package's tests hold line mode's bytes to the probe's exactly.
// Phase 167 gives line mode the rest of its commands, a file each:
// ranges.go has the range specifier in every form, a range being a list
// of lines every command shares, and line.go the command line, its null
// command, and its tables of least letters; buffers.go has =name and
// BUFFER name, FIND, CLEAR, and SHOW BUFFER; copy.go COPY, MOVE, DELETE,
// REPLACE, RESEQUENCE, and /QUERY's questions; search.go SET SEARCH's
// matchings, the search state, SUBSTITUTE, and SUBSTITUTE NEXT;
// filecmds.go WRITE, INCLUDE, and PRINT; fill.go FILL and TAB ADJUST;
// settings.go every SET and SHOW word, held in one Settings value;
// help.go HELP, over the help library SET HELP names; keys.go DEFINE KEY and SHOW KEY; output.go the display,
// with Appendix A's symbols for control and 8-bit codes.
// internal/multitest's TestEDT167Oracle holds line mode to
// testdata/edt167's captures.
//
// Phase 168 gives the nokeypad commands, an engine with no screen, and
// hardcopy change mode, a loop over it at a C* prompt:
//
//   - nokeypad.go reads a command line one command at a time, each run
//     before the next is read: counts and signs, verbs and entities,
//     strings, repeat groups, I's text, S's delimiters, ^c, and the
//     read buffer that a "^" at a line's end takes a byte from;
//   - cursor.go is the cursor, a line and a column, and the entities'
//     motions as a table (each row a forward and a backward motion, and
//     whether it follows the direction and the sign);
//   - nkrun.go runs a command: moves, the verbs by table (nkVerbTable),
//     case changes as the cursor passes (DUPC), string searches from a
//     column, and the cursor's column across line mode;
//   - verbs.go is the verbs that change text (D, R, I, ^c, ASC, DATE, the
//     case changes) and the delete buffers, splitting and joining lines
//     at a column, numbered by the buffer model's rules; select.go the
//     select range, CUT, APPEND, PASTE, KS, S, and SN; tabs.go TAB, TC,
//     TD, TI, TADJ, and FILL;
//   - change.go is line mode's CHANGE and hardcopy change mode's loop,
//     with EX, QUIT, EXT, and the verbs that reach past the engine (BELL,
//     DEFK, HELP); output.go's cursorText shows the line with the
//     cursor's character in brackets.
//
// This package's TestProbeSessions replays testdata/edt168's captures
// through Run, byte for byte, and internal/multitest's TestEDT168Oracle
// holds the whole system to them.
//
// Phase 169 gives nokeypad mode its screen, which CHANGE starts at a
// VT100 under SET NOKEYPAD (keypad mode, the default, is below):
//
//   - screen.go is the screen manager: the window over the buffer's
//     screen rows (its top a buffer.Mark), the rules that move it after
//     each command line (and after each command while TOP holds it), the
//     frame with the command and message rows, and drawing by the rows
//     that differ, written unformatted where the Terminal is a RawWriter;
//     screenrows.go lays a line out as the screen shows it, truncated
//     with the diamond or wrapped;
//   - screenmode.go is the loop: the command line read a key at a time
//     from a KeyReader and echoed on the command row, the arrows, the
//     insert state of I and R, EXT's output and "Press return to
//     continue", Ctrl/C and Ctrl/Y, and the ways out (EX, QUIT, EXT
//     EXIT). Line mode's output during a command line is kept by write
//     and shown as the message row or a page of output.
//
// internal/multitest's TestEDT169Oracle holds the screens to
// testdata/edt169's pictures; screenmode_test.go takes the probe's cases
// through Run.
//
// Phase 170 gives the screen keypad mode, CHANGE's at a VT100 under SET
// KEYPAD, the default; SET KEYPAD and NOKEYPAD switch between the two
// loops at once (screenMode):
//
//   - keys.go is the key table: every preset definition, by the names
//     DEFINE KEY uses (keypad keys by number, GOLD forms, CONTROL keys,
//     DELETE), a definition being a nokeypad command string; keypad.go
//     decodes a VT100's bytes into those names;
//   - keypadmode.go is the loop: a key read, its definition run through
//     the engine as a nokeypad command line is, typed text put in with
//     SET WRAP's break, GOLD and its counts on the message row, a
//     definition with no period waiting for the next key's, RESET;
//   - prompts.go asks a definition's ?'text' prompts (FIND's "Search
//     for:", COMMAND's "Command:") on the command row before it runs;
//   - defk.go is Ctrl/K's dialogue (DEFK on the screen), and
//     keypadhelp.go HELP's keypad diagram and pages, read from the help
//     library (EDTHELP.HLB's KEYPAD topic), their text govax's own
//     words.
//
// internal/multitest's TestEDT170Oracle holds the screens to
// testdata/edt170's pictures; keypadmode_test.go and keys_test.go test
// the parts.
//
// Phase 171 gives EDT what it reads besides the terminal and the input:
//
//   - startup.go finds and runs the startup file (/COMMAND, EDTSYS, then
//     EDTINI), its lines read as commands through a lineSource that
//     stands in for the terminal; SET COMMAND transfers to another file,
//     and SET VERIFY writes each line as it is read (on the screen, on
//     the command row);
//   - macro.go is DEFINE MACRO and running a macro, a lineSource over
//     its buffer, read through the buffer's current line, 64 deep at
//     most;
//   - journal.go writes the journal, VMS's form: a record for each line
//     line mode reads, and for each key the screen reads; recover.go
//     replays one for /RECOVER, after the startup file;
//   - help.go is line mode's HELP over the library that the FileSystem
//     opens (a HelpReader), in EDT's layout, and keypadhelp.go reads the
//     keypad's diagram and pages from the same library.
//
// internal/multitest's TestEDT171Oracle holds the four probe parts of
// testdata/edt171 to VMS (HELP by its layout, its text govax's own),
// and TestEDTJournal and TestEDTRecover lose a session and recover it.
//
// # Files
//
// The FileSystem is RMS's, in internal/dclcmd/edtfiles.go and
// internal/rms/edtfile.go. A session starts by reading its input into
// MAIN and showing the first line, or "Input file does not exist" and
// [EOB] (with /NOCREATE, ending there). EXIT writes MAIN to the file it
// names, or /OUTPUT's, or a new version of the input, what the name
// leaves out taken from the input's, and shows the file's full name and
// its count of lines; a file it can't make or write leaves EDT running.
package edt
