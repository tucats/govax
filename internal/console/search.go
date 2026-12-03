package console

import (
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/rms"
)

// bindSearch binds SEARCH (docs/planning/PHASE-139 - file selection
// qualifiers.md, subtask 10; internal/dclcmd/search.go) to d: its
// parameters and qualifiers as given, with the file selection qualifiers
// and /CONFIRM.
func bindSearch(g *dcl.Grammar, d *Dispatcher) {
	g.Bind("SEARCH", func(id int64, r *dcl.Result) error {
		selection, err := selectionQualifiers(verbScope(r), rms.DateCreated)
		if err != nil {
			return err
		}

		heading := ""
		if r.Present("HEADING") && !r.Defaulted("HEADING") {
			heading = "YES"
			if r.Negated("HEADING") {
				heading = "NO"
			}
		}

		opts := dclcmd.SearchOptions{
			Files:      nonEmpty(r.List("FILES")),
			Strings:    nonEmpty(r.List("STRINGS")),
			Exact:      r.Present("EXACT") && !r.Negated("EXACT"),
			Match:      r.Keyword("MATCH"),
			Heading:    heading,
			Numbers:    r.Present("NUMBERS") && !r.Negated("NUMBERS"),
			Window:     r.List("WINDOW"),
			HasWindow:  given(r, "WINDOW") && !r.Negated("WINDOW"),
			Remaining:  r.Present("REMAINING") && !r.Negated("REMAINING"),
			NoOutput:   r.Negated("OUTPUT"),
			Log:        r.Present("LOG") && !r.Negated("LOG"),
			NoWarnings: r.Negated("WARNINGS"),
			Format:     r.Keyword("FORMAT"),
			Selection:  selection,
		}

		// /OUTPUT with no file is SYS$OUTPUT, as with none (the
		// Dictionary).
		if r.Present("OUTPUT") && !r.Negated("OUTPUT") {
			opts.Output = r.String("OUTPUT")
		}

		return d.utilityStatus(d.Console.cmd().Search(opts), ssNormal)
	})
}
