package dclshell

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/tucats/govax/internal/authorize"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/help"
	"github.com/tucats/govax/internal/rms"
)

// This file is how DCL runs AUTHORIZE (docs/planning/PHASE-95 -
// authentication.md, Decision 10): the AUTHORIZE verb, and MCR and RUN of
// SYS$SYSTEM:AUTHORIZE, which on VMS run AUTHORIZE.EXE. govax's AUTHORIZE
// is Go (internal/authorize), run for the process whose DCL this is: its
// credentials ask for the authorization file, its SYS$OUTPUT gets the
// messages, and a session's commands come as HELP's responses do, a
// procedure's data lines or the terminal after the prompt.

// Authorize runs AUTHORIZE with command, the rest of the line: one
// command, or a session at the UAF> prompt. Its $STATUS is the one
// AUTHORIZE leaves, its messages already shown.
func (c *Interpreter) Authorize(command string) error {
	if err := c.machine.RequireInit(); err != nil {
		return err
	}

	env := c.RTL
	if env == nil {
		return nil
	}

	defer c.EndHelpInput()

	u := &authorize.Utility{
		Store:         env.System,
		Credentials:   env.Credentials(),
		Out:           c.Out,
		Read:          c.ReadHelpResponse,
		WriteListing:  c.writeListing,
		Now:           env.System.Now,
		HistoryLimits: env.PasswordHistoryLimits(),
		ParseTime: func(text string) (time.Time, bool) {
			v, ok := c.ParseTime(text)

			return corevms.LocalTime(v), ok
		},
	}

	if c.AuthorizeHelp != nil {
		u.Help = c.authorizeHelp
	}

	c.SetCommandStatus(u.Run(command), nil)

	return nil
}

// authorizeHelpWidth is the width AUTHORIZE's HELP lays its lists out at.
const authorizeHelpWidth = 80

// authorizeHelp is AUTHORIZE's HELP: topic looked up in its help library,
// whose modules are its commands, prompting "Topic?" for more as VMS's
// HELP does, the responses read as DCL's HELP reads them (a procedure's
// data lines, or the terminal).
func (c *Interpreter) authorizeHelp(topic string) error {
	return c.utilityHelp(c.AuthorizeHelp, topic)
}

// utilityHelp is a utility's HELP: topic looked up in the help library
// open opens, as authorizeHelp says.
func (c *Interpreter) utilityHelp(open func() (help.Library, error), topic string) error {
	return c.utilityHelpPrompting(open, topic, true)
}

// utilityHelpPrompting is utilityHelp, prompting "Topic?" for more only
// with prompt.
func (c *Interpreter) utilityHelpPrompting(open func() (help.Library, error), topic string, prompt bool) error {
	lib, err := open()
	if err != nil {
		return err
	}

	s := &help.Session{
		Library: lib,
		Write:   func(line string) { fmt.Fprintf(c.Out, "%s\n", line) },
		Read: func(prompt string) (string, error) {
			line, ok := c.ReadHelpResponse(prompt)
			if !ok {
				return "", io.EOF
			}

			return line, nil
		},
		Width:   authorizeHelpWidth,
		Options: help.Options{Instructions: true},
		Prompt:  prompt,
	}

	return s.Run(help.Split(topic))
}

// writeListing writes LIST's file, name, in the default directory (a
// volume's or the host's, as Locate decides a bare name), a record per
// line: a new version on a volume, owned by the process as any file it
// makes.
func (c *Interpreter) writeListing(name string, lines []string) error {
	session := c.ContainerSession

	loc, err := session.LocateOutput(name, false)
	if err != nil {
		return err
	}

	records := make([][]byte, len(lines))
	for i, line := range lines {
		records[i] = []byte(line)
	}

	_, err = session.CreateRecordFile(loc, rms.TextRecords, records)

	return err
}

// builtinUtilities are govax's utilities written in Go, which it runs in
// place of their images: AUTHORIZE (authorize.go), and SYSMAN and the old
// DISKQUOTA (sysman.go).
var builtinUtilities = []string{"AUTHORIZE", "SYSMAN", "DISKQUOTA"}

// builtinUtility is the name of the utility in builtinUtilities that spec,
// an image MCR, RUN, or a foreign command names, as SYS$SYSTEM:name[.EXE]
// names it, or bare ("MCR AUTHORIZE") where bare is allowed, since MCR's
// default directory is SYS$SYSTEM; "" for any other image.
func builtinUtility(spec string, bare bool) string {
	s := strings.ToUpper(strings.Trim(strings.TrimSpace(spec), `"`))

	if i := strings.IndexByte(s, ';'); i >= 0 {
		s = s[:i]
	}

	s = strings.TrimSuffix(s, ".EXE")

	for _, name := range builtinUtilities {
		if s == "SYS$SYSTEM:"+name || bare && s == name {
			return name
		}
	}

	return ""
}

// runBuiltinUtility runs the utility name, from builtinUtilities, with
// the rest of its command line.
func (c *Interpreter) runBuiltinUtility(name, command string) error {
	switch name {
	case "SYSMAN":
		return c.Sysman(command)
	case "DISKQUOTA":
		return c.Diskquota(command)
	}

	return c.Authorize(command)
}
