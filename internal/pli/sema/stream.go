package sema

import (
	"math/big"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/source"
)

// StreamMode is whether a GET or PUT moves data, and how: LIST, EDIT, or
// DATA (govax's extension, datadirected.go).
type StreamMode int

// The modes.
const (
	NoItems StreamMode = iota
	ListMode
	EditMode
	DataMode
)

// The OPTIONS of a GET or PUT (17.1.1.1, 17.1.2.1), as bits PLIGRTL
// takes in the statement's control (PHASE-128's A.13).
const (
	OptNoEcho = 1 << iota
	OptNoFilter
	OptPurgeTypeAhead
	OptCancelControlO
)

// Stream is a GET or PUT statement (17.1): its file (a file value, or nil
// with STRING), its positioning options' values, which PLIGRTL does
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

	// Mode is LIST, EDIT, DATA, or none; Items the data items, in order;
	// Format EDIT's format list; Names DATA's name table
	// (datadirected.go).
	Mode   StreamMode
	Items  []Expr
	Format []*FormatItem
	Names  []*DataName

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
	modes := 0

	for _, o := range options {
		switch o.Name {
		case "LIST", "EDIT", "DATA":
			modes++

			if modes == 2 {
				a.report("STREAMMODE", o.Pos, name)

				ok = false
			}
		}

		switch o.Name {
		case "FILE":
			stmt.File = a.fileExpr(o.Arg())
			ok = ok && stmt.File != nil
		case "STRING":
			stmt.String = a.stringOption(o, get)
			ok = ok && stmt.String != nil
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
				if e := a.dataItem(item, get); e != nil {
					stmt.Items = append(stmt.Items, e)
				} else {
					ok = false
				}
			}
		case "EDIT":
			stmt.Mode = EditMode

			for _, item := range o.Items {
				if e := a.dataItem(item, get); e != nil {
					stmt.Items = append(stmt.Items, e)
				} else {
					ok = false
				}
			}

			formats, good := a.formatList(o.Format, formatContext{get: get, str: hasOption(options, "STRING")})
			stmt.Format = formats
			ok = ok && good
		case "DATA":
			ok = a.dataOption(stmt, o) && ok
		case "OPTIONS":
			ok = a.streamOptions(stmt, o.Options) && ok
		}
	}

	if stmt.String != nil {
		for _, o := range options {
			switch o.Name {
			case "FILE", "SKIP", "LINE", "PAGE", "OPTIONS":
				a.report("STRINGOPTION", o.Pos, o.Name, name)

				ok = false
			}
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

// stringOption analyzes STRING(x) (17.1.1.1, 17.1.2.1): for a PUT a
// reference to a CHARACTER variable, fixed or VARYING, that the output
// goes to; for a GET a character-string expression that the input comes
// from.
func (a *analyzer) stringOption(o *ast.Option, get bool) Expr {
	if get {
		return a.textOption(o)
	}

	target := a.target(o.Arg())
	if target == nil {
		return nil
	}

	if isDynamicWhole(target) {
		a.notImpl(target.Position(), "PUT STRING to a whole array whose bounds aren't constants")

		return nil
	}

	switch t := target.Type(); {
	case t.Kind == Invalid:
		return nil
	case t.Kind != Character:
		a.report("OPTIONTYPE", o.Arg().Position(), "STRING", "a CHARACTER variable", t.String())

		return nil
	case t.Star:
		a.notImpl(o.Arg().Position(), "PUT STRING to a CHARACTER(*) string")

		return nil
	}

	switch target.(type) {
	case *Ref, *Elem:
		return target
	}

	a.notImpl(o.Arg().Position(), "PUT STRING to a pseudovariable")

	return nil
}

// hasOption reports whether a statement's options include name.
func hasOption(options []*ast.Option, name string) bool {
	for _, o := range options {
		if o.Name == name {
			return true
		}
	}

	return false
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

// DataDo is a repetitive data item, (items DO reference = ...) (17.1.1.1,
// 17.1.2.1, forms 2 and 3): its items, written once for each pass of a
// controlled DO whose body is a StreamItems of them. It is never a value:
// only a GET's or PUT's item.
type DataDo struct {
	Do  *Do
	Pos source.Pos
}

// Type is none: a DataDo is no value.
func (e *DataDo) Type() Type { return Type{} }

// Position is where its parenthesis stands.
func (e *DataDo) Position() source.Pos { return e.Pos }

// StreamItems is the body of a DataDo's DO: its items, moved by the GET or
// PUT the DO is in.
type StreamItems struct {
	StmtBase
	Items []Expr
}

// dataItem analyzes one data item of a LIST or EDIT: a repetitive one
// (dataDo), or an expression (listItem).
func (a *analyzer) dataItem(e ast.Expr, get bool) Expr {
	if d, ok := e.(*ast.DataDo); ok {
		return a.dataDo(d, func(item ast.Expr) Expr { return a.dataItem(item, get) })
	}

	if get {
		return a.inputTarget(e)
	}

	item := a.listItem(e)
	if item == nil {
		return nil
	}

	// A PUT converts its item to characters (17.1.2.4), and there is no
	// conversion of a pointer, label, entry, file, or area: nor of a
	// structure's member that is one.
	if t, ok := noncomputational(item); ok {
		a.report("NOTOUTPUT", item.Position(), t.String())

		return nil
	}

	return item
}

// noncomputational is the type of an item, or of the first base member of
// a structure item, that is noncomputational, and whether there is one.
func noncomputational(item Expr) (Type, bool) {
	if t := item.Type(); t.Noncomputational() {
		return t, true
	}

	node := nodeOf(item)
	if node == nil || !node.IsStructure() {
		return Type{}, false
	}

	var found *Type

	eachBase(node, func(m *Symbol) {
		if found == nil && m.Type.Noncomputational() {
			found = &m.Type
		}
	})

	if found == nil {
		return Type{}, false
	}

	return *found, true
}

// inputTarget analyzes a GET's target (17.1.1.1): a reference to a
// variable a value can be assigned to, of a computational type, or an
// array or structure of them.
func (a *analyzer) inputTarget(e ast.Expr) Expr {
	switch e.(type) {
	case *ast.Name, *ast.Apply, *ast.Qualified, *ast.Locate:
	default:
		a.report("NOTVARIABLE", e.Position(), "this", "an expression")

		return nil
	}

	target := a.target(e)
	if target == nil {
		return nil
	}

	switch target.(type) {
	case *Ref, *Elem:
	default:
		a.notImpl(e.Position(), "a pseudovariable as a GET's target")

		return nil
	}

	if t, ok := noncomputational(target); ok && target.Type().Kind == Structure {
		a.report("NOTINPUT", e.Position(), t.String())

		return nil
	}

	switch t := target.Type(); {
	case t.Kind == Invalid:
		return nil
	case t.IsArithmetic(), t.Kind == Character, t.Kind == Bit, t.Kind == Picture, t.Kind == Structure:
		return target
	default:
		a.report("NOTINPUT", e.Position(), t.String())

		return nil
	}
}

// dataDo analyzes a repetitive data item: its DO's control variable and
// specifications as a controlled DO's, and its items, each perhaps
// repetitive itself, by item (dataItem's rules, or DATA's).
func (a *analyzer) dataDo(d *ast.DataDo, item func(ast.Expr) Expr) Expr {
	do := &Do{StmtBase: StmtBase{Pos: d.Pos}, Kind: DoControlled, EndPos: d.Pos}
	ok := a.controlled(do, &ast.Do{Kind: ast.DoControlled, Var: d.Var, Specs: d.Specs})

	items := &StreamItems{StmtBase: StmtBase{Pos: d.Pos}}

	for _, x := range d.Items {
		if e := item(x); e != nil {
			items.Items = append(items.Items, e)
		} else {
			ok = false
		}
	}

	if !ok {
		return nil
	}

	do.Body = []Stmt{items}

	return &DataDo{Do: do, Pos: d.Pos}
}
