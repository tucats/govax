package prep

import (
	"strings"

	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/parse"
)

// This file is a preprocessor procedure invoked from program text (the
// 1983 manual's 20.2.2 and 20.2.3.18; PHASE-122's A.7): an active
// procedure's name, with its arguments, is replaced by the value the
// procedure returns, lexed as program text (and rescanned if the name is
// active with RESCAN).
//
// The arguments are text: each is the program's characters between the
// delimiters, a comma or a right parenthesis outside balanced parentheses
// (so (Q(E,D), XYZ) is 'Q(E,D)' and 'XYZ'), with its leading and trailing
// blanks, scanned for replacement before it is passed (IBM's rule, which
// DIGITAL leaves out). Too many arguments are ignored, too few leave the
// parameters their types' initial values. A name with no list is invoked
// with no arguments. A procedure with the STATEMENT option takes keyword
// arguments after its positional ones, NAME(arg) each, and the reference
// ends at a semicolon, which is dropped.

// tokenSource is where an invocation's arguments are read from: the input,
// for a name the programmer wrote, or the rest of a value being rescanned,
// for a name a replacement made (whose arguments must be in that value,
// govax's choice).
type tokenSource interface {
	next() lex.Token
	unread(t lex.Token)
}

// sliceSource hands out a list of tokens, then EOF tokens.
type sliceSource struct {
	tokens []lex.Token
	i      int
	pushed []lex.Token
}

func (s *sliceSource) next() lex.Token {
	if n := len(s.pushed); n > 0 {
		t := s.pushed[n-1]
		s.pushed = s.pushed[:n-1]

		return t
	}

	if s.i < len(s.tokens) {
		s.i++

		return s.tokens[s.i-1]
	}

	return lex.Token{Kind: lex.EOF}
}

func (s *sliceSource) unread(t lex.Token) {
	s.pushed = append(s.pushed, t)
}

// peekAt is a source's next token, left to be read.
func peekAt(src tokenSource) lex.Token {
	t := src.next()
	src.unread(t)

	return t
}

// written is one argument as written: its tokens, and the delimiters
// before and after it, whose places say where its text starts and ends.
type written struct {
	open, close lex.Token
	tokens      []lex.Token
}

// invoke is the tokens an active procedure's name in program text stands
// for: its arguments read from src, the procedure run, and its value lexed
// (and rescanned). A call that fails stands for nothing.
func (e *expansion) invoke(pr *procedure, name lex.Token, depth int, src tokenSource) []lex.Token {
	args, last, ok := e.arguments(pr, name, depth, src)
	if !ok {
		return nil
	}

	// The tokens made stand at the whole invocation's place, its name
	// through its last token, so that an argument's text (gap) passes
	// over all of it.
	use := name
	if last.Source == name.Source && last.End > use.End {
		use.End = last.End
	}

	var (
		v    value
		good bool
	)

	guarded(func() {
		v = e.p.call(pr, args, name.Pos)
		good = true
	})

	if !good {
		return nil
	}

	tokens := e.p.valueTokens(v, pr.name, pr.at, lex.Procedure, use)
	if !pr.rescan {
		return tokens
	}

	return e.rescan(tokens, depth)
}

// arguments reads an invocation's arguments from src: a positional list if
// a ( follows the name, then for a STATEMENT procedure its keyword
// arguments through the semicolon. It returns them and the invocation's
// last token. A list that doesn't end is reported, and the invocation
// fails (ok false).
func (e *expansion) arguments(pr *procedure, name lex.Token, depth int, src tokenSource) ([]argument, lex.Token, bool) {
	p := e.p
	args := make([]argument, len(pr.params))
	last := name

	if peekAt(src).Kind == lex.LParen {
		list, end, ok := e.positional(src)
		if !ok {
			return nil, last, false
		}

		last = end

		for i, w := range list {
			if i < len(args) {
				args[i] = e.argument(w, depth)
			}
		}
	}

	if !pr.statement {
		return args, last, true
	}

	expanded := 0

	for {
		t := src.next()

		switch {
		case t.Kind == lex.Semi:
			return args, t, true

		case p.replaceable(t):
			// A keyword is scanned for replacement with the rest
			// (20.2.2's warning): an active name there is replaced, and
			// what it becomes read as keyword arguments.
			expanded++
			if expanded > maxDepth {
				p.messages.Report("PREPDEPTH", t.Pos.Diag(), "replacing "+t.Value, maxDepth, "replacements")
				skipStatement(src)

				return nil, last, false
			}

			made := e.expand(t, depth+1, src)
			for k := len(made) - 1; k >= 0; k-- {
				src.unread(made[k])
			}

		case t.Kind == lex.Ident && peekAt(src).Kind == lex.LParen:
			open := src.next()

			w, ok := e.balanced(open, src, true)
			if !ok {
				return nil, last, false
			}

			switch k := pr.param(t.Value); {
			case k < 0:
				p.messages.Report("PREPKEYWORD", t.Pos.Diag(), t.Value, pr.name, "names none of its parameters")
			case args[k].given:
				p.messages.Report("PREPKEYWORD", t.Pos.Diag(), t.Value, pr.name, "gives a parameter given already")
			default:
				args[k] = e.argument(w, depth)
			}

		default:
			if t.Kind == lex.EOF {
				src.unread(t)
			}

			p.messages.Report("EXPECTED", t.Pos.Diag(),
				"a keyword argument or the semicolon ending "+pr.name+"'s invocation", parse.Describe(t))

			if t.Kind != lex.EOF {
				skipStatement(src)
			}

			return nil, last, false
		}
	}
}

// skipStatement reads src through the next semicolon, or to its end.
func skipStatement(src tokenSource) {
	for {
		switch t := src.next(); t.Kind {
		case lex.Semi:
			return
		case lex.EOF:
			src.unread(t)

			return
		}
	}
}

// positional reads a positional argument list from src, from its (, and
// returns it and its ). An empty list, (), is no arguments.
func (e *expansion) positional(src tokenSource) ([]written, lex.Token, bool) {
	open := src.next()

	if peekAt(src).Kind == lex.RParen {
		return nil, src.next(), true
	}

	var list []written

	for {
		w, ok := e.balanced(open, src, false)
		if !ok {
			return nil, open, false
		}

		list = append(list, w)

		if w.close.Kind == lex.RParen {
			return list, w.close, true
		}

		open = w.close
	}
}

// balanced reads one argument from src, after the delimiter open: tokens
// up to a comma or right parenthesis outside balanced parentheses (in a
// keyword argument, keyword set, which is one argument, up to the right
// parenthesis).
// A semicolon or the text's end before it is EXPECTED, left to be read.
func (e *expansion) balanced(open lex.Token, src tokenSource, keyword bool) (written, bool) {
	w := written{open: open}
	nesting := 0

	for {
		t := src.next()

		switch {
		case t.Kind == lex.EOF, t.Kind == lex.Semi:
			src.unread(t)

			at := t
			if t.Kind == lex.EOF {
				at = endToken(append([]lex.Token{open}, w.tokens...))
			}

			e.p.messages.Report("EXPECTED", at.Pos.Diag(), "a closing parenthesis ending the arguments", parse.Describe(t))

			return w, false

		case t.Kind == lex.LParen:
			nesting++

		case t.Kind == lex.RParen && nesting > 0:
			nesting--

		case t.Kind == lex.RParen, t.Kind == lex.Comma && nesting == 0 && !keyword:
			w.close = t

			return w, true
		}

		w.tokens = append(w.tokens, t)
	}
}

// argument is a written argument's value: its tokens scanned for
// replacement, then its text, a CHARACTER string.
func (e *expansion) argument(w written, depth int) argument {
	at := w.open.Pos
	if len(w.tokens) > 0 {
		at = w.tokens[0].Pos
	}

	tokens := e.rescan(w.tokens, depth)

	var b strings.Builder

	prev := w.open

	for k, t := range tokens {
		b.WriteString(gap(prev, t, k > 0))
		b.WriteString(t.Text)
		prev = t
	}

	b.WriteString(gap(prev, w.close, false))

	return argument{v: charValue(b.String()), given: true, at: at}
}

// gap is the text between two tokens of an argument: the source's own
// characters if both stand in one file's text in order (a line end a
// blank; a comment is a blank already), else one blank between two of
// the argument's tokens (inner) and nothing beside a delimiter. A token a
// replacement made stands at its use's place, so the gap before the first
// such token and after the last is the source's too.
func gap(a, b lex.Token, inner bool) string {
	switch {
	case a.Source != nil && a.Source == b.Source && a.End <= b.Start:
		return strings.ReplaceAll(string(a.Source.Chars[a.End:b.Start]), "\n", " ")
	case inner:
		return " "
	}

	return ""
}
