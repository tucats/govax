package dclshell

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// The recall buffer and the RECALL command (docs/planning/PHASE-143 -
// terminal line editing.md, Decisions 6 and 7).
//
// Each DCL session keeps the commands typed at its terminal, newest last,
// for the terminal's recall keys (Ctrl/B and the up arrow) and for RECALL.
// The OpenVMS User's Manual (2.7) says a VAX's buffer holds 20 commands,
// but the author's VAX (VMS V7.1) listed 25 with RECALL/ALL (the Phase
// 143 probe, testdata/tt143), so govax keeps the DCL Dictionary's 254
// (unconfirmed for a VAX). RECALL itself is never stored, and an
// INQUIRE's reply is (the DCL Dictionary's RECALL).
//
// RECALL doesn't run the command it finds: it puts it back, to be the
// next command line's text, shown after the prompt where it can be edited
// or entered with Return. Where that line is read decides how: the
// single-user console's prompt starts with it (cmd/govax, TakeRecalled),
// and a subprocess's DCL writes it after its prompt (subcli.go).
//
// Process 1's buffer is the console's own (SetCommandRecall): the prompt's
// command history, which also keeps the commands between sessions. Every
// other session's is a memoryRecall.

// RecallLimit is how many commands RECALL numbers: the DCL Dictionary's
// 254 (this file's opening comment).
const RecallLimit = 254

// CommandRecall is a DCL session's recall buffer.
type CommandRecall interface {
	// Lines returns the commands, oldest first. It may hold more than
	// RecallLimit; RECALL numbers the newest RecallLimit of them.
	Lines() []string

	// Add stores a command (or an INQUIRE's reply) as the newest.
	Add(line string)

	// Erase empties the buffer.
	Erase()
}

// ReplyRecall is a CommandRecall that is told which of its lines is an
// INQUIRE's reply. A buffer kept only in memory has no need of it. One
// kept in a file between sessions (cmd/govax's) does: a reply is often a
// password a procedure asked for, to be recalled in its session as VMS
// recalls it, and never written down (docs/SECURITY.md, finding S6-9).
type ReplyRecall interface {
	// AddReply stores an INQUIRE's reply as the newest line.
	AddReply(line string)
}

// memoryRecall is a recall buffer kept in memory, the newest RecallLimit
// commands.
type memoryRecall struct{ lines []string }

func (m *memoryRecall) Lines() []string { return m.lines }

func (m *memoryRecall) Add(line string) {
	m.lines = append(m.lines, line)
	if len(m.lines) > RecallLimit {
		m.lines = append([]string(nil), m.lines[len(m.lines)-RecallLimit:]...)
	}
}

func (m *memoryRecall) Erase() { m.lines = nil }

// recallBuffer is the session's recall buffer, a memoryRecall made at
// first use if nothing gave it one.
func (s *Shell) recallBuffer() CommandRecall {
	if s.recall == nil {
		s.recall = &memoryRecall{}
	}

	return s.recall
}

// RecallLines are the session's commands as RECALL numbers them: the
// newest first (RECALL's 1), at most RecallLimit. The driven terminal's
// editor recalls through them too (oldest first, reversed).
func (s *Shell) RecallLines() []string {
	all := s.recallBuffer().Lines()

	n := min(len(all), RecallLimit)
	out := make([]string, n)

	for i := range n {
		out[i] = all[len(all)-1-i]
	}

	return out
}

// isRecall reports whether line's verb is RECALL.
func (c *Interpreter) isRecall(line string) bool {
	if c.Grammar == nil {
		return false
	}

	word, _, _ := strings.Cut(line, " ")
	word, _, _ = strings.Cut(word, "/")
	word, _, _ = strings.Cut(word, "\t")

	name, ok := c.Grammar.VerbName(word)

	return ok && strings.EqualFold(name, "RECALL")
}

// recordCommand stores line, a command just typed at the session's
// terminal and run, in its recall buffer: unless it was RECALL, which is
// never stored, or empty.
func (s *Shell) recordCommand(line string) {
	if s.recallRan {
		s.recallRan = false

		return
	}

	if line = strings.TrimSpace(line); line != "" {
		s.recallBuffer().Add(line)
	}
}

// takeRecalled returns the text RECALL put back for the next command line,
// "" for none, and forgets it.
func (s *Shell) takeRecalled() string {
	text := s.recalled
	s.recalled = ""

	return text
}

// PromptRecall is process 1's recall buffer for its driven terminal's
// editor: its commands, oldest first, the newest RecallLimit
// (drivenread.go).
func (c *Interpreter) PromptRecall() []string {
	lines := c.home.RecallLines()
	out := make([]string, len(lines))

	for i, line := range lines {
		out[len(lines)-1-i] = line
	}

	return out
}

// SetCommandRecall makes r process 1's recall buffer: the console's
// prompt history (cmd/govax).
func (c *Interpreter) SetCommandRecall(r CommandRecall) { c.home.recall = r }

// SetSessionRecall makes r the recall buffer of env's DCL, a session's:
// the multiuser console's operator's, whose commands are kept between
// runs as single-user's are (cmd/govax; docs/planning/PHASE-152 - one
// footing.md, D.3). Given before the session's DCL starts, its first
// prompt recalls them.
func (c *Interpreter) SetSessionRecall(env *corevms.Environment, r CommandRecall) {
	c.cliOf(env).shell.recall = r
}

// RecordCommand stores line, a command typed at process 1's terminal and
// just run, in process 1's recall buffer, unless it was RECALL.
func (c *Interpreter) RecordCommand(line string) { c.home.recordCommand(line) }

// TakeRecalled returns the command RECALL put back to be process 1's next
// command line, "" for none, and forgets it: the console's prompt starts
// with it.
func (c *Interpreter) TakeRecalled() string { return c.home.takeRecalled() }

// recordReply stores an INQUIRE's reply in the recall buffer of the DCL
// running now, as VMS does.
func (c *Interpreter) recordReply(reply string) {
	if reply = strings.TrimSpace(reply); reply == "" {
		return
	}

	buffer := c.Shell.recallBuffer()

	if r, ok := buffer.(ReplyRecall); ok {
		r.AddReply(reply)
	} else {
		buffer.Add(reply)
	}
}

// RecallOptions are RECALL's parameter and qualifiers.
type RecallOptions struct {
	// Specifier is the command-specifier: a number (1 the newest) or the
	// start of a command; "" for the newest.
	Specifier string

	// All lists the commands (those starting with Specifier, if given);
	// Page lists them a screenful at a time.
	All, Page bool

	// Erase empties the buffer: before Input is read, after Output is
	// written.
	Erase bool

	// Input is a file whose lines are added to the buffer, and Output one
	// the buffer is written to, oldest first; each "" for none. Each
	// takes .LIS as its default file type.
	Input, Output string
}

// RecallCommand is RECALL [command-specifier], RECALL/ALL [specifier],
// /PAGE, /ERASE, /INPUT=file, and /OUTPUT=file. page shows /PAGE's list
// a screenful at a time (dclcmd.Context.Page).
func (c *Interpreter) RecallCommand(r *dcl.Result, page func(string)) error {
	return c.Recall(RecallOptions{
		Specifier: strings.TrimSpace(r.String("COMMAND")),
		All:       r.Present("ALL"),
		Page:      r.Present("PAGE"),
		Erase:     r.Present("ERASE"),
		Input:     strings.TrimSpace(r.String("INPUT")),
		Output:    strings.TrimSpace(r.String("OUTPUT")),
	}, page)
}

// Recall is RECALL (RecallCommand), in the DCL running now.
func (c *Interpreter) Recall(opts RecallOptions, page func(string)) error {
	s := c.Shell

	switch {
	case opts.All || opts.Page:
		text := recallList(s.RecallLines(), opts.Specifier)

		if opts.Page && page != nil {
			page(text)
		} else {
			fmt.Fprint(c.Out, text)
		}

		return nil

	case opts.Input != "" || opts.Output != "":
		if opts.Input != "" {
			if opts.Erase {
				s.recallBuffer().Erase()
			}

			if err := c.recallInput(opts.Input); err != nil {
				return err
			}
		}

		if opts.Output != "" {
			if err := c.recallOutput(opts.Output); err != nil {
				return err
			}

			if opts.Erase {
				s.recallBuffer().Erase()
			}
		}

		return nil

	case opts.Erase:
		s.recallBuffer().Erase()

		return nil
	}

	line, found, ok := recallFind(s.RecallLines(), opts.Specifier)
	if !ok {
		return c.recallNotFound(opts.Specifier)
	}

	if found {
		s.recalled = line
	}

	return nil
}

// recallNotFound is RECALL's failure for spec, which named no command:
// CLI$_CMDNOTFND, but for text that names no verb and no symbol, which
// is CLI$_UNDSYM with the text as its segment. VMS 7.1 gave UNDSYM for
// RECALL ZZZ and CMDNOTFND for RECALL RECALL (testdata/tt143's case C07
// and C06), and VMS 7.3 CMDNOTFND for the author's text; that the verb
// or symbol makes the difference is govax's reading, unconfirmed.
func (c *Interpreter) recallNotFound(spec string) error {
	text := strings.ToUpper(strings.TrimSpace(spec))

	if _, err := strconv.Atoi(text); err == nil || text == "" || c.Grammar == nil {
		return vmserrors.New(vmserrors.CLI_CMDNOTFND)
	}

	if _, defined := c.Symbol(text); defined || c.Grammar.HasVerb(text) {
		return vmserrors.New(vmserrors.CLI_CMDNOTFND)
	}

	return vmserrors.NewSegment(vmserrors.CLI_UNDSYM, text)
}

// recallFind is the command spec names in lines (newest first), as VMS
// 7.3 found it (the author's simh VAX, 2026-12-05). A number recalls that
// command; one past the buffer's end recalls the oldest; with the buffer
// empty, a number recalls nothing and says nothing (found false, ok
// true). No spec is the number 1. Text recalls the newest command that
// starts with it, the case of letters ignored; text that none starts
// with, an empty buffer's included, is not ok (CLI$_CMDNOTFND). A number
// below 1 is not ok either (unconfirmed).
func recallFind(lines []string, spec string) (line string, found, ok bool) {
	if spec == "" {
		spec = "1"
	}

	if n, err := strconv.Atoi(spec); err == nil {
		switch {
		case n < 1:
			return "", false, false
		case len(lines) == 0:
			return "", false, true
		}

		return lines[min(n, len(lines))-1], true, true
	}

	for _, line := range lines {
		if recallMatches(line, spec) {
			return line, true, true
		}
	}

	return "", false, false
}

// recallMatches reports whether line starts with spec, the case of
// letters ignored.
func recallMatches(line, spec string) bool {
	return len(line) >= len(spec) && strings.EqualFold(line[:len(spec)], spec)
}

// recallList is RECALL/ALL's list: each command of lines (newest first)
// with its number, those starting with spec if it isn't "". The number is
// right-aligned in three columns, then a space, as VMS 7.3 writes it (the
// author's simh VAX, 2026-12-05).
func recallList(lines []string, spec string) string {
	var b strings.Builder

	for i, line := range lines {
		if spec == "" || recallMatches(line, spec) {
			fmt.Fprintf(&b, "%3d %s\n", i+1, line)
		}
	}

	return b.String()
}

// recallInput adds each line of the file name names (.LIS by default) to
// the recall buffer, the first oldest.
func (c *Interpreter) recallInput(name string) error {
	if strings.ContainsAny(name, "*%") {
		return c.recallWildcard()
	}

	loc, err := c.ContainerSession.Locate(name, false)
	if err != nil {
		return dclcmd.FileFailure(err, name)
	}

	records, _, err := c.ContainerSession.ReadRecordFile(loc.WithDefaultType("LIS"), rms.TextRecords)
	if err != nil {
		return dclcmd.FileFailure(err, name)
	}

	buffer := c.Shell.recallBuffer()

	for _, record := range records {
		if line := strings.TrimSpace(string(record)); line != "" {
			buffer.Add(line)
		}
	}

	return nil
}

// recallOutput writes the commands RECALL numbers to a new file name
// names (.LIS by default), a line each, the oldest first: the reverse of
// RECALL/ALL's order, so that /INPUT reads them back as they were (the
// DCL Dictionary's example 4).
func (c *Interpreter) recallOutput(name string) error {
	if strings.ContainsAny(name, "*%") {
		return c.recallWildcard()
	}

	loc, err := c.ContainerSession.LocateOutput(name, false)
	if err != nil {
		return dclcmd.FileFailure(err, name)
	}

	lines := c.Shell.RecallLines()
	records := make([][]byte, len(lines))

	for i, line := range lines {
		records[len(lines)-1-i] = []byte(line)
	}

	if _, err := c.ContainerSession.CreateRecordFile(loc.WithDefaultType("LIS"), rms.TextRecords, records); err != nil {
		return dclcmd.FileFailure(err, name)
	}

	return nil
}

// recallWildcard is /INPUT's or /OUTPUT's file name with a wildcard,
// which the DCL Dictionary says it may not have: RMS$_WLD (unconfirmed:
// what VMS says).
func (c *Interpreter) recallWildcard() error {
	status := vmsdef.Symbols["RMS$_WLD"]

	return vmserrors.ConditionError{Status: status, Text: c.statusText(status)}
}
