package fortran

import (
	"strings"

	shared "github.com/tucats/govax/internal/dbgtable"
	"github.com/tucats/govax/internal/fortran/dbgtable"
	"github.com/tucats/govax/internal/macgen"
)

// Debug is what /DEBUG asks MACRO to write for the debugger (docs/planning/PHASE-85 - FORTRAN
// compiler usability.md). The compiler writes no debugger records itself (Phase 74's
// Decision 3): it says so in the MACRO file, so that a plain MACRO does as it's told.
// The zero value is the default, MACRO's own: traceback records alone. It and its
// keywords are the shared leaf's (internal/dbgtable), PL/I's /DEBUG taking the same.
type Debug = shared.Debug

// writeDebugDirectives writes the directives that say so, in the MACRO file's opening.
func writeDebugDirectives(d Debug, w *macgen.Writer) {
	if d.Symbols {
		w.Statement("", ".ENABLE", "DEBUG", "")
	}

	if d.NoTraceback {
		w.Statement("", ".DISABLE", "TRACEBACK", "")

		return
	}

	// With traceback records, the marker that has govax's MACRO number them by the
	// FORTRAN lines (dbgtable.TracebackMarker), a comment to any other MACRO.
	w.Comment(strings.TrimPrefix(dbgtable.TracebackMarker, "; "))
}
