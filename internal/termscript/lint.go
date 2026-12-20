package termscript

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// This file is the lint (docs/planning/PHASE-176 - script language.md,
// Decision 13): what a script that loads without error may still get
// wrong, found when it is loaded, for `govax script --check`. A warning
// doesn't stop a run.
//
//   - A WAIT, SYNC, WAIT MATCH, or WHEN whose text is in the keys typed
//     since the last wait: the echo of those keys can meet the wait before
//     the answer comes (`TYPE "WRITE SYS$OUTPUT ""$ X"""` then `SYNC "$ "`).
//   - A line TYPE types that would wrap on the screen, as the SET SIZE
//     statements before it leave it (TYPE FILE's lines are refused
//     outright, when loading).
//   - A procedure the main script defines and nothing calls.
//
// It also lists a script's procedures (Procedures), each with the first
// line of the comment above its PROCEDURE line.

// A Warning is something the lint found: where (a statement's label, or a
// PROCEDURE line's number) and why.
type Warning struct {
	Label  string
	Reason string
}

// A ProcedureInfo describes a procedure a script can call.
type ProcedureInfo struct {
	Name    string // in capitals
	Header  string // the PROCEDURE line after PROCEDURE, as written: "DCL command TIMEOUT=60"
	File    string // the file it is defined in
	Line    int    // its PROCEDURE line
	Summary string // the first line of its comment, or ""
}

// Warnings are what the lint found when the script was loaded, in the
// order of the expanded list, then the procedures never called.
func (sc *Script) Warnings() []Warning { return sc.warnings }

// Procedures are the procedures the script can call, its included files'
// among them, sorted by name.
func (sc *Script) Procedures() []ProcedureInfo { return sc.procedures }

// lint looks over the expanded list and the procedures.
func (x *expander) lint(main string) []Warning {
	var out []Warning

	warn := func(st *Statement, format string, args ...any) {
		out = append(out, Warning{Label: st.Label, Reason: fmt.Sprintf(format, args...)})
	}

	typed := []byte(nil) // the echo of the keys typed since the last wait
	cols := x.opts.Columns

	met := func(st *Statement, what, text string) {
		if text == "" || strings.Contains(text, "<$") {
			return // a value the run gives can't be judged here
		}

		b, err := decode(text, values{}, true)
		if err == nil && len(b) > 0 && bytes.Contains(typed, b) {
			warn(st, "%s waits for %s, which is in the keys typed before it, so their echo can meet it", what, quote(text))
		}
	}

	for _, st := range x.out {
		words := strings.Join(st.def.words, " ")

		switch {
		case words == "SET SIZE":
			cols = int(st.Numbers[0])

		case st.def == typeLineDef:
			typed = append(typed, echoOf(st.Strings[0], true)...)

		case words == "TYPE":
			// A line the connection types (a procedure of its file's, as
			// TAPE_LOAD with a reel's host path) is its own business, as
			// a probe's steps are (probe.go's stepColumns).
			line := echoOf(st.Strings[0], false)
			if w := columns(string(line)); w > cols-2 && !st.fromConn {
				warn(st, "the line typed is %d columns wide, and a line typed on a screen %d columns wide may be %d at most",
					w, cols, cols-2)
			}

			typed = append(typed, echoOf(st.Strings[0], true)...)

		case words == "SEND":
			typed = append(typed, echoOf(st.Strings[0], false)...)

		case words == "WAIT" || words == "SYNC":
			met(st, words, st.Strings[0])
			typed = nil

		case words == "WAIT MATCH":
			if !strings.Contains(st.Strings[0], "<$") {
				expr, _ := decode(st.Strings[0], values{}, true)
				if re, err := regexp.Compile(string(expr)); err == nil && re.Match(typed) {
					warn(st, "WAIT MATCH's expression matches the keys typed before it, so their echo can meet it")
				}
			}

			typed = nil

		case st.def == waitFirstDef:
			for _, a := range st.choice.arms {
				met(st, "WAIT FIRST", a.text)
			}

			typed = nil

		case strings.HasPrefix(words, "WAIT") || strings.HasPrefix(words, "SYNC"):
			typed = nil
		}
	}

	var unused []*procedure

	for _, p := range x.procs {
		if p.file == main && !x.called[p.name] {
			unused = append(unused, p)
		}
	}

	slices.SortFunc(unused, func(a, b *procedure) int { return a.line - b.line })

	for _, p := range unused {
		out = append(out, Warning{Label: strconv.Itoa(p.line), Reason: "procedure " + p.name + " is defined and never called"})
	}

	return out
}

// echoOf is what a terminal echoes of keys in the notation: the keys, a
// Return shown as CR LF, and with line, the Return TYPE adds. A <$...>
// stands for nothing.
func echoOf(text string, line bool) []byte {
	b, _ := decode(text, values{}, true)
	b = bytes.ReplaceAll(b, []byte("\r"), []byte("\r\n"))

	if line {
		b = append(b, "\r\n"...)
	}

	return b
}

// procedureList makes the ProcedureInfos, sorted by name.
func (x *expander) procedureList() []ProcedureInfo {
	out := make([]ProcedureInfo, 0, len(x.procs))

	for _, p := range x.procs {
		out = append(out, ProcedureInfo{Name: p.name, Header: p.header, File: p.file, Line: p.line, Summary: p.summary})
	}

	slices.SortFunc(out, func(a, b ProcedureInfo) int { return strings.Compare(a.Name, b.Name) })

	return out
}

// docComment is the first line of the comment just above lines[at] (a
// PROCEDURE line): the "!" lines with nothing but blanks before them, the
// nearest blank-free run, read from its top; "" when there is none.
func docComment(lines []srcLine, at int) string {
	first := -1

	for i := at - 1; i >= 0; i-- {
		t := strings.TrimSpace(lines[i].text)
		if !strings.HasPrefix(t, "!") {
			break
		}

		first = i
	}

	for i := first; i >= 0 && i < at; i++ {
		if t := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(lines[i].text), "!")); t != "" {
			return t
		}
	}

	return ""
}
