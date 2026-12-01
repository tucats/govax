package sema

import (
	"math/big"

	"github.com/tucats/govax/internal/pli/ast"
)

// StreamMode is whether a GET or PUT moves data, and how: LIST or EDIT.
type StreamMode int

// The modes.
const (
	NoItems StreamMode = iota
	ListMode
	EditMode
)

// The OPTIONS of a GET or PUT (17.1.1.1, 17.1.2.1), as bits GOVAX$PLIRTL
// takes in the statement's control (PHASE-128's A.13).
const (
	OptNoEcho = 1 << iota
	OptNoFilter
	OptPurgeTypeAhead
	OptCancelControlO
)

// Stream is a GET or PUT statement (17.1): its file (a file value, or nil
// with STRING), its positioning options' values, which GOVAX$PLIRTL does
// before any item, wherever they were written (17.1.2.1: "The PAGE, LINE,
// and SKIP options are always executed, in that order"), and its data.
type Stream struct {
	StmtBase

	// Get is true for GET, false for PUT.
	Get bool

	// File is the file, a FILE value: the named one, or SYSIN or SYSPRINT
	// for none; nil with STRING, whose reference (PUT) or expression
	// (GET) is String.
	File   Expr
	String Expr

	// Skip is SKIP's count (1 when it has none), nil without SKIP; Line
	// is LINE's line; Page is PAGE.
	Skip, Line Expr
	Page       bool

	// Mode is LIST, EDIT, or neither; Items the data items, in order.
	Mode  StreamMode
	Items []Expr

	// Options are OPTIONS' bits, and Prompt GET's PROMPT string, nil
	// without one.
	Options int
	Prompt  Expr
}

// stream analyzes a PUT (get false) or GET statement's options (17.1.1,
// 17.1.2).
func (a *analyzer) stream(base StmtBase, options []*ast.Option, get bool) Stmt {
	name := map[bool]string{true: "GET", false: "PUT"}[get]
	stmt := &Stream{StmtBase: base, Get: get}

	if !a.checkOptions(name, base.Pos, options) {
		return nil
	}

	ok := true

	for _, o := range options {
		switch o.Name {
		case "FILE":
			stmt.File = a.fileExpr(o.Arg())
			ok = ok && stmt.File != nil
		case "STRING":
			a.notImpl(o.Pos, name+"'s STRING option")

			ok = false
		case "SKIP":
			stmt.Skip = &Const{T: Binary(MaxBinary), Value: big.NewInt(1), Pos: o.Pos}

			if o.Arg() != nil {
				stmt.Skip = a.integerValue("SKIP", o.Arg())
				ok = ok && stmt.Skip != nil && a.skipRange(stmt.Skip)
			}
		case "LINE":
			stmt.Line = a.integerValue("LINE", o.Arg())
			ok = ok && stmt.Line != nil
		case "PAGE":
			stmt.Page = true
		case "LIST":
			stmt.Mode = ListMode

			for _, item := range o.Items {
				if e := a.listItem(item); e != nil {
					stmt.Items = append(stmt.Items, e)
				} else {
					ok = false
				}
			}
		case "EDIT":
			a.notImpl(o.Pos, name+" EDIT")

			ok = false
		case "OPTIONS":
			ok = a.streamOptions(stmt, o.Options) && ok
		}
	}

	if stmt.File == nil && stmt.String == nil && ok {
		stmt.File = a.defaultFile(map[bool]string{true: "SYSIN", false: "SYSPRINT"}[get], base.Pos)
		ok = stmt.File != nil
	}

	if ok && (stmt.Page || stmt.Line != nil) && !a.mayPrint(stmt.File) {
		a.report("NOTPRINTFILE", base.Pos, Expression(stmt.File))

		ok = false
	}

	if !ok {
		return nil
	}

	return stmt
}

// mayPrint reports whether a file may be a print file, as PAGE and LINE
// need (17.1.2.1): any file but a constant whose declaration conflicts
// with PRINT (INPUT, UPDATE, RECORD, KEYED, SEQUENTIAL, DIRECT).
func (a *analyzer) mayPrint(file Expr) bool {
	c, ok := file.(*FileConst)
	if !ok {
		return true
	}

	bits := c.Sym.Description().Attrs

	return bits&(FileInput|FileUpdate|FileRecord|FileKeyed|FileSequential|FileDirect) == 0
}

// skipRange checks a constant SKIP count: from 0 (a print file's return to
// the line's start) to 32767 (17.1.2.1).
func (a *analyzer) skipRange(e Expr) bool {
	c, ok := e.(*Const)
	if !ok {
		return true
	}

	if c.Value.Sign() < 0 || !c.Value.IsInt64() || c.Value.Int64() > 32767 {
		a.report("BADSKIP", c.Pos, c.Value.String())

		return false
	}

	return true
}

// streamOptions takes a GET's or PUT's OPTIONS(...) (17.1.1.1, 17.1.2.1):
// GET's NO_ECHO, NO_FILTER, PROMPT(s), PURGE_TYPE_AHEAD; PUT's
// CANCEL_CONTROL_O.
func (a *analyzer) streamOptions(stmt *Stream, options []*ast.Option) bool {
	ok := true
	bits := map[string]int{"NO_ECHO": OptNoEcho, "NO_FILTER": OptNoFilter, "PURGE_TYPE_AHEAD": OptPurgeTypeAhead}

	if !stmt.Get {
		bits = map[string]int{"CANCEL_CONTROL_O": OptCancelControlO}
	}

	for _, o := range options {
		switch bit, known := bits[o.Name]; {
		case known:
			stmt.Options |= bit
		case stmt.Get && o.Name == "PROMPT":
			stmt.Prompt = a.textOption(o)
			ok = ok && stmt.Prompt != nil
		default:
			a.report("BADOPTION", o.Pos, o.Name, map[bool]string{true: "GET", false: "PUT"}[stmt.Get]+" OPTIONS")

			ok = false
		}
	}

	return ok
}
