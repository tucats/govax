package asm

import (
	"github.com/tucats/govax/internal/dbgtable"
	fortrantable "github.com/tucats/govax/internal/fortran/dbgtable"
	"github.com/tucats/govax/internal/obj"
)

// This file gives a compiled program's object a traceback line-number
// table: a FORTRAN program's (docs/planning/PHASE-110 - Fortran 90 compiler
// usability.md, subtask 7c) or a PL/I program's (docs/planning/PHASE-132 -
// PLI compiler usability.md, subtask 2).
//
// VAX FORTRAN's and VAX-11 PL/I's objects carry a line-number table in their
// traceback (TBT) records, so that a traceback names the source line a PC is
// in without /DEBUG. govax's compilers write MACRO, and MACRO's traceback
// records hold no line numbers: its line-number table goes in debugger (DBG)
// records, under /DEBUG, and numbers the MACRO file's lines. So a compiler
// marks its MACRO file with a comment (FORTRAN's dbgtable.TracebackMarker,
// PL/I's dbgtable.PLIMarker), and when govax's MACRO sees it among the
// program's own lines, it numbers each line of code by the source line whose
// comment came last before it (FORTRAN's ";   12  ...", PL/I's the same or
// a repeat mark, ";   12=") and writes that table in the traceback records,
// after the routine begin records. LINK copies it into the image's debug
// symbol table, where a traceback finds it (dbgsym.Program.TraceName).
//
// PL/I's marker also renames the routines in the routine begin records as
// VAX-11 PL/I's traceback shows them (dbgtable.PLIRoutine): B, not the MACRO
// symbol OUTER.B, and BEGIN%13 for a begin block. The symbols themselves
// are unchanged.
//
// Without a marker nothing changes, so any other MACRO file assembles to
// what VMS's MACRO makes of it; with it, only the traceback records differ.
// Under /DEBUG the MACRO file's own table, in the DBG records, is the one
// the debugger needs, and a module has only one: then no table of the
// compiler's lines is written, the routines keep their MACRO names, and the
// traceback finds the source line and the PL/I name through the MACRO
// file's comments (the machine's TraceName), as the debugger does.

// noteCompilerLine looks at raw, a line of the program's own source: a
// compiler's marker turns its numbering on, and a source line's comment
// (or a PL/I repeat mark) is the line the code after it came from.
func (a *Assembler) noteCompilerLine(raw string) {
	if a.dialect != DialectMACRO {
		return
	}

	switch raw {
	case fortrantable.TracebackMarker:
		a.compilerLines = true

		return
	case dbgtable.PLIMarker:
		a.compilerLines, a.pliNames = true, true

		return
	}

	if !a.compilerLines {
		return
	}

	n, ok := fortrantable.FortranLine(raw)
	if a.pliNames {
		n, ok = dbgtable.PLILine(raw)
	}

	if ok {
		a.compilerLine = n
	}
}

// routineName is the name a routine begin record gives the routine whose
// symbol is name: PL/I's own name under PL/I's marker without /DEBUG, else
// the symbol.
func (a *Assembler) routineName(name string) string {
	if a.pliNames && !a.debugSeen {
		return dbgtable.PLIRoutine(name)
	}

	return name
}

// compilerLineRecords returns the traceback records' line-number table for
// a program with the compiler's marker, or nil: none for any other program,
// or under /DEBUG, whose table is the MACRO file's.
func (a *Assembler) compilerLineRecords() []obj.DSTRecord {
	if !a.compilerLines || a.debugSeen {
		return nil
	}

	rows := a.rowsOf(func(l *listLine) (int, bool, bool) {
		return l.compilerLine, false, l.compilerLine > 0
	})
	if len(rows) == 0 {
		return nil
	}

	var cmds []obj.DSTItem
	for i := range rows {
		cmds = append(cmds, lineCommands(rows, i)...)
	}

	cmds = append(cmds, obj.LineEnd(rows[len(rows)-1].size))

	return obj.LineNumberRecords(cmds)
}
