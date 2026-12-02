package debugger

import (
	"strings"

	"github.com/tucats/govax/internal/dbgsym"
)

// A PL/I program's lines (docs/planning/PHASE-132 - PLI compiler
// usability.md, subtask 11).
//
// A program compiled /DEBUG is assembled from the MACRO file the compiler
// wrote; the machine numbers such a module by its PL/I lines, as it does a
// FORTRAN program's (machine.numberFortranLines), each line's number the
// compilation's, every line read counted. So %LINE n, SET BREAK/LINE, SHOW
// CALLS's line column, TYPE, and a location's name count PL/I lines. A
// stop shows the PL/I line above the MACRO line it is at. STEP goes on to
// the next PL/I line, past the rest of this one's code wherever it is (a
// loop's test after its body, PHASE-132's A.4). A break at a routine stops
// after its prologue, at its first statement's code, when its static link
// and its parameters' addresses are in its frame.

// pliModule is the module the code at pc is in, if it is a PL/I program's
// with a table.
func (d *Debugger) pliModule(pc uint32) (*dbgsym.Program, *dbgsym.Module, bool) {
	prog := d.Machine.DebugProgramAt(pc)
	if prog == nil {
		return nil, nil, false
	}

	_, mod, ok := prog.LineAt(pc)
	if !ok || d.pliTable(mod) == nil {
		return nil, nil, false
	}

	return prog, mod, true
}

// pliLineAt is the PL/I line the code at pc came from.
func (d *Debugger) pliLineAt(pc uint32) (int, bool) {
	prog, _, ok := d.pliModule(pc)
	if !ok {
		return 0, false
	}

	l, _, ok := prog.LineAt(pc)

	return l.Line, ok
}

// showPLILine shows, above the MACRO line a stop is at, the PL/I line it
// came from.
func (d *Debugger) showPLILine(pc uint32) {
	prog, mod, ok := d.pliModule(pc)
	if !ok {
		return
	}

	l, _, ok := prog.LineAt(pc)
	if !ok {
		return
	}

	text := d.Machine.FortranLines(mod)[l.Line]
	d.Machine.Printf("PL/I line %d: %s\n", l.Line, strings.TrimSpace(expandTabs(text)))
}

// pliRoutineStart is where a break at a PL/I routine stops: the first code
// of the routine that isn't its PROCEDURE or BEGIN line's (its prologue),
// which is its first statement's. A routine whose body has no code is
// broken at as any routine is.
func (d *Debugger) pliRoutineStart(entry uint32) (uint32, bool) {
	prog := d.Machine.DebugProgramAt(entry)
	if prog == nil {
		return 0, false
	}

	routine, mod, ok := prog.RoutineAt(entry)
	if !ok {
		return 0, false
	}

	table := d.pliTable(mod)
	if table == nil || table.Routines[routine.Name] == nil {
		return 0, false
	}

	own := table.Routines[routine.Name].Line

	for _, l := range mod.Lines {
		if l.Address < entry || !routine.Contains(l.Address) || l.Line == own {
			continue
		}

		return l.Address, true
	}

	return 0, false
}
