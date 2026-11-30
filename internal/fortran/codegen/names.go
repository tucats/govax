package codegen

import "github.com/tucats/govax/internal/macgen"

// namer makes the MACRO symbols of one module (Decision 10 of
// docs/planning/PHASE-74 - FORTRAN plan.md), by macgen.Names' rule, which the
// PL/I compiler shares: everything a routine owns is named by the routine's
// name, a period, and its own name (SQUARES.I for the variable I,
// SQUARES.L10 for the statement labeled 10, SQUARES.$C1 for a DO loop's
// count), with a numbered form past MACRO's 31 characters
// (A_VERY_LONG_ROUTINE_NAME.$N1), which the storage map lists. What is
// FORTRAN's own is the common blocks' bases and internal procedures' names.
type namer struct {
	macgen.Names

	// bases are the symbols of the file's common blocks' first bytes, by
	// program section.
	bases map[string]string
}

// base is the symbol of the first byte of the common block in the program
// section psect: BLK1.$BASE, named like the things a routine owns.
func (n *namer) base(psect string) string {
	if s, ok := n.bases[psect]; ok {
		return s
	}

	if n.bases == nil {
		n.bases = map[string]string{}
	}

	s := n.routine(psect).symbol("$BASE")
	n.bases[psect] = s

	return s
}

// routineNames are one routine's symbols.
type routineNames struct {
	*macgen.RoutineNames
}

// routine is the namer of the symbols of the routine named name.
func (n *namer) routine(name string) *routineNames {
	return &routineNames{n.Routine(name)}
}

// internal is the label of the internal procedure named inner of the routine
// named host, HOST.INNER: a symbol the host owns, as its variables are, so it
// collides with nothing of the host's or of another host's INNER. The
// procedure's own symbols have it for their prefix (HOST.INNER.X).
func (n *namer) internal(host, inner string) string {
	return n.routine(host).symbol(inner)
}

// symbol is the MACRO symbol for the routine's name: a variable, a
// dummy argument, a cell, a datum, or a label.
func (r *routineNames) symbol(name string) string {
	return r.Symbol(name)
}
