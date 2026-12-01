package sema

import (
	"strconv"

	"github.com/tucats/govax/internal/pli/ast"
)

// The file-handling built-in subroutines (the 1983 manual's 16.4, Table
// 16-5; PHASE-129's A.11): DISPLAY, EXTEND, FLUSH, NEXT_VOLUME (the
// User's Guide's NXTVOL), REWIND, and SPACEBLOCK, each a call of
// GOVAX$PLIRTL with the file.

// FileBuiltin is a CALL of a file-handling built-in subroutine: its name
// (NXTVOL is NEXT_VOLUME), its file, and EXTEND's or SPACEBLOCK's count
// (Value, FIXED BINARY(31)) or DISPLAY's structure (Target, its storage
// Size bytes).
type FileBuiltin struct {
	StmtBase
	Name   string
	File   Expr
	Value  Expr
	Target Expr
	Size   int
}

// fileBuiltin analyzes CALL DISPLAY(f, s), EXTEND(f, n), FLUSH(f),
// NEXT_VOLUME(f), REWIND(f), or SPACEBLOCK(f, n).
func (a *analyzer) fileBuiltin(base StmtBase, name *ast.Name, apply *ast.Apply) Stmt {
	stmt := &FileBuiltin{StmtBase: base, Name: name.Name}
	if stmt.Name == "NXTVOL" {
		stmt.Name = "NEXT_VOLUME"
	}

	var args []ast.Expr
	if apply != nil {
		args = apply.Args
	}

	want, needs := 1, "a file"

	switch stmt.Name {
	case "DISPLAY":
		want, needs = 2, "a file and a structure variable"
	case "EXTEND", "SPACEBLOCK":
		want, needs = 2, "a file and an integer"
	}

	if len(args) != want {
		a.report("BUILTINARGS", name.Pos, name.Name, needs)

		return nil
	}

	stmt.File = a.fileExpr(args[0])
	if stmt.File == nil {
		return nil
	}

	switch stmt.Name {
	case "EXTEND", "SPACEBLOCK":
		stmt.Value = a.integerValue(name.Name, args[1])
		if stmt.Value == nil {
			return nil
		}
	case "DISPLAY":
		probe := &ast.Option{Name: "DISPLAY", Pos: args[1].Position(), Args: args[1:2], Parens: true}
		r := &Record{}

		if !a.recordData(r, probe) {
			return nil
		}

		stmt.Target, stmt.Size = r.Data, r.Data.Type().Size()
		if isWhole(r.Data) {
			stmt.Size = nodeOf(r.Data).Size()
		}
	}

	return stmt
}

// fileBuiltinText is the statement as the dump writes it.
func fileBuiltinText(s *FileBuiltin) string {
	text := "CALL " + s.Name + "(" + Expression(s.File)

	switch {
	case s.Value != nil:
		text += ", " + Expression(s.Value)
	case s.Target != nil:
		text += ", " + Expression(s.Target) + " " + strconv.Itoa(s.Size) + " bytes"
	}

	return text + ")"
}
