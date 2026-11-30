package source

import (
	"strings"
)

// A % starts a preprocessor statement (the 1983 manual's chapter 20). This
// pass obeys one of them, %INCLUDE, in either of its forms (7.4.3):
//
//	%INCLUDE 'file-spec';
//	%INCLUDE text-module-name;
//
// The first reads a file, of default type PLI, from the including file's
// device and directory unless the name says otherwise. The second reads a
// module of a text library, which is Phase 122's work: for now it is
// NOTIMPL. The statement may stand anywhere, between statements or in the
// middle of one (the manual's Figure 7-1 includes the middle of a
// DECLARE), and blanks, line ends, and comments may separate its parts.
// The file's text takes the statement's place, with a blank before it so
// that it can't run into a token before the %.
//
// %REPLACE is left in the stream for the lexer and internal/pli/prep, which
// obeys it on tokens (PHASE-121's A.7). Every other % statement (%IF,
// %DECLARE, ...) is a later phase's: it is reported as NOTIMPL here, and its
// text left in the stream, which prep drops.

// percent handles the % at index i, and returns the index to go on from.
func (r *reader) percent(fr *frame, i int) int {
	pos := fr.cells[i].pos

	// The statement's keyword follows the %, perhaps after blanks or tabs
	// (IBM's PL/I allows "% INCLUDE"; nothing in DIGITAL's manuals forbids
	// it).
	j := i + 1
	for fr.at(j) == ' ' || fr.at(j) == '\t' {
		j++
	}

	keyword, j := fr.name(j)

	if !strings.EqualFold(keyword, "INCLUDE") {
		if keyword != "" && !strings.EqualFold(keyword, "REPLACE") {
			r.messages.Report("NOTIMPL", pos.Diag(), "the %"+strings.ToUpper(keyword)+" statement")
		}

		r.emit('%', pos)

		return i + 1
	}

	// The file or module, then the semicolon.
	j = fr.skipSpace(j)

	var (
		spec, module string
		end          int
		ok           bool
	)

	switch {
	case fr.at(j) == '\'':
		end, ok = fr.stringEnd(j)
		if ok {
			spec = strings.TrimSpace(fr.stringValue(j, end))
			ok = spec != ""
		}

	case isNameStart(fr.at(j)):
		module, end = fr.name(j)
		ok = true
	}

	if ok {
		end = fr.skipSpace(end)
		ok = fr.at(end) == ';'
	}

	r.emit(' ', pos)

	if !ok {
		r.messages.Report("BADINCLUDE", pos.Diag())

		return fr.badStatementEnd(i)
	}

	end++ // past the semicolon

	if module != "" {
		r.messages.Report("NOTIMPL", pos.Diag(), "%INCLUDE of a text library module ("+strings.ToUpper(module)+")")

		return end
	}

	// The lines up to the statement's end are listed before the included
	// file's.
	r.reach(fr, end-1)
	r.include(fr, spec, pos)

	return end
}

// stringValue is the value of the string constant from index i (its opening
// apostrophe) to end (just past its closing one): the characters between
// them, line ends dropped and doubled apostrophes made single.
func (fr *frame) stringValue(i, end int) string {
	var b strings.Builder

	for j := i + 1; j < end-1; j++ {
		switch c := fr.cells[j].c; c {
		case '\n':
		case '\'':
			b.WriteByte(c)
			j++ // the second of the pair
		default:
			b.WriteByte(c)
		}
	}

	return b.String()
}

// badStatementEnd is where reading goes on after a malformed %INCLUDE
// statement whose % is at index i: past the first semicolon on its line,
// or at the line's end if there is none, so that one mistake doesn't take
// the rest of the file with it.
func (fr *frame) badStatementEnd(i int) int {
	for j := i; j < len(fr.cells); j++ {
		switch fr.cells[j].c {
		case ';':
			return j + 1
		case '\n':
			return j
		}
	}

	return len(fr.cells)
}

// include reads the file named spec, which the %INCLUDE statement at pos in
// the file being read names, into the Text.
func (r *reader) include(fr *frame, spec string, pos Pos) {
	depth := fr.file.Depth + 1

	switch {
	case depth > MaxIncludeDepth:
		r.messages.Report("INCLDEPTH", pos.Diag(), MaxIncludeDepth)
		r.stopped = true

		return

	case r.opener == nil:
		r.messages.Report("INCLOPEN", pos.Diag(), spec, "no %INCLUDE files can be read here")
		r.stopped = true

		return
	}

	f, err := r.opener.OpenInclude(spec, fr.file)
	if err != nil {
		r.messages.Report("INCLOPEN", pos.Diag(), spec, err.Error())
		r.stopped = true

		return
	}

	from := pos
	f.Depth, f.From = depth, &from

	r.readFile(f)
}
