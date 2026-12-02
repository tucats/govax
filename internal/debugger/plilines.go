package debugger

import (
	"slices"
	"strings"

	"github.com/tucats/govax/internal/dbgsym"
	"github.com/tucats/govax/internal/dbgtable"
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

// pliRoutineAddress is the entry of the PL/I routine a name means: a
// procedure's or a begin block's name as PL/I names it (INNER, BEGIN%16;
// docs/planning/PHASE-135 - Errata.md, subtask 15), so SET BREAK, SET
// TRACE, EXAMINE/SOURCE, and the rest take a routine as a PL/I program
// names it. A path names the blocks around it, MODULE\OUTER\INNER, the
// module's name first and optional; under SET LANGUAGE PLI the parts may
// be joined by periods too (DBGP.INNER), when no variable has the name. A
// name more than one block has is the one PL/I's own scope rule would find
// from the scope the debugger is in (the block, or a block it is inside,
// or one contained in either), else one in the scope's module, else the
// first in the image (govax's rule: VMS's for a name two modules share is
// unconfirmed).
func (d *Debugger) pliRoutineAddress(text string) (uint32, bool) {
	text = strings.ToUpper(strings.TrimSpace(text))
	if text == "" {
		return 0, false
	}

	split := func(r rune) bool { return r == '\\' || (r == '.' && d.Machine.FieldDots) }
	parts := strings.FieldsFunc(text, split)

	type found struct {
		block *dbgtable.PLIBlock
		table *dbgtable.PLITable
		mod   *dbgsym.Module
	}

	var matches []found

	for _, prog := range d.Machine.DebugPrograms() {
		for _, mod := range prog.Modules {
			table := d.pliTable(mod)
			if table == nil {
				continue
			}

			for _, b := range table.Routines {
				if pliBlockPath(table, b, mod.Name, parts) {
					matches = append(matches, found{b, table, mod})
				}
			}
		}
	}

	if len(matches) == 0 {
		return 0, false
	}

	// The matches in a stable order, so the last rule's "first" is the
	// same from one run to the next.
	slices.SortFunc(matches, func(a, b found) int {
		return strings.Compare(a.mod.Name+" "+a.block.Name, b.mod.Name+" "+b.block.Name)
	})

	best := matches[0]

	if s, ok := d.pliStartScope(""); ok {
		visible := map[string]bool{}

		for b := s.block; b != nil; b = s.table.Routines[b.Parent] {
			visible[b.Name] = true
		}

		inModule := -1

		for i, m := range matches {
			if m.mod != s.mod {
				continue
			}

			if visible[m.block.Name] || visible[m.block.Parent] {
				best, inModule = m, -2

				break
			}

			if inModule == -1 {
				inModule = i
			}
		}

		if inModule >= 0 {
			best = matches[inModule]
		}
	}

	sym, ok := best.mod.Symbols.Get(best.block.Name)
	if !ok {
		return 0, false
	}

	return sym.Value, true
}

// pliBlockPath reports whether parts name block b of module: its PL/I name
// last, the blocks around it, innermost last, before it, and the module's
// name, if given, first.
func pliBlockPath(table *dbgtable.PLITable, b *dbgtable.PLIBlock, module string, parts []string) bool {
	i := len(parts) - 1
	if !strings.EqualFold(b.PLIName, parts[i]) {
		return false
	}

	for i--; i >= 0; i-- {
		b = table.Routines[b.Parent]
		if b == nil || !strings.EqualFold(b.PLIName, parts[i]) {
			break
		}
	}

	// Every part a block's, or the first the module's name.
	return i < 0 || (i == 0 && strings.EqualFold(module, parts[0]))
}
