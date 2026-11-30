package prep

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
)

// includeStatement obeys the %INCLUDE statement whose % is percent, its
// keyword already read (the 1983 manual's 7.4.3 and 20.2.3.13):
//
//	%INCLUDE 'file-spec';
//	%INCLUDE text-module-name;
//
// The first reads a file, of default type PLI, from the including file's
// device and directory unless the name says otherwise; the second a module
// of a text library, from the first library in the search that has it
// (3.3: the command's /LIBRARY libraries, PLI$LIBRARY's, then
// SYS$LIBRARY:PLISYSDEF.TLB). Both are the Opener's business. The text's
// tokens are handed out next, as if they stood in the statement's place,
// which may be anywhere, between statements or in the middle of one (the
// manual's Figure 7-1 includes the middle of a DECLARE). A module counts
// toward the nesting limit as a file does ("INCLUDE files and/or
// modules", the User's Guide's INCDEPTH).
func (p *preprocessor) includeStatement(percent lex.Token) {
	target := p.in.next()
	consumed := []lex.Token{target}

	var spec, module string

	ok := false

	switch {
	case target.Kind == lex.String && !target.Replicated:
		spec = strings.TrimSpace(target.Value)
		ok = spec != ""
	case target.Kind == lex.Ident:
		module = target.Value
		ok = true
	}

	if ok {
		semi := p.in.next()
		consumed = append(consumed, semi)
		ok = semi.Kind == lex.Semi
	}

	if !ok {
		p.messages.Report("BADINCLUDE", percent.Pos.Diag())
		p.skipBadStatement(percent, consumed)

		return
	}

	p.include(spec, module, percent)
}

// skipBadStatement goes past a malformed statement whose % is percent,
// given the tokens of it already read: past the first semicolon on the
// %'s line, or to the line's end if there is none, so that one mistake
// doesn't take the rest of the file with it. A token past the statement
// is put back.
func (p *preprocessor) skipBadStatement(percent lex.Token, consumed []lex.Token) {
	line := percent.Pos.Line

	for k := 0; ; k++ {
		var t lex.Token

		if k < len(consumed) {
			t = consumed[k]
		} else {
			t = p.in.next()
		}

		switch {
		case t.Kind == lex.EOF || t.Pos.Line != line:
			// Put back this token and any read after it, last first.
			for j := len(consumed) - 1; j > k; j-- {
				p.in.unread(consumed[j])
			}

			p.in.unread(t)

			return

		case t.Kind == lex.Semi:
			for j := len(consumed) - 1; j > k; j-- {
				p.in.unread(consumed[j])
			}

			return
		}
	}
}

// include reads the file named spec, or the text library module named
// module, which the %INCLUDE statement whose % is percent names, so that
// its tokens are handed out next. A file or module that can't be read, or
// nesting too deep, is fatal: reading stops.
func (p *preprocessor) include(spec, module string, percent lex.Token) {
	from := percent.Source.File
	depth := from.Depth + 1

	name := spec
	if module != "" {
		name = module
	}

	switch {
	case depth > source.MaxIncludeDepth:
		p.messages.Report("INCLDEPTH", percent.Pos.Diag(), source.MaxIncludeDepth)
		p.in.stop()

		return

	case p.in.opener == nil && module != "":
		p.messages.Report("INCLLIBRARY", percent.Pos.Diag(), module, "no text libraries can be read here")
		p.in.stop()

		return

	case p.in.opener == nil:
		p.messages.Report("INCLOPEN", percent.Pos.Diag(), spec, "no %INCLUDE files can be read here")
		p.in.stop()

		return
	}

	var (
		f   *source.File
		err error
	)

	if module != "" {
		f, err = p.in.opener.OpenModule(module, from)
	} else {
		f, err = p.in.opener.OpenInclude(spec, from)
	}

	switch {
	case err == nil:
	case module == "":
		p.messages.Report("INCLOPEN", percent.Pos.Diag(), name, err.Error())
	case errors.Is(err, source.ErrNoModule):
		p.messages.Report("INCLMODULE", percent.Pos.Diag(), name)
	default:
		p.messages.Report("INCLLIBRARY", percent.Pos.Diag(), name, err.Error())
	}

	if err != nil {
		p.in.stop()

		return
	}

	at := percent.Pos
	f.Depth, f.From = depth, &at

	p.in.read(f)
}
