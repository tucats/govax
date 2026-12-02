package listing

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/pli/diag"
)

// Show is what /SHOW asks for: the 1983 manual's Table 3-1. Each option is
// independent: naming one leaves the others as they were. Every option but
// TERMINAL needs /LIST to mean anything.
type Show struct {
	// Source is the source program's lines (SOURCE, on by default).
	Source bool

	// Include is the lines of %INCLUDE files and modules (INCLUDE).
	Include bool

	// Map is the storage map (MAP).
	Map bool

	// Terminal is the compiler's messages on SYS$OUTPUT (TERMINAL, on by
	// default). With /SHOW=NOTERMINAL they are only in the listing.
	Terminal bool

	// Dictionary is CDD records' translations (DICTIONARY). govax has no
	// CDD, so it is accepted and does nothing.
	Dictionary bool

	// Statistics is the compilation's statistics, at the listing's end
	// (STATISTICS).
	Statistics bool

	// Trace and Expansion are the preprocessor's replacements under the
	// lines that use them: each step (TRACE) and the final text
	// (EXPANSION).
	Trace, Expansion bool
}

// DefaultShow is what a listing holds with no /SHOW: SOURCE and TERMINAL.
func DefaultShow() Show {
	return Show{Source: true, Terminal: true}
}

// showOption is one of /SHOW's options: how to set it.
type showOption func(*Show, bool)

// showOptions are /SHOW's options but ALL and NONE, each with a NO form.
var showOptions = map[string]showOption{
	"SOURCE":     func(s *Show, on bool) { s.Source = on },
	"INCLUDE":    func(s *Show, on bool) { s.Include = on },
	"MAP":        func(s *Show, on bool) { s.Map = on },
	"TERMINAL":   func(s *Show, on bool) { s.Terminal = on },
	"DICTIONARY": func(s *Show, on bool) { s.Dictionary = on },
	"STATISTICS": func(s *Show, on bool) { s.Statistics = on },
	"TRACE":      func(s *Show, on bool) { s.Trace = on },
	"EXPANSION":  func(s *Show, on bool) { s.Expansion = on },
}

// showKeywords are every keyword /SHOW takes, each what it does.
var showKeywords = func() map[string]func(*Show) {
	keywords := map[string]func(*Show){
		"ALL":  func(s *Show) { all(s, true) },
		"NONE": func(s *Show) { all(s, false) },
	}

	for name, set := range showOptions {
		keywords[name] = func(s *Show) { set(s, true) }
		keywords["NO"+name] = func(s *Show) { set(s, false) }
	}

	return keywords
}()

// all sets every option on or off.
func all(s *Show, on bool) {
	for _, set := range showOptions {
		set(s, on)
	}
}

// showChoices is what an error message says /SHOW takes.
const showChoices = "ALL, NONE, [NO]DICTIONARY, [NO]EXPANSION, [NO]INCLUDE, [NO]MAP, " +
	"[NO]SOURCE, [NO]STATISTICS, [NO]TERMINAL, or [NO]TRACE"

// With is the setting with /SHOW's keywords applied in order. No keywords
// is /SHOW alone, ALL. A keyword may be cut short while it stays one
// keyword's start.
func (s Show) With(keywords []string) (Show, error) {
	if len(keywords) == 0 {
		keywords = []string{"ALL"}
	}

	for _, word := range keywords {
		apply, matches := diag.FindKeyword(showKeywords, word)

		switch matches {
		case 0:
			return s, fmt.Errorf("/SHOW has no keyword %s; give %s", strings.ToUpper(word), showChoices)
		case 1:
			apply(&s)
		default:
			return s, fmt.Errorf("/SHOW's keyword %s is ambiguous; give %s", strings.ToUpper(word), showChoices)
		}
	}

	return s, nil
}
