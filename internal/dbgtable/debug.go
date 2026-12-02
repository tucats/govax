package dbgtable

import (
	"fmt"
	"strings"
)

// Debug is what /DEBUG asks for, for both compilers (Decision 7): MACRO's
// directives for the debugger's records, and, with Symbols, the compiler's
// table. The zero value is the default, the compilers' and MACRO's own:
// traceback records alone.
type Debug struct {
	// Symbols is .ENABLE DEBUG: debugger records, and the table.
	Symbols bool

	// NoTraceback is .DISABLE TRACEBACK: no traceback records.
	NoTraceback bool
}

// debugKeywords are /DEBUG's keywords (VAX FORTRAN's and VAX-11 PL/I's,
// the 1983 manual's 3.2), each what it does to a setting.
var debugKeywords = map[string]func(*Debug){
	"ALL":         func(d *Debug) { *d = Debug{Symbols: true} },
	"NONE":        func(d *Debug) { *d = Debug{NoTraceback: true} },
	"SYMBOLS":     func(d *Debug) { d.Symbols = true },
	"NOSYMBOLS":   func(d *Debug) { d.Symbols = false },
	"TRACEBACK":   func(d *Debug) { d.NoTraceback = false },
	"NOTRACEBACK": func(d *Debug) { d.NoTraceback = true },
}

// With is the setting /DEBUG's keywords ask for. No keywords is /DEBUG alone, ALL. As
// with MACRO's /DEBUG, naming what's wanted means only that, so /DEBUG=SYMBOLS has no
// traceback records; a list of only NO forms takes those from the default (ours).
func (d Debug) With(keywords []string) (Debug, error) {
	if len(keywords) == 0 {
		keywords = []string{"ALL"}
	}

	// Two loops. The first decides where to start from: if any keyword
	// asks for something (isn't a NO form), start from nothing at all, so
	// that /DEBUG=SYMBOLS means symbols and nothing else. Otherwise d, the
	// receiver, is kept: a list such as /DEBUG=NOTRACEBACK only takes away
	// from it. d is a copy of the caller's value (the method has a value
	// receiver, not a pointer), so changing it here changes nothing of
	// theirs until it's returned.
	for _, word := range keywords {
		if !strings.HasPrefix(strings.ToUpper(word), "NO") {
			d = Debug{NoTraceback: true}

			break
		}
	}

	const list = "ALL, NONE, [NO]SYMBOLS, or [NO]TRACEBACK"

	// The second loop applies each keyword in the order given. A keyword
	// may be cut short (SYM for SYMBOLS), as DCL's are, while it stays one
	// keyword's start.
	for _, word := range keywords {
		apply, matches := findKeyword(word)

		switch matches {
		case 1:
			apply(&d)
		case 0:
			return d, fmt.Errorf("/DEBUG has no keyword %s; give %s", strings.ToUpper(word), list)
		default:
			return d, fmt.Errorf("/DEBUG's keyword %s is ambiguous; give %s", strings.ToUpper(word), list)
		}
	}

	return d, nil
}

// findKeyword finds the keyword word is, whole or cut short, and says how
// many it could be.
func findKeyword(word string) (func(*Debug), int) {
	word = strings.ToUpper(word)

	if found, ok := debugKeywords[word]; ok {
		return found, 1
	}

	var found func(*Debug)

	matches := 0

	for name, apply := range debugKeywords {
		if word != "" && strings.HasPrefix(name, word) {
			found = apply
			matches++
		}
	}

	return found, matches
}
