package termscript

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// This file is TYPE FILE (docs/planning/PHASE-176 - script language.md,
// Decision 11): a host file typed a line at a time, as TYPE types a line.
// On a Terminal that knows when the session waits for input (govax's),
// each line is typed once the session reads, as SYNC would wait, so the
// capture is the same from run to run; on one that can't know (any VMS
// through a host program), the lines go one after another, as fast as SET
// KEYDELAY lets them.
//
//	TYPE "CREATE BRK162.MAR"
//	TYPE FILE "brk162.mar"
//	SYNC QUIET 1        ! CREATE has no prompt to wait for
//	KEY CTRL/Z
//	SYNC "<NUL>$ "
//
// The file is read when the script is loaded, from the main script's
// directory, and each of its lines is checked: one longer than the
// screen's width less two would wrap as it is typed, and is refused. The
// expander lays it out as the TYPE FILE statement, which only notes
// itself, followed by a TYPE for each line, labelled as a procedure's
// statements are: "12.3" is line 3 of the file typed at line 12. So
// --expand shows every line typed, and SET TRACE CALLS leaves the lines'
// notes out.

// typeFileDef is TYPE FILE's row. The expander does its work; at the run
// it only notes itself, on a Terminal that knows once the session reads,
// so that the note stands after the output of the keys before it, as its
// lines' notes do.
var typeFileDef = &stmtDef{words: []string{"TYPE", "FILE"}, args: []argKind{argString}, run: func(s *Session, st *Statement) error {
	if !s.knowsInput() {
		s.begin(nil)

		return nil
	}

	return s.waitInput(func() string { return st.Text }, s.timeout)
}}

// typeLineDef is the row each line of a TYPE FILE runs: TYPE, after a
// WAIT INPUT on a Terminal that knows. The statement is noted once, where
// the wait was met.
var typeLineDef = &stmtDef{words: []string{"TYPE"}, args: []argKind{argString}, run: func(s *Session, st *Statement) error {
	if !s.knowsInput() {
		return s.typeNotation(st.Strings[0])
	}

	describe := func() string { return st.Text }

	if err := s.waitInput(describe, s.timeout); err != nil {
		return err
	}

	line, err := s.decode(st.Strings[0])
	if err != nil {
		return err
	}

	return s.typeLine(line)
}}

// HostFile is how a script reads a TYPE FILE's file unless it is given
// another way (LoadOptions.ReadFile): a file on the host, found from the
// directory of the main script unless its name is absolute.
func HostFile(name, from string) (string, string, error) {
	path := name
	if !filepath.IsAbs(name) {
		path = filepath.Join(filepath.Dir(from), name)
	}

	src, err := os.ReadFile(path)
	if err != nil {
		return "", "", fmt.Errorf("the file %s can't be read", name)
	}

	return path, string(src), nil
}

// typeFile expands a TYPE FILE statement st, read from line ln.
func (x *expander) typeFile(ln srcLine, st *Statement, fr *frame) error {
	fail := func(format string, args ...any) error {
		return inFrame(errAt(ln, format, args...), fr)
	}

	name, err := decode(st.Strings[0], values{}, true)
	if err != nil {
		return fail("%v", err)
	}

	_, src, err := x.opts.ReadFile(string(name), x.name)
	if err != nil {
		return fail("%v", err)
	}

	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.TrimSuffix(src, "\n")

	if src == "" {
		return fail("the file %s has no lines", name)
	}

	lines := strings.Split(src, "\n")
	widest := x.columns - 2

	for i, line := range lines {
		if w := columns(line); w > widest {
			return fail("line %d of %s is %d columns wide, and a line typed on a screen %d columns wide may be %d at most",
				i+1, name, w, x.columns, widest)
		}
	}

	if err := x.emit(ln, fr, st); err != nil {
		return err
	}

	for i, line := range lines {
		text := EncodeString([]byte(line))

		typed := &Statement{Text: "TYPE " + quote(text), def: typeLineDef, Strings: []string{text},
			Quals: map[string]float64{}, Line: outerLine(ln, fr), Label: st.Label + "." + strconv.Itoa(i+1)}

		if len(x.out) >= maxExpanded {
			return fail("the script expands to more than %d statements", maxExpanded)
		}

		x.out = append(x.out, typed)
	}

	return nil
}

// columns is how many columns a line takes as it is typed, a tab moving
// to the next multiple of 8.
func columns(line string) int {
	n := 0

	for i := range len(line) {
		if line[i] == '\t' {
			n += 8 - n%8
		} else {
			n++
		}
	}

	return n
}
