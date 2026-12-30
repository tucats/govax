package dclshell

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/vmserrors"
)

// The lexical functions on logical names and messages (docs/planning/PHASE-50 -
// DCL command procedures.md, subtask 14; the User's Manual, 15.3 and
// 15.5): F$TRNLNM, F$LOGICAL, and F$MESSAGE. Logical names are the
// console process's (Console.Logicals), translated as $TRNLNM translates
// them (lnm.Database.Translate).

// trnlnmModes are F$TRNLNM's access-mode keywords: a translation sees
// names at that mode and more privileged ones.
var trnlnmModes = map[string]lnm.Mode{
	"USER":       lnm.User,
	"SUPERVISOR": lnm.Supervisor,
	"EXECUTIVE":  lnm.Executive,
	"KERNEL":     lnm.Kernel,
}

// accessModeNames are the access modes as F$TRNLNM's ACCESS_MODE writes them.
var accessModeNames = map[lnm.Mode]string{
	lnm.User:       "USER",
	lnm.Supervisor: "SUPERVISOR",
	lnm.Executive:  "EXECUTIVE",
	lnm.Kernel:     "KERNEL",
}

// trnlnmCases are F$TRNLNM's case keywords: the attributes each gives
// the translation. INTERLOCKED and NONINTERLOCKED (whether to wait for
// a cluster-wide change) mean nothing on one node.
var trnlnmCases = map[string]uint32{
	"CASE_BLIND":     lnm.AttrCaseBlind,
	"CASE_SENSITIVE": 0,
	"INTERLOCKED":    0,
	"NONINTERLOCKED": 0,
}

// trnlnmItems are F$TRNLNM's item keywords: what each returns about the
// logical name e, found, and its equivalence string number index (eqv,
// nil when it has none at that index).
var trnlnmItems = map[string]func(e *lnm.Entry, eqv *lnm.Equivalence) dclValue{
	"ACCESS_MODE": func(e *lnm.Entry, _ *lnm.Equivalence) dclValue { return dclString(accessModeNames[e.Mode]) },
	"CONCEALED":   func(_ *lnm.Entry, eqv *lnm.Equivalence) dclValue { return dclTrueFalse(eqvHas(eqv, lnm.AttrConcealed)) },
	"CONFINE":     func(e *lnm.Entry, _ *lnm.Equivalence) dclValue { return dclTrueFalse(e.Attrs&lnm.AttrConfine != 0) },
	"CRELOG":      func(e *lnm.Entry, _ *lnm.Equivalence) dclValue { return dclTrueFalse(e.Attrs&lnm.AttrCrelog != 0) },
	// LENGTH counts a process-permanent file string's prefix, which VALUE
	// leaves out (VMS 7.1, testdata/ppf71: 17 for "_SIMVAX$OPA0:", whose
	// VALUE is 13 long), so DCL never holds the prefix.
	"LENGTH": func(_ *lnm.Entry, eqv *lnm.Equivalence) dclValue {
		if eqv == nil {
			return dclInteger(0)
		}

		return dclInteger(int32(len(eqv.Value)))
	},
	"MAX_INDEX":  func(e *lnm.Entry, _ *lnm.Equivalence) dclValue { return dclInteger(int32(len(e.Equivalences) - 1)) },
	"NO_ALIAS":   func(e *lnm.Entry, _ *lnm.Equivalence) dclValue { return dclTrueFalse(e.Attrs&lnm.AttrNoAlias != 0) },
	"TABLE":      func(e *lnm.Entry, _ *lnm.Equivalence) dclValue { return dclTrueFalse(e.IsTable()) },
	"TABLE_NAME": func(e *lnm.Entry, _ *lnm.Equivalence) dclValue { return dclString(e.Table.Name) },
	"TERMINAL":   func(_ *lnm.Entry, eqv *lnm.Equivalence) dclValue { return dclTrueFalse(eqvHas(eqv, lnm.AttrTerminal)) },
	"VALUE": func(_ *lnm.Entry, eqv *lnm.Equivalence) dclValue {
		if eqv == nil {
			return dclString("")
		}

		return dclString(lnm.DisplayValue(eqv.Value))
	},
}

// eqvHas reports whether eqv, if there is one, has the attribute attr.
func eqvHas(eqv *lnm.Equivalence, attr uint32) bool {
	return eqv != nil && eqv.Attrs&attr != 0
}

// lexTrnlnm is F$TRNLNM(logical-name [,table] [,index] [,mode] [,case]
// [,item]): the logical name's equivalence string number index (0 if
// not given), or the item asked for (trnlnmItems), looked up in table
// (LNM$DCL_LOGICAL if not given: the process, job, group, and system
// tables) at mode (USER if not given), without regard to case unless
// CASE_SENSITIVE is given (15.5). A name that isn't there, in a table
// that isn't, is "", whatever the item.
func lexTrnlnm(e *dclExpression, args []lexicalArg) (dclValue, error) {
	item := trnlnmItems["VALUE"]

	if args[5].present {
		v, _, err := lexicalKeyword(trnlnmItems, args[5])
		if err != nil {
			return dclValue{}, err
		}

		item = v
	}

	mode := lnm.User

	if args[3].present {
		m, _, err := lexicalKeyword(trnlnmModes, args[3])
		if err != nil {
			return dclValue{}, err
		}

		mode = m
	}

	attr := lnm.AttrCaseBlind

	if args[4].present {
		attr = 0

		for _, key := range lexicalKeywords(args[4]) {
			a, _, err := lexicalKeyword(trnlnmCases, lexicalArg{value: dclString(key)})
			if err != nil {
				return dclValue{}, err
			}

			attr |= a
		}
	}

	table := "LNM$DCL_LOGICAL"
	if args[1].present {
		table = strings.TrimSpace(args[1].str())
	}

	// $TRNLNM's lookup, passing over the tables the process may not read:
	// a name only such a table could have had is %SYSTEM-F-NOPRIV, as
	// VMS 7.1's F$TRNLNM said (testdata/priv94's PRIV94_PT); any other
	// failure is no translation.
	// Before INITIALIZE/MEMORY there's no process to ask (STARTUP.COM's
	// first lines), and every table is read.
	translate := e.console.Logicals.Translate
	if e.console.RTL != nil {
		translate = e.console.RTL.TranslateName
	}

	entry, err := translate(table, args[0].str(), mode, attr)
	if err != nil {
		var ve vmserrors.VMSError
		if errors.As(err, &ve) && ve.Status == vmserrors.SS_NOPRIV {
			return dclValue{}, err
		}

		return dclString(""), nil
	}

	var eqv *lnm.Equivalence

	if index := int(args[2].int()); index >= 0 && index < len(entry.Equivalences) {
		eqv = &entry.Equivalences[index]
	}

	return item(entry, eqv), nil
}

// lexLogical is F$LOGICAL(logical-name): the logical name's first
// equivalence string, from the process, job, group, and system tables,
// or "" (15.5: F$TRNLNM supersedes it). A process-permanent file's
// string loses its prefix, as F$TRNLNM's does (unconfirmed for
// F$LOGICAL).
func lexLogical(e *dclExpression, args []lexicalArg) (dclValue, error) {
	entry, err := e.console.Logicals.Translate(lnm.FileDevName, strings.ToUpper(args[0].str()), lnm.User, 0)
	if err != nil || len(entry.Equivalences) == 0 {
		return dclString(""), nil //nolint:nilerr // no such name: ""
	}

	return dclString(lnm.DisplayValue(entry.Equivalences[0].Value)), nil
}

// lexMessage is F$MESSAGE(status-code [,message-component-list]): the
// system message for a condition value, with its leading "%". The list
// names the components wanted, FACILITY, SEVERITY, IDENT, and TEXT;
// with none, or an empty list, the whole message is returned. The
// components of the message's code are joined by hyphens after a "%",
// and the text follows them after a comma and a blank; the text alone
// has no "%" (the DCL Dictionary; VMS 7.1, testdata/dcl211's X01). A
// keyword that isn't one of the four is CLI_IVKEYW.
func lexMessage(e *dclExpression, args []lexicalArg) (dclValue, error) {
	facility, severity, ident, text := messageParts(e.console.RTL, uint32(args[0].int()))

	want := map[string]bool{}

	for _, key := range lexicalKeywords(args[1]) {
		switch key {
		case "FACILITY", "SEVERITY", "IDENT", "TEXT":
			want[key] = true
		default:
			return dclValue{}, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, key)
		}
	}

	if len(want) == 0 {
		want = map[string]bool{"FACILITY": true, "SEVERITY": true, "IDENT": true, "TEXT": true}
	}

	var code []string

	for _, part := range []struct{ key, value string }{{"FACILITY", facility}, {"SEVERITY", severity}, {"IDENT", ident}} {
		if want[part.key] {
			code = append(code, part.value)
		}
	}

	switch {
	case len(code) == 0:
		return dclString(text), nil
	case want["TEXT"]:
		return dclString("%" + strings.Join(code, "-") + ", " + text), nil
	}

	return dclString("%" + strings.Join(code, "-")), nil
}
