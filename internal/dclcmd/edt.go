package dclcmd

import (
	"fmt"
	"strings"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/edt"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file is EDIT/EDT, VMS's EDT editor, which govax runs as a Go package
// (internal/edt) in place of SYS$SYSTEM:EDT.EXE (docs/planning/PHASE-166 -
// EDT plan and core.md, Decisions 1 and 2), and the choice between it and
// the host editor (edit.go) that a bare EDIT makes (Decision 14).
//
// EDT needs no host access: it runs at any terminal, a remote session's
// included, and in a batch job or a procedure, where it reads its commands
// from SYS$INPUT, the procedure's lines.

// EditorDefaultSetting is the configuration key naming the editor a bare
// EDIT runs: EDT or HOST, in any case.
const EditorDefaultSetting = "vax.editor.default"

// The editors a bare EDIT can run (EditorDefaultSetting).
const (
	EditorEDT  = "EDT"
	EditorHost = "HOST"
)

// defaultEditor is the editor a bare EDIT runs with nothing configured:
// the host's, until EDT is complete (Phase 172 makes it EDT, VMS's).
const defaultEditor = EditorHost

// ParseEditorDefault reads a value of EditorDefaultSetting, for the
// configuration's audit and SET EDITOR/DEFAULT: EDT or HOST, in any case,
// given back in uppercase.
func ParseEditorDefault(value string) (string, error) {
	switch upper := strings.ToUpper(strings.TrimSpace(value)); upper {
	case EditorEDT, EditorHost:
		return upper, nil
	}

	return "", fmt.Errorf("must be EDT or HOST")
}

// DefaultEditor is the editor a bare EDIT runs (EditorDefaultSetting):
// EditorEDT or EditorHost. A value that isn't one of them is the default.
func DefaultEditor() string {
	if editor, err := ParseEditorDefault(settings.Get(EditorDefaultSetting)); err == nil {
		return editor
	}

	return defaultEditor
}

// EDTRequest is EDIT/EDT's parameter and qualifiers (the DCL Dictionary's
// EDIT/EDT).
type EDTRequest struct {
	// Input is the file to edit.
	Input string

	// Command, Journal, and Output are /[NO]COMMAND[=file],
	// /[NO]JOURNAL[=file], and /[NO]OUTPUT[=file].
	Command, Journal, Output edt.FileOption

	// NoCreate is /NOCREATE, ReadOnly /READ_ONLY, and Recover /RECOVER.
	NoCreate, ReadOnly, Recover bool
}

// edtMaxLine is the longest line EDT reads: as long as a DCL command line.
const edtMaxLine = 1024

// EditEDT is EDIT/EDT: an EDT session on req's file at the DCL's terminal.
// EDT's own messages are its output; the command fails only where EDT
// would fail to start.
func (c *Context) EditEDT(req EDTRequest) error {
	// The journal is written (Phase 171's subtask 4), but not yet
	// replayed (subtask 5; Phase 166's Decision 19).
	if req.Recover {
		return vmserrors.New(vmserrors.EDT_NORECOVER)
	}

	term := &edtTerminal{c: c}

	if io := c.CommandIO; io != nil && io.TakeCtrlC != nil {
		io.TakeCtrlC(true)
		defer io.TakeCtrlC(false)
	}

	var files edt.FileSystem
	if c.ContainerSession != nil {
		files = &edtFiles{c: c}
	}

	status := edt.Run(term, edt.Options{
		Input:    req.Input,
		Command:  req.Command,
		Journal:  req.Journal,
		Output:   req.Output,
		NoCreate: req.NoCreate,
		ReadOnly: req.ReadOnly,
		Version:  BuildVersion,
		Files:    files,
		Terminal: c.edtTerminalKind(),
	})

	// EDT's status is $STATUS, as VMS's EDT leaves it (Decision 17), also
	// after STOP or EXIT at the Ctrl/Y level ended it.
	if c.SetStatus != nil {
		c.SetStatus(status)
	}

	return nil
}

// edtTerminalKind is the kind of terminal EDT starts at, as its SHOW
// TERMINAL names it: "VT52" for a VT52 or VT55, "VT100" for an ANSI CRT,
// and "Hardcopy" for any other, where CHANGE is hardcopy change mode
// (testdata/edt168's E03: an LA36). It is "" (a VT100) where SYS$INPUT
// isn't a terminal or its type can't be had.
func (c *Context) edtTerminalKind() string {
	io := c.CommandIO
	if c.RTL == nil || io == nil || io.InputIsTerminal == nil || !io.InputIsTerminal() {
		return ""
	}

	s, st := c.RTL.TerminalSettings("SYS$COMMAND")
	if st != 0 {
		return ""
	}

	// The type decides where it names one: SET TERMINAL/DEVICE_TYPE=LA36
	// leaves the characteristics a VT100 had (testdata/edt168's E03).
	switch name := terminalTypeName(s.Type); {
	case name == "VT52" || name == "VT55":
		return "VT52"
	case strings.HasPrefix(name, "VT"):
		return "VT100"
	case name != "" && name != "UNKNOWN":
		return "Hardcopy"
	}

	if s.Extended&vmsdef.Symbols["TT2$M_ANSICRT"] != 0 {
		return "VT100"
	}

	return "Hardcopy"
}

// edtTerminal is EDT's Terminal (edt.Terminal) at the DCL running the
// command: its CommandIO where the DCL gives one, and otherwise its input
// read as other commands read it, with no prompt and no Ctrl/C.
type edtTerminal struct {
	c *Context
}

func (t *edtTerminal) ReadLine(prompt string) edt.Input {
	io := t.c.CommandIO
	if io == nil || io.ReadLine == nil {
		line, ok := t.c.readInput(edtMaxLine)
		if !ok {
			return edt.Input{Kind: edt.InputEnd}
		}

		return edt.Input{Kind: edt.InputLine, Text: line}
	}

	line, how := io.ReadLine(prompt, edtMaxLine)

	return edtInput(line, how)
}

// edtInput is a CommandIO read's text and how it ended as EDT's Input.
func edtInput(text string, how LineRead) edt.Input {
	switch how {
	case LineReadEnd:
		return edt.Input{Kind: edt.InputEnd}
	case LineReadCancelled:
		return edt.Input{Kind: edt.InputCancelled}
	case LineReadResumed:
		return edt.Input{Kind: edt.InputResumed}
	case LineReadStopped:
		return edt.Input{Kind: edt.InputStopped}
	}

	return edt.Input{Kind: edt.InputLine, Text: text}
}

// ReadKey reads one key at the terminal (edt.KeyReader), through the
// CommandIO's ReadKey; ends as ReadLine's.
func (t *edtTerminal) ReadKey() edt.Input {
	io := t.c.CommandIO
	if io == nil || io.ReadKey == nil {
		return edt.Input{Kind: edt.InputEnd}
	}

	key, how := io.ReadKey()

	return edtInput(key, how)
}

// KeyReads reports whether EDT's terminal reads a key at a time: SYS$INPUT
// is the terminal, and govax drives it.
func (t *edtTerminal) KeyReads() bool {
	io := t.c.CommandIO

	return t.Interactive() && io.ReadKey != nil && io.KeyReads != nil && io.KeyReads()
}

// Write writes EDT's output: at a terminal, straight to it, as EDT's
// output isn't all whole lines; otherwise to the command's output.
func (t *edtTerminal) Write(text string) {
	if io := t.c.CommandIO; io != nil && io.WriteTerminal != nil && t.Interactive() {
		io.WriteTerminal(text)

		return
	}

	fmt.Fprint(t.c.Out, text)
}

// WriteRaw writes EDT's screen unformatted (edt.RawWriter): the driver's
// column doesn't follow the screen's cursor moves, so its wrapping at the
// width would break the screen's rows.
func (t *edtTerminal) WriteRaw(text string) {
	if io := t.c.CommandIO; io != nil && io.WriteTerminalRaw != nil && t.Interactive() {
		io.WriteTerminalRaw(text)

		return
	}

	t.Write(text)
}

// Interrupted reports whether a Ctrl/C was typed while EDT was busy
// (edt.Interrupter): a long TYPE stops at it.
func (t *edtTerminal) Interrupted() bool {
	io := t.c.CommandIO

	return io != nil && io.Cancelled != nil && io.Cancelled()
}

func (t *edtTerminal) Interactive() bool {
	io := t.c.CommandIO

	return io != nil && io.InputIsTerminal != nil && io.InputIsTerminal()
}

// Size is the terminal's width and page length, or a VT100's 80 by 24
// where there is none to ask.
func (t *edtTerminal) Size() (width, height int) {
	height, width = t.c.TerminalSize()
	if width <= 0 {
		width = 80
	}

	if height <= 0 {
		height = 24
	}

	return width, height
}
