package prep

import (
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
)

// input is where the preprocessor's tokens come from: the files of the
// compilation, each read (by the source pass and the lexer) only when the
// preprocessor reaches it, a file the command named after the one before
// it, an %INCLUDE file where its statement is obeyed. It hands out one
// token at a time, as if the files were one stream, and records every line
// read, in the order read, as it hands out the lines' tokens.
type input struct {
	opener   source.Opener
	messages *diag.List

	// files are the files the command named that haven't been read yet.
	files []*source.File

	// stack is the files being read: the command's file at the bottom, and
	// above it each %INCLUDE file the one below is including.
	stack []*frame

	// pushed are tokens put back to be handed out again, the last put
	// back first.
	pushed []lex.Token

	// lines are the lines read, in the order read.
	lines []*source.Line

	// eof is the end of the last file read, handed out once every file
	// has been: the parser's EOF token.
	eof lex.Token

	// stopped is set by a fatal message: nothing more is read.
	stopped bool

	// touched says, of each line a token was handed out from, how: used
	// (obeyed or handed on), passed over, or read as a procedure's
	// definition (listing.go). It is nil in a tokenInput, which records
	// nothing. passing and defining count the passers and definitions
	// reading now: while either is above 0, the tokens read are marked so.
	touched           map[*source.Line]touch
	passing, defining int

	// last is the line of the last token handed out from a file, for
	// LINE() (builtins.go).
	last *source.Line
}

// frame is one file being read: its tokens, the next one to hand out, and
// how many of its lines are recorded.
type frame struct {
	file    *source.File
	text    *source.Text
	tokens  []lex.Token
	next    int
	reached int
}

// tokenInput is an input that hands out tokens already read, which must
// end with an EOF token: a preprocessor procedure's body, while it runs.
// It records no lines.
func tokenInput(tokens []lex.Token) *input {
	return &input{stack: []*frame{{tokens: tokens}}}
}

// newInput makes the input of a compilation of files.
func newInput(files []*source.File, opener source.Opener, messages *diag.List) *input {
	return &input{opener: opener, messages: messages, files: files, touched: map[*source.Line]touch{}}
}

// read reads a file through the source pass and the lexer, and starts
// handing out its tokens.
func (in *input) read(f *source.File) {
	text := source.Read(f, in.messages)
	in.stack = append(in.stack, &frame{file: f, text: text, tokens: lex.Lex(text, in.messages)})
}

// next is the next token, or the EOF token once every file has been read
// (and every time after).
func (in *input) next() lex.Token {
	if n := len(in.pushed); n > 0 {
		t := in.pushed[n-1]
		in.pushed = in.pushed[:n-1]
		in.note(t)

		return t
	}

	for {
		if len(in.stack) == 0 {
			if in.stopped || len(in.files) == 0 {
				return in.eof
			}

			f := in.files[0]
			in.files = in.files[1:]
			f.Depth, f.From = 0, nil
			in.read(f)
		}

		top := in.stack[len(in.stack)-1]
		t := top.tokens[top.next]

		if t.Kind == lex.EOF {
			// The file is done: its last lines (comments, blank lines)
			// are read too, and reading goes back to the file that
			// included it, or on to the command's next file.
			if top.text != nil {
				in.reach(top, len(top.text.Lines))
			}

			in.eof = t
			in.stack = in.stack[:len(in.stack)-1]

			continue
		}

		top.next++

		if t.Pos.Line != nil {
			in.reach(top, t.Pos.Line.Number)
		}

		in.note(t)

		return t
	}
}

// note records how a token handed out from a file is being read, on its
// line, and that its line is the last read.
func (in *input) note(t lex.Token) {
	if in.touched == nil || t.Pos.Line == nil || t.Kind == lex.EOF {
		return
	}

	how := readUsed

	switch {
	case in.passing > 0 && in.defining > 0:
		how = readPassed | readDefined
	case in.passing > 0:
		how = readPassed
	case in.defining > 0:
		how = readDefined
	}

	in.touched[t.Pos.Line] |= how
	in.last = t.Pos.Line
}

// unread puts a token back, to be the next handed out.
func (in *input) unread(t lex.Token) {
	in.pushed = append(in.pushed, t)
}

// reach records the lines of a file being read up to and including line
// number last, those not yet recorded.
func (in *input) reach(fr *frame, last int) {
	if fr.text == nil {
		return
	}

	for fr.reached < last && fr.reached < len(fr.text.Lines) {
		line := fr.text.Lines[fr.reached]
		in.lines = append(in.lines, line)
		line.Listing = len(in.lines)
		fr.reached++
	}
}

// stop ends reading after a fatal message. Every line of the files being
// read is recorded, so that the lines up to the problem are all there.
func (in *input) stop() {
	for i := len(in.stack) - 1; i >= 0; i-- {
		if in.stack[i].text != nil {
			in.reach(in.stack[i], len(in.stack[i].text.Lines))
		}
	}

	in.stack, in.pushed, in.stopped = nil, nil, true
}
