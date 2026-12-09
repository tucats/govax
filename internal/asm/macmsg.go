package asm

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file says how a listing shows the errors and warnings govax
// reports: as real MACRO reports the same problem, in its own words. A
// message line is "%MACRO-s-IDENT, text", where IDENT is MACRO's
// identifier for the message and text MACRO's text for it, as the probe's
// listing shows them (testdata/mar/list/vax/errors.lis):
//
//	%MACRO-W-DATATRUNC, Data truncation error
//	%MACRO-E-MULDEFLBL, Multiple definition of label   !
//
// The text is MACRO's message definition (vmsdef.Messages, facility
// MACRO) with its first letter capitalized. Most messages end with a "!"
// under the column where MACRO found the problem; the ones it finds only
// once a value is known (macroNoColumn) don't.
//
// govax's terminal messages are unchanged: they're govax's own (VAX-E-
// DATARANGE and so on), with the line they were on.

// macroIdents is MACRO's message for each of govax's assembler errors, as
// far as one fits. The probe settles the ones it raised; the others are
// the MACRO message whose definition describes the same problem. An error
// with none here is listed in govax's own words (macroMessageLine).
var macroIdents = map[uint32]string{
	vmserrors.GOVAX_ABSDATA:       "ABSDATA",
	vmserrors.GOVAX_ALIGNPSECT:    "ALIGNXCEED",
	vmserrors.GOVAX_ALIGNZERO:     "INVALIGN",
	vmserrors.GOVAX_BADCHARLIT:    "ILLASCARG",
	vmserrors.GOVAX_BADCOND:       "ILLIFCOND",
	vmserrors.GOVAX_BADDECIMAL:    "ILLEXPR",
	vmserrors.GOVAX_BADDIGIT:      "ILLEXPR",
	vmserrors.GOVAX_BADFLOAT:      "FLTPNTSYNX",
	vmserrors.GOVAX_BADFORMAL:     "ILLMACARGN",
	vmserrors.GOVAX_BADHEX:        "ILLEXPR",
	vmserrors.GOVAX_BADIMMLIT:     "OPRNDSYNX",
	vmserrors.GOVAX_BADMASK:       "ILLMASKBIT",
	vmserrors.GOVAX_BADMASKENTRY:  "ILLMASKBIT",
	vmserrors.GOVAX_BADMODE:       "ILLMODE",
	vmserrors.GOVAX_BADOPCODE:     "UNRECSTMT",
	vmserrors.GOVAX_BADOPERANDS:   "NOTENUFOPR",
	vmserrors.GOVAX_BADOPERATOR:   "BADLEXARG",
	vmserrors.GOVAX_BADPACKED:     "NOTDECSTRG",
	vmserrors.GOVAX_BADREG:        "REGOPSYNX",
	vmserrors.GOVAX_BADSHORTFLOAT: "FLTPNTSYNX",
	vmserrors.GOVAX_BADSHORTLIT:   "OPRNDSYNX",
	vmserrors.GOVAX_BADSTRING:     "ILLASCARG",
	vmserrors.GOVAX_BRANCHRANGE:   "BRDESTRANG",
	vmserrors.GOVAX_CHARTOOLONG:   "ASCTOOLONG",
	vmserrors.GOVAX_CONDDEPTH:     "IFLEVLXCED",
	vmserrors.GOVAX_DATARANGE:     "DATATRUNC",
	vmserrors.GOVAX_DIRSYNX:       "DIRSYNX",
	vmserrors.GOVAX_DATALSTSYN:    "DATALSTSYN",
	vmserrors.GOVAX_ADRLSTSYNX:    "ADRLSTSYNX",
	vmserrors.GOVAX_DIVZERO:       "DIVBYZERO",
	vmserrors.GOVAX_DIVZEROWARN:   "DIVBYZERO",
	vmserrors.GOVAX_DUPSYM:        "MULDEFLBL",
	vmserrors.GOVAX_SYMDCLEXTR:    "SYMDCLEXTR",
	vmserrors.GOVAX_SYMDEFINMO:    "SYMDEFINMO",
	vmserrors.GOVAX_ENDMNAME:      "ENDWRNGMAC",
	vmserrors.GOVAX_ENTRYMASK:     "ILLMASKBIT",
	vmserrors.GOVAX_FLOATHERE:     "FLTPNTSYNX",
	vmserrors.GOVAX_FLOATRANGE:    "FLTPNTSYNX",
	vmserrors.GOVAX_FWDBYTE:       "DATATRUNC",
	vmserrors.GOVAX_FWDOPERATOR:   "ILLEXPR",
	vmserrors.GOVAX_FWDWORD:       "DATATRUNC",
	vmserrors.GOVAX_GENERR:        "GENERR",
	vmserrors.GOVAX_GENWRN:        "GENWRN",
	vmserrors.GOVAX_ILLEXPR:       "ILLEXPR",
	vmserrors.GOVAX_ILLSYMLEN:     "ILLSYMLEN",
	vmserrors.GOVAX_INCOMPLETENUM: "ILLEXPR",
	vmserrors.GOVAX_INDEXBASE:     "ILLINDXREG",
	vmserrors.GOVAX_INDEXNEST:     "MAYNOTINDX",
	vmserrors.GOVAX_LIBRARY:       "MLBOPNERR",
	vmserrors.GOVAX_LIBREAD:       "MACLBFMTER",
	vmserrors.GOVAX_MACRONAME:     "ILLMACNAM",
	vmserrors.GOVAX_MISSINGEND:    "MISSINGEND",
	vmserrors.GOVAX_MODEACCESS:    "ILLMODE",
	vmserrors.GOVAX_NEEDHASH:      "OPRNDSYNX",
	vmserrors.GOVAX_NOCLOSE:       "UNTERMARG",
	vmserrors.GOVAX_NOCOND:        "NOTINANIF",
	vmserrors.GOVAX_NOENDC:        "UNTERMCOND",
	vmserrors.GOVAX_NOTINDEF:      "NOTINMACRO",
	vmserrors.GOVAX_NOTINMACRO:    "NOTINMACRO",
	vmserrors.GOVAX_NOTINREPEAT:   "NOTINMACRO",
	vmserrors.GOVAX_NOTMACRO:      "UNRECSTMT",
	vmserrors.GOVAX_OUTOFPHASE:    "SYMOUTPHAS",
	vmserrors.GOVAX_PCREGISTER:    "ILLREGHERE",
	vmserrors.GOVAX_PSECTATTR:     "NOTPSECOPT",
	vmserrors.GOVAX_PSECTCONFLICT: "PSECOPCNFL",
	vmserrors.GOVAX_RELEXPR:       "SYMNOTABS",
	vmserrors.GOVAX_SHORTRANGE:    "DATATRUNC",
	vmserrors.GOVAX_TOOMANYPSECTS: "TOOMNYPSEC",
	vmserrors.GOVAX_TOOMNYARGS:    "TOOMNYARGS",
	vmserrors.GOVAX_UNDEFMACRO:    "CANTLOCMAC",
	vmserrors.GOVAX_UNDEFSYM:      "UNDEFSYM",
	vmserrors.GOVAX_UNTERMCHAR:    "UNTERMARG",
}

// macroWarnings are MACRO's messages of warning severity (W), from
// MACRO's message definitions; the rest are errors (E). The severity
// letter is only what the message line shows: whether the summary counts
// a message as an error or a warning is govax's own choice, made where
// it's reported (real MACRO counts DATATRUNC as an error, errors.lis's
// summary shows).
var macroWarnings = map[string]bool{
	"ABSDATA":    true,
	"DATATRUNC":  true,
	"DIVBYZERO":  true,
	"EXPOVR32":   true,
	"GENWRN":     true,
	"ILLSYMLEN":  true,
	"MISSINGEND": true,
}

// macroNoColumn are the messages real MACRO lists without a "!": the
// ones it finds in its second pass, once values are known.
var macroNoColumn = map[string]bool{
	"BRDESTRANG": true,
	"DATATRUNC":  true,
	"GENERR":     true,
	"GENWRN":     true,
	"SYMOUTPHAS": true,
}

// macroTexts is MACRO's message text for each of its identifiers.
var macroTexts = func() map[string]string {
	texts := map[string]string{}

	for _, m := range vmsdef.Messages {
		if m.Facility == "MACRO" {
			texts[m.Ident] = m.Text
		}
	}

	return texts
}()

// macroMessage is a note as real MACRO reports it: its message line,
// without the "!", and whether a "!" marks the column.
type macroMessage struct {
	text   string
	column bool
}

// macroMessageFor returns how real MACRO reports the note n of line l.
func (l *listLine) macroMessageFor(n listNote) macroMessage {
	e, ok := innermostError(n.err)
	if !ok {
		return macroMessage{text: "%" + n.err.Error()}
	}

	ident := l.macroIdent(e)
	text, known := macroTexts[ident]

	if ident == "" || !known {
		return macroMessage{text: "%" + e.Error()}
	}

	severity := "E"
	if macroWarnings[ident] {
		severity = "W"
	}

	switch ident {
	case "GENERR", "GENWRN":
		// The directive's own message follows MACRO's words, as it was
		// written ("Generated ERROR:  ERRORS: a message").
		if len(e.Arguments) > 0 {
			if s, ok := e.Arguments[0].(string); ok {
				text += s
			}
		}

	default:
		// A message that names what it's about ("undefined symbol
		// !AD") is cut before the name, which govax's error may not
		// carry in the same form.
		if k := strings.IndexByte(text, '!'); k >= 0 {
			text = strings.TrimRight(text[:k], " ")
		}
	}

	if text != "" {
		text = strings.ToUpper(text[:1]) + text[1:]
	}

	return macroMessage{
		text:   "%MACRO-" + severity + "-" + ident + ", " + text,
		column: !macroNoColumn[ident] && n.column >= 0,
	}
}

// macroIdent returns MACRO's identifier for e, an error of l's
// statement, or "" if it has none. A few of govax's errors are more than
// one of MACRO's, told apart by the statement: unexpected text after an
// instruction's operands is one operand too many, and a bad keyword is a
// bad listing option in a listing directive.
func (l *listLine) macroIdent(e vmserrors.VMSError) string {
	switch e.Status {
	case vmserrors.GOVAX_EXTRATEXT:
		if l.instruction {
			return "TOOMNYOPND"
		}

		return "DIRSYNX"

	case vmserrors.GOVAX_BADKEYWORD:
		switch l.op {
		case ".SHOW", ".NOSHOW", ".LIST", ".NLIST":
			return "NOTLGLISOP"
		case ".ENABLE", ".DISABLE", ".DSABL", ".ENABL":
			return "NOTENABOPT"
		}

		return "DIRSYNX"

	case vmserrors.GOVAX_PSECTSTACK:
		if len(e.Arguments) > 0 && e.Arguments[0] == "empty" {
			return "PSECBUFUND"
		}

		return "PSECBUFOVF"
	}

	return macroIdents[e.Status]
}

// innermostError returns the VMS error err reports: the error an
// instruction's operand raised, rather than the error that names the
// operand (GOVAX-E-OPERANDERR), and the error itself rather than the
// source stack's location.
func innermostError(err error) (vmserrors.VMSError, bool) {
	var e vmserrors.VMSError
	if !errors.As(err, &e) {
		return e, false
	}

	for e.Status == vmserrors.GOVAX_OPERANDERR {
		var inner vmserrors.VMSError
		if e.Cause == nil || !errors.As(e.Cause, &inner) {
			break
		}

		e = inner
	}

	return e, true
}
