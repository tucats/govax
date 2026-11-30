package prep

import (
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
// device and directory unless the name says otherwise (the Opener's
// business). Its tokens are handed out next, as if they stood in the
// statement's place, which may be anywhere, between statements or in the
// middle of one (the manual's Figure 7-1 includes the middle of a
// DECLARE). The second reads a module of a text library, which is subtask
// 7's work: for now it is NOTIMPL.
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

	if module != "" {
		p.messages.Report("NOTIMPL", percent.Pos.Diag(), "%INCLUDE of a text library module ("+module+")")

		return
	}

	p.include(spec, percent)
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

// include reads the file named spec, which the %INCLUDE statement whose %
// is percent names, so that its tokens are handed out next. A file that
// can't be read, or nesting too deep, is fatal: reading stops.
func (p *preprocessor) include(spec string, percent lex.Token) {
	from := percent.Source.File
	depth := from.Depth + 1

	switch {
	case depth > source.MaxIncludeDepth:
		p.messages.Report("INCLDEPTH", percent.Pos.Diag(), source.MaxIncludeDepth)
		p.in.stop()

		return

	case p.in.opener == nil:
		p.messages.Report("INCLOPEN", percent.Pos.Diag(), spec, "no %INCLUDE files can be read here")
		p.in.stop()

		return
	}

	f, err := p.in.opener.OpenInclude(spec, from)
	if err != nil {
		p.messages.Report("INCLOPEN", percent.Pos.Diag(), spec, err.Error())
		p.in.stop()

		return
	}

	at := percent.Pos
	f.Depth, f.From = depth, &at

	p.in.read(f)
}
