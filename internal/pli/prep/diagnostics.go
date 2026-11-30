package prep

import (
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/parse"
	"github.com/tucats/govax/internal/pli/source"
)

// This file is the statements that speak to the programmer rather than
// change the text: the user's own messages, %INFORM, %WARN, %ERROR, and
// %FATAL (the 1983 manual's 20.2.3.9, 10, 14, 23; 3.5); the listing
// controls, %[NO]LIST_x, %PAGE, %TITLE, and %SBTTL (20.2.3.15 to 17, 21,
// 22), recorded for the listing (listing.go); and %DICTIONARY (20.2.3.6),
// which govax can't obey (NOCDD; PHASE-122's A.3).

// userSeverity is each user diagnostic statement's severity.
var userSeverity = map[string]diag.Severity{
	"INFORM": diag.Informational,
	"WARN":   diag.Warning,
	"ERROR":  diag.Error,
	"FATAL":  diag.Fatal,
}

// userStatement reports whether a word begins a user diagnostic statement.
func userStatement(word string) bool {
	_, ok := userSeverity[word]

	return ok
}

// userLength is how long a user's message may be: "A maximum of 64
// characters giving the text of the ... message to be displayed. Messages
// of more than 64 characters are truncated" (20.2.3.9). The cut is silent,
// as the manual says it is.
const userLength = 64

// userDiagnostic obeys the %INFORM, %WARN, %ERROR, or %FATAL statement
// whose % is percent and whose keyword is keyword:
//
//	%ERROR preprocessor-expression;
//
// The value, converted to CHARACTER and cut to 64 characters, is the text
// of a message at the statement, %PLIG-E-USERDIAG, text, of the statement's
// severity. It counts toward ERROR(), WARN(), or INFORM(), and in the
// compilation's summary as any message of its severity does; an %ERROR
// keeps the MACRO file from being written, as any error does (20.2.3.9's
// "increment the informational diagnostic count" is copied from %INFORM's
// section: PHASE-122's A.9). After a %FATAL's message the compilation ends
// (20.2.3.10). A statement whose expression fails gives no message of the
// user's, and the compilation goes on.
func (p *preprocessor) userDiagnostic(percent, keyword lex.Token) {
	tokens := p.statementRest()
	severity := userSeverity[keyword.Value]
	given := false

	guarded(func() {
		text := p.statementText(keyword, tokens)
		if len(text) > userLength {
			text = text[:userLength]
		}

		p.messages.ReportAs(severity, "USERDIAG", percent.Pos.Diag(), text)
		p.users[severity]++
		given = true
	})

	if given && severity == diag.Fatal {
		p.fatal()
	}
}

// statementText is the value of a statement's one expression, whose
// tokens (through its semicolon) are tokens, converted to CHARACTER: a
// user's message, a title. keyword is the statement's keyword, where a
// missing expression is reported.
func (p *preprocessor) statementText(keyword lex.Token, tokens []lex.Token) string {
	if len(tokens) == 0 || tokens[0].Kind == lex.Semi {
		at := endToken([]lex.Token{keyword})
		if len(tokens) > 0 {
			at = tokens[0]
		}

		p.fail("EXPECTED", at.Pos, "an expression", parse.Describe(at))
	}

	e, rest := p.expression(tokens)
	p.endOfStatement(rest, tokens)

	return p.convert(p.eval(e), Character, e.Position()).s
}

// fatal ends the compilation after a fatal message of the user's: nothing
// more is read, and every procedure running ends quietly, as at
// PREPSTEPS, none to run again.
func (p *preprocessor) fatal() {
	p.files.stop()

	if p.proc != nil {
		p.runaway, p.exhausted = true, true

		panic(failed{})
	}
}

// listingControls are the listing control statements (20.2.3.15 to 17,
// 21, 22), which a procedure's body can't hold (refusedInProcedure).
var listingControls = setOf(
	"LIST_ALL", "NOLIST_ALL", "LIST_DICTIONARY", "NOLIST_DICTIONARY",
	"LIST_INCLUDE", "NOLIST_INCLUDE", "LIST_MACHINE", "NOLIST_MACHINE",
	"LIST_SOURCE", "NOLIST_SOURCE", "PAGE", "TITLE", "SBTTL",
)

// listingControl obeys the listing control statement whose % is percent
// and whose keyword is keyword, recording it for the listing (Control):
//
//	%LIST_INCLUDE;   %PAGE;   %TITLE preprocessor-expression;
//
// %TITLE's and %SBTTL's expression is converted to CHARACTER and cut to
// 30 characters, silently as the manual says. The manual shows them with
// no semicolon, but every preprocessor statement ends with one (20.2.3),
// so these do too (PHASE-122's A.3). A statement with a mistake records
// nothing.
func (p *preprocessor) listingControl(percent, keyword lex.Token) {
	tokens := p.statementRest()
	c := Control{Statement: keyword.Value, At: percent.Pos, End: p.files.last}

	if keyword.IsAny("TITLE", "SBTTL") {
		good := false

		guarded(func() {
			c.Text = p.statementText(keyword, tokens)
			good = true
		})

		if !good {
			return
		}

		if len(c.Text) > titleLength {
			c.Text = c.Text[:titleLength]
		}
	} else if !p.semicolonOnly(keyword, tokens) {
		return
	}

	p.controls = append(p.controls, c)
}

// semicolonOnly checks that a statement of one word, keyword, has nothing
// after it but its semicolon (tokens).
func (p *preprocessor) semicolonOnly(keyword lex.Token, tokens []lex.Token) bool {
	switch {
	case len(tokens) == 0:
		p.messages.Report("EXPECTED", endToken([]lex.Token{keyword}).Pos.Diag(), "a semicolon", "the end of the program")
	case len(tokens) > 1:
		p.messages.Report("EXPECTED", tokens[0].Pos.Diag(), "a semicolon", parse.Describe(tokens[0]))
	default:
		return true
	}

	return false
}

// builtinCount is ERROR(), WARN(), or INFORM(): how many of the user's own
// messages of a severity were given so far (Table 20-2: "Count of
// user-generated diagnostic error messages"; the review's question 10).
func builtinCount(s diag.Severity) func(p *preprocessor, pos source.Pos, args []value) value {
	return func(p *preprocessor, _ source.Pos, _ []value) value {
		return fixedValue(int64(p.users[s]))
	}
}

// builtinLINE is LINE(): the number, in its file, of the line the
// compilation's text has been read to when it is computed. For an
// assignment or any statement whose expression is read whole before it is
// computed, that is the line of the statement's semicolon (Table 20-2:
// the line "containing the end of the statement"); for an %IF's test,
// the line of its THEN; in a procedure, the line the statement or
// invocation that called it has been read to (PHASE-122's A.9,
// unconfirmed).
func builtinLINE(p *preprocessor, _ source.Pos, _ []value) value {
	if p.files.last == nil {
		return fixedValue(0)
	}

	return fixedValue(int64(p.files.last.Number))
}

// builtinVARIANT is VARIANT(): /VARIANT's value, "" without it (20.2.4.4).
func builtinVARIANT(p *preprocessor, _ source.Pos, _ []value) value {
	return charValue(p.variant)
}
