// Package edt implements EDT, the text editor that the DCL command EDIT/EDT
// runs. It reproduces EDT V3.12, the version in VMS 7.1, as a Go package that
// replaces the image SYS$SYSTEM:EDT.EXE.
//
// The package knows nothing of the emulated machine, DCL, or RMS, the VMS
// record and file services. Its caller, internal/dclcmd, supplies a [Terminal]
// and a [FileSystem] and calls [Run], which returns a VMS status when the
// session ends. Within govax, the package imports only its buffer model
// (internal/edt/buffer) and internal/help, which reads help libraries.
//
// # The editor
//
// EDT edits text in buffers. The buffer MAIN receives the lines of the input
// file, PASTE holds text that was cut, and a command creates any other by
// naming it. EDT accepts commands in three ways. All of them work on the same
// buffers, settings, and search string:
//
//   - Line mode is where a session starts. It prints a "*" prompt and accepts
//     commands that apply to a range of lines, such as TYPE 6 THRU 8, DELETE
//     "afternoon", and SUBSTITUTE/a/b/ WHOLE. EXIT writes the file, and QUIT
//     does not.
//   - Nokeypad mode fills the screen with the text. The user types terse
//     commands at the bottom, such as D+W, which deletes a word, or 3L, which
//     moves down three lines.
//   - Keypad mode displays the same screen. Letters insert themselves, and the
//     keys of the numeric keypad of a VT100 are the commands. This is the mode
//     that most users of EDT know. The key PF1, called GOLD, gives the next
//     key a second meaning.
//
// The line-mode command CHANGE enters keypad mode, or nokeypad mode after SET
// NOKEYPAD. On a hardcopy terminal, which prints on paper, CHANGE instead
// accepts nokeypad commands at a "C*" prompt. CHANGE on a VT52 is not
// supported.
//
// One fact explains much of the code: a keypad key is only a stored string of
// nokeypad commands. The key 1, for example, is defined as "W." and moves by a
// word. There is therefore a single engine for all of change mode, and
// DEFINE KEY lets a user change any key.
//
// # The course of a session
//
// Run does the following:
//
//  1. It opens the input file. Lines are read only as commands need them.
//  2. It opens the journal, a file that records what the user types. EXIT and
//     QUIT delete the journal, and a lost session leaves it behind. With
//     /RECOVER, Run opens an existing journal instead.
//  3. It runs the startup file. This is the file that /COMMAND names, or
//     SYS$LIBRARY:EDTSYS.EDT, or EDTINI.EDT in the default directory. It runs
//     only the first one that exists. The logical names EDTSYS and EDTINI can
//     specify other files.
//  4. With /RECOVER, it replays the keys of the journal.
//  5. It displays the first line of the text and reads commands until one ends
//     the session.
//
// # The terminal and the files
//
// The caller implements small interfaces. The required ones are Terminal,
// which reads a line and writes text, and FileSystem, which opens and writes
// files. A terminal or a file system that can do more also implements some of
// these, and the package tests for each one:
//
//   - [KeyReader] reads one key at a time, which the screen needs.
//   - [RawWriter] writes the screen without formatting by the terminal driver.
//   - [Interrupter] reports that Ctrl/C was typed during a long command.
//   - [HelpReader] and [HelpLocator] find and read a help library.
//   - [Journaler] creates a journal, and [Recoverer] reads one back.
//
// The terminal of dclcmd is in dclcmd/edt.go. Its file system is in
// dclcmd/edtfiles.go, over rms/edtfile.go. Input need not come from a person:
// in a command procedure, the lines of the procedure are the commands, and
// EDT displays no prompt ([Terminal].Interactive returns false).
//
// # Files of line mode
//
//   - edt.go: Run, the session, and the interfaces of the terminal.
//   - line.go: the command line, its scanner, and the table of commands.
//   - ranges.go: ranges. Every form becomes a list of lines, which all commands
//     share.
//   - buffers.go, copy.go, search.go, filecmds.go, and fill.go: the commands,
//     by subject. search.go also holds SUBSTITUTE.
//   - files.go: the input file and the output file.
//   - settings.go: the words of SET and SHOW, and the Settings that hold them.
//   - output.go: how text and control characters are displayed.
//   - help.go: the HELP command.
//   - startup.go and macro.go: commands that come from a startup file or from
//     a macro, which is a buffer whose lines are commands.
//   - journal.go and recover.go: the journal and its replay.
//
// # Files of change mode
//
//   - nokeypad.go: parses nokeypad commands, which consist of a count, a verb,
//     and an entity (a unit of text such as W, a word).
//   - nkrun.go: runs one command, and holds the table of verbs.
//   - cursor.go: the cursor, and the motion for each entity.
//   - verbs.go, select.go, and tabs.go: the verbs, by subject.
//   - change.go: CHANGE, and the C* prompt of a hardcopy terminal.
//   - screen.go and screenrows.go: the window over the text. After a command,
//     only the rows that changed are written.
//   - screenmode.go: the loop of nokeypad mode.
//   - keypadmode.go: the loop of keypad mode, with GOLD and repeat counts.
//   - keypad.go: converts the bytes of a key to the name that EDT has for it.
//   - keys.go: the definition of every key, DEFINE KEY, and SHOW KEY.
//   - prompts.go: definitions that prompt the user, such as "Search for: ".
//   - defk.go: Ctrl/K, which defines a key from the screen.
//   - keypadhelp.go: the HELP key and its diagram of the keypad.
//
// # Adding to the editor
//
// Commands are entries in tables, so an addition starts with one:
//
//   - A line-mode command is a row of lineCommands in line.go: its name, the
//     fewest letters that identify it, and its function.
//   - A word of SET or SHOW is a row of setWords in settings.go.
//   - A nokeypad verb needs two entries: its syntax in nkVerbs (nokeypad.go)
//     and its function in nkVerbTable (nkrun.go).
//   - An entity needs its word in nkEntities (nokeypad.go) and its motions in
//     entityTable (cursor.go).
//   - The initial definition of a key is an entry of defaultKeys in keys.go.
//
// # Maintenance rules
//
//   - Match what VMS displays, including its odd cases. A rule comes from a
//     recording of a real EDT, or from the OpenVMS EDT Reference Manual where
//     there is no recording. Mark any other choice as unconfirmed.
//   - Never use the code of EDT or the text of its help library. The help
//     sources of govax, in internal/bootdata/files/edthelp, are original text.
//   - Text is bytes in the DEC Multinational Character Set, not UTF-8.
//   - A command that is refused must change nothing. In particular, it must not
//     create a buffer that it names (see internal/edt/buffer).
//   - A file that cannot be written must leave the session running, so that the
//     user does not lose the text.
//
// # Testing
//
// The recordings are in testdata/edt166 to testdata/edt172, and comments
// refer to their cases by labels such as B02. Three groups of tests use them:
//
//   - The tests here run sessions through Run with a substitute terminal.
//     TestProbeSessions replays the sessions of testdata/edt168 and compares
//     every byte.
//   - TestEDT166Oracle to TestEDT171Oracle in internal/multitest type the same
//     keys at a whole govax system and compare the results with those of VMS.
//     Each test lists the cases that are known to differ, and fails if a
//     listed case no longer does.
//   - TestEDT172Milestone in the same package edits a FORTRAN program from
//     start to finish.
//
// # Further reading
//
// The chapter "The EDT editor" of docs/USERS-GUIDE.md describes the editor for
// its users, and is the best place for a new maintainer to start. The design
// is in docs/planning/PHASE-166 - EDT plan and core.md. The phase documents
// 167 to 172 beside it cover line mode, nokeypad commands, the screen, keypad
// mode, startup files and journals, and the final tests.
package edt
