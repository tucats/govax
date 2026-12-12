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
// (output.go has its rules). At a terminal the
// prompt is written and the line typed is read; in a command procedure
// the line is the procedure's next one, and no prompt is written. A read
// can end five ways (InputKind): a line; the input's end (Ctrl/Z at a
// terminal); cancelled by Ctrl/C, or resumed by DCL's CONTINUE after a
// Ctrl/Y, either of which EDT takes as an empty line (the phase doc's
// Decision 18), saying "CTRL/C ignored" after a Ctrl/C; or stopped, by
// Ctrl/Y and then any other way out of DCL's Ctrl/Y level, or by the
// terminal hanging up, which ends EDT at once, writing nothing.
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
// settings.go every SET and SHOW word, held in one Settings value, and
// HELP's message; keys.go DEFINE KEY and SHOW KEY; output.go the display,
// with Appendix A's symbols for control and 8-bit codes. CHANGE, which
// starts the screen modes, is Phase 169's. internal/multitest's
// TestEDT167Oracle holds line mode to testdata/edt167's captures.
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
