package sema

import (
	"strconv"

	"github.com/tucats/govax/internal/pli/ast"
)

// The record I/O statements (the 1983 manual's 18.1; PHASE-129's A.2):
// READ, WRITE, REWRITE, and DELETE, each moving one whole record between
// a file and a variable's storage. Unlike GET and PUT, nothing is
// converted: a record is bytes, and a variable's storage is copied into
// it or out of it as it is, but for a scalar CHARACTER VARYING variable,
// whose current characters are the record (18.1.1's INTO, 18.1.2's FROM).

// RecordKind is which record statement a Record is.
type RecordKind int

// The record statements.
const (
	RecordRead RecordKind = iota
	RecordWrite
	RecordRewrite
	RecordDelete
)

// recordNames are the statements' keywords, by kind.
var recordNames = map[string]RecordKind{
	"READ": RecordRead, "WRITE": RecordWrite, "REWRITE": RecordRewrite, "DELETE": RecordDelete,
}

// String is the statement's keyword.
func (k RecordKind) String() string {
	for name, kind := range recordNames {
		if kind == k {
			return name
		}
	}

	return "?"
}

// Record is a READ, WRITE, REWRITE, or DELETE statement (18.1): its file
// and the variable its record comes from or goes to.
type Record struct {
	StmtBase
	Kind RecordKind

	// File is the file, a FILE value.
	File Expr

	// Data is INTO's (READ) or FROM's (WRITE, REWRITE) variable, nil for
	// none. Varying says it is a scalar CHARACTER VARYING variable, whose
	// current value is the record; otherwise the record is its storage,
	// Size bytes (a whole array's, a structure's, a scalar's).
	Data    Expr
	Varying bool
	Size    int

	// Set is READ's SET pointer variable, which is set to the buffer the
	// record is read into (18.1.1), nil without SET.
	Set Expr
}

// record analyzes a READ, WRITE, REWRITE, or DELETE statement: its
// options' forms (checkOptions), their combinations, the variables they
// name, and what the file's declaration rules out (Table 18-1).
func (a *analyzer) record(base StmtBase, s *ast.RecordIO) Stmt {
	name := s.Keyword
	stmt := &Record{StmtBase: base, Kind: recordNames[name]}

	if !a.checkOptions(name, base.Pos, s.Options) {
		return nil
	}

	ok := true

	for _, o := range s.Options {
		switch o.Name {
		case "FILE":
			stmt.File = a.fileExpr(o.Arg())
			ok = ok && stmt.File != nil
		case "INTO", "FROM":
			ok = a.recordData(stmt, o) && ok
		case "SET":
			stmt.Set = a.setPointer(o)
			ok = ok && stmt.Set != nil
		case "KEY", "KEYTO", "KEYFROM":
			a.notImpl(o.Pos, "the "+o.Name+" option")

			ok = false
		case "OPTIONS":
			a.notImpl(o.Pos, "the OPTIONS option of a "+name+" statement")

			ok = false
		}
	}

	ok = a.recordCombinations(stmt, s.Options) && ok

	if ok && !a.recordAllowed(stmt) {
		ok = false
	}

	if !ok {
		return nil
	}

	return stmt
}

// recordCombinations checks the options a statement must have, and those
// that can't go together (18.1.1 to 18.1.4): a READ has INTO or SET, not
// both, and not KEY with KEYTO; a WRITE has FROM; a REWRITE's KEY needs
// its FROM.
func (a *analyzer) recordCombinations(stmt *Record, options []*ast.Option) bool {
	given := map[string]*ast.Option{}
	for _, o := range options {
		given[o.Name] = o
	}

	both := func(x, y string) bool {
		if given[x] != nil && given[y] != nil {
			a.report("RECORDCOMBO", given[y].Pos, x, y, stmt.Kind.String())

			return true
		}

		return false
	}

	ok := true

	switch stmt.Kind {
	case RecordRead:
		if both("INTO", "SET") || both("KEY", "KEYTO") {
			ok = false
		}

		if given["INTO"] == nil && given["SET"] == nil {
			a.report("RECORDNEEDS", stmt.Pos, "READ", "the INTO or SET option", "18.1.1")

			ok = false
		}
	case RecordWrite:
		if given["FROM"] == nil {
			a.report("RECORDNEEDS", stmt.Pos, "WRITE", "the FROM option", "18.1.2")

			ok = false
		}
	case RecordRewrite:
		if given["KEY"] != nil && given["FROM"] == nil {
			a.report("RECORDNEEDS", given["KEY"].Pos, "REWRITE", "the FROM option when it gives KEY", "18.1.3")

			ok = false
		}
	}

	return ok
}

// recordData analyzes INTO(v) or FROM(v) (18.1.1, 18.1.2, 18.1.3): v a
// variable, scalar or aggregate, whose storage is whole bytes from a
// byte's start ("The variable must be byte addressable") and connected,
// so that a record is one run of it. INTO's must be one the program may
// change.
func (a *analyzer) recordData(stmt *Record, o *ast.Option) bool {
	r := a.aggregate(o.Arg())

	switch r.(type) {
	case *Ref, *Elem:
	case *broken:
		return false
	default:
		a.report("RECORDTARGET", r.Position(), o.Name, "a variable reference, not an expression")

		return false
	}

	t := r.Type()
	sym := nodeOf(r)

	switch {
	case t.Kind == Invalid:
		return false
	case sym.Home() == ValueHome:
		a.report("RECORDTARGET", r.Position(), o.Name, "a variable with storage, not a VALUE constant")

		return false
	case unconnected(r):
		a.report("RECORDTARGET", r.Position(), o.Name, "connected storage, not a member of an array of structures")

		return false
	case t.Kind == Bit && (sym.Member != nil || sym.Array != nil && sym.Array.Bits),
		storageBitsOf(r)%8 != 0:
		a.report("RECORDTARGET", r.Position(), o.Name, "byte-addressable storage, not an unaligned bit string")

		return false
	case t.Star:
		a.notImpl(r.Position(), "a CHARACTER(*) or BIT(*) variable as the "+o.Name+" option's")

		return false
	case sym.IsStructure() && hasRefer(sym):
		a.notImpl(r.Position(), "a structure with REFER as the "+o.Name+" option's")

		return false
	case aggregateBroken(r):
		return false
	}

	if o.Name == "INTO" && !a.writable(sym, r) {
		return false
	}

	stmt.Data = r
	stmt.Varying = t.Kind == Character && t.Varying && isScalar(r)
	stmt.Size = t.Size()

	if isWhole(r) {
		stmt.Size = sym.Size()
	}

	return true
}

// setPointer analyzes READ's SET(p) (18.1.1): p a POINTER variable the
// program may change.
func (a *analyzer) setPointer(o *ast.Option) Expr {
	p := a.target(o.Arg())
	if p == nil {
		return nil
	}

	switch t := p.Type(); {
	case t.Kind == Invalid:
		return nil
	case t.Kind != PointerValue:
		a.report("OPTIONTYPE", o.Arg().Position(), "SET", "a POINTER variable", t.String())

		return nil
	}

	switch p.(type) {
	case *Ref, *Elem:
		return p
	}

	a.report("OPTIONTYPE", o.Arg().Position(), "SET", "a POINTER variable", "a pseudovariable")

	return nil
}

// recordAllowed checks a statement against what its file's declaration
// says, when the file is a constant whose declaration settles it (Table
// 18-1; the rest are GOVAX$PLIRTL's checks, when the file is open): no
// record statement on a stream file, no READ on an OUTPUT one, no WRITE
// on an INPUT one, REWRITE and DELETE only on an UPDATE one.
func (a *analyzer) recordAllowed(stmt *Record) bool {
	c, ok := stmt.File.(*FileConst)
	if !ok {
		return true
	}

	bits := c.Sym.Description().Attrs
	name := stmt.Kind.String()

	if bits&(FileStream|FilePrint) != 0 {
		a.report("RECORDSTREAM", stmt.Pos, c.Sym.Name, name)

		return false
	}

	var bad string

	switch stmt.Kind {
	case RecordRead:
		if bits&FileOutput != 0 {
			bad = "OUTPUT"
		}
	case RecordWrite:
		if bits&FileInput != 0 {
			bad = "INPUT"
		}
	default:
		switch {
		case bits&FileInput != 0:
			bad = "INPUT"
		case bits&FileOutput != 0:
			bad = "OUTPUT"
		}
	}

	if bad != "" {
		a.report("RECORDACCESS", stmt.Pos, name, c.Sym.Name, bad)

		return false
	}

	return true
}

// recordText is a record statement as the dump writes it.
func recordText(s *Record) string {
	text := s.Kind.String() + " FILE(" + Expression(s.File) + ")"

	if s.Data != nil {
		option := "FROM"
		if s.Kind == RecordRead {
			option = "INTO"
		}

		text += " " + option + "(" + Expression(s.Data) + ")"

		if s.Varying {
			text += " varying"
		} else {
			text += " " + strconv.Itoa(s.Size) + " bytes"
		}
	}

	if s.Set != nil {
		text += " SET(" + Expression(s.Set) + ")"
	}

	return text
}
