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

	// Key is KEY's or KEYFROM's expression, any computational value,
	// which GOVAX$PLIRTL converts to the file's key when the statement
	// runs (A.4); KeyTo is KEYTO's variable, which it converts the key
	// of the record read to. Either is nil without its option.
	Key, KeyTo Expr

	// Options are the OPTIONS list's bits (the Rec... ones).
	Options int

	// Index is OPTIONS(INDEX_NUMBER(e))'s e, FIXED BINARY(31), nil
	// without it: the index KEY's value is in, which becomes the file's
	// current index (18.1.5).
	Index Expr

	// RecordID is OPTIONS(RECORD_ID(v))'s v, RecordIDTo
	// RECORD_ID_TO(v)'s: a (2) FIXED BINARY(31) array holding a record's
	// file address (18.1.5; A.5). FixedControl is FIXED_CONTROL_FROM's or
	// FIXED_CONTROL_TO's variable, whose storage, FixedSize bytes, is the
	// record's fixed control.
	RecordID, RecordIDTo Expr
	FixedControl         Expr
	FixedSize            int
}

// A record statement's OPTIONS (18.1.5), as bits GOVAX$PLIRTL takes in
// its control (A.14).
const (
	// RecMatchGreater is MATCH_GREATER: the first record whose key is
	// greater than KEY's.
	RecMatchGreater = 1 << iota

	// RecMatchGreaterEqual is MATCH_GREATER_EQUAL: KEY's record, or the
	// first whose key is greater.
	RecMatchGreaterEqual

	// RecFastDelete is FAST_DELETE: an indexed file's DELETE updates the
	// primary index only.
	RecFastDelete
)

// recordOptions are the OPTIONS each record statement takes (18.1.1 to
// 18.1.4); those this phase hasn't come to yet are NOTIMPL.
var recordOptions = map[RecordKind][]string{
	RecordRead: {"FIXED_CONTROL_TO", "INDEX_NUMBER", "MATCH_GREATER", "MATCH_GREATER_EQUAL",
		"RECORD_ID", "RECORD_ID_FROM", "RECORD_ID_TO"},
	RecordWrite: {"FIXED_CONTROL_FROM", "RECORD_ID_TO"},
	RecordRewrite: {"FIXED_CONTROL_FROM", "INDEX_NUMBER", "MATCH_GREATER", "MATCH_GREATER_EQUAL",
		"RECORD_ID", "RECORD_ID_FROM", "RECORD_ID_TO"},
	RecordDelete: {"FAST_DELETE", "INDEX_NUMBER", "MATCH_GREATER", "MATCH_GREATER_EQUAL",
		"RECORD_ID", "RECORD_ID_FROM"},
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
		case "KEY", "KEYFROM":
			stmt.Key = a.keyValue(o)
			ok = ok && stmt.Key != nil
		case "KEYTO":
			stmt.KeyTo = a.keyTarget(o)
			ok = ok && stmt.KeyTo != nil
		case "OPTIONS":
			ok = a.recordOpts(stmt, o.Options) && ok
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

	if stmt.RecordID != nil && given["KEY"] != nil {
		a.report("RECORDCOMBO", given["KEY"].Pos, "KEY", "RECORD_ID", stmt.Kind.String())

		ok = false
	}

	if stmt.Index != nil && given["KEY"] == nil {
		a.report("RECORDNEEDS", stmt.Pos, stmt.Kind.String(), "the KEY option when it gives INDEX_NUMBER", "18.1.5")

		ok = false
	}

	if stmt.Options&(RecMatchGreater|RecMatchGreaterEqual) != 0 && given["KEY"] == nil {
		a.report("RECORDNEEDS", stmt.Pos, stmt.Kind.String(), "the KEY option when it gives MATCH_GREATER or MATCH_GREATER_EQUAL", "18.1.5")

		ok = false
	}

	return ok
}

// keyValue analyzes KEY(e) or KEYFROM(e) (18.1.1, 18.1.2): e any
// computational value. Its conversion to the file's key, whose type is
// the file's, is GOVAX$PLIRTL's (A.4).
func (a *analyzer) keyValue(o *ast.Option) Expr {
	e := a.expr(o.Arg())

	switch t := e.Type(); {
	case t.Kind == Invalid:
		return nil
	case t.IsArithmetic(), t.Kind == Character, t.Kind == Bit, t.Kind == Picture:
		return e
	default:
		a.report("OPTIONTYPE", o.Arg().Position(), o.Name, "a computational value", t.String())

		return nil
	}
}

// keyTarget analyzes KEYTO(v) (18.1.1): v a variable of a computational
// type the program may change, a scalar, not an unaligned bit string.
// The key is converted to its type.
func (a *analyzer) keyTarget(o *ast.Option) Expr {
	if !a.variableForm(o.Arg()) {
		return nil
	}

	v := a.target(o.Arg())
	if v == nil {
		return nil
	}

	switch v.(type) {
	case *Ref, *Elem:
	default:
		a.report("RECORDTARGET", o.Arg().Position(), "KEYTO", "a variable reference")

		return nil
	}

	switch t := v.Type(); {
	case t.Kind == Invalid:
		return nil
	case t.Kind == Bit || t.Kind == Picture:
		a.notImpl(o.Arg().Position(), "a "+t.String()+" variable as KEYTO's")

		return nil
	case t.Star:
		a.notImpl(o.Arg().Position(), "a CHARACTER(*) variable as KEYTO's")

		return nil
	case !t.IsArithmetic() && t.Kind != Character:
		a.report("OPTIONTYPE", o.Arg().Position(), "KEYTO", "a computational variable", t.String())

		return nil
	}

	return v
}

// recordOpts analyzes a record statement's OPTIONS list (18.1.5): each
// option one the statement takes, MATCH_GREATER and MATCH_GREATER_EQUAL
// not both; a Boolean option takes a constant, or nothing for '1'B.
func (a *analyzer) recordOpts(stmt *Record, options []*ast.Option) bool {
	ok := true
	name := stmt.Kind.String()
	bits := map[string]int{
		"MATCH_GREATER": RecMatchGreater, "MATCH_GREATER_EQUAL": RecMatchGreaterEqual,
		"FAST_DELETE": RecFastDelete,
	}

	for _, o := range options {
		valid := false

		for _, v := range recordOptions[stmt.Kind] {
			valid = valid || v == o.Name
		}

		switch bit, isBit := bits[o.Name]; {
		case !valid:
			a.report("BADOPTION", o.Pos, o.Name, name+" OPTIONS")

			ok = false
		case isBit:
			switch arg := o.Arg(); arg.(type) {
			case nil:
				stmt.Options |= bit
			case *ast.BitString, *ast.Number:
				if constTrue(arg) {
					stmt.Options |= bit
				}
			default:
				a.notImpl(arg.Position(), o.Name+" with a value that isn't a constant")

				ok = false
			}
		case o.Name == "RECORD_ID" || o.Name == "RECORD_ID_FROM":
			stmt.RecordID = a.recordIDArray(o)
			ok = ok && stmt.RecordID != nil
		case o.Name == "RECORD_ID_TO":
			stmt.RecordIDTo = a.recordIDArray(o)
			ok = ok && stmt.RecordIDTo != nil
		case o.Name == "FIXED_CONTROL_FROM" || o.Name == "FIXED_CONTROL_TO":
			ok = a.fixedControl(stmt, o) && ok
		case o.Name == "INDEX_NUMBER":
			if o.Arg() == nil {
				a.report("ONEARG", o.Pos, o.Name)

				ok = false

				continue
			}

			stmt.Index = a.integerValue(o.Name, o.Arg())
			ok = ok && stmt.Index != nil
		default:
			a.notImpl(o.Pos, "the "+o.Name+" option")

			ok = false
		}
	}

	if stmt.Options&RecMatchGreater != 0 && stmt.Options&RecMatchGreaterEqual != 0 {
		a.report("RECORDCOMBO", stmt.Pos, "MATCH_GREATER", "MATCH_GREATER_EQUAL", name)

		ok = false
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

	if (o.Name == "INTO" || o.Name == "FIXED_CONTROL_TO" || o.Name == "DISPLAY") && !a.writable(sym, r) {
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
	if !a.variableForm(o.Arg()) {
		return nil
	}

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

// recordIDArray analyzes RECORD_ID(v) or RECORD_ID_TO(v) (18.1.5): v a
// connected (2) FIXED BINARY(31) array.
func (a *analyzer) recordIDArray(o *ast.Option) Expr {
	if o.Arg() == nil {
		a.report("ONEARG", o.Pos, o.Name)

		return nil
	}

	if !a.variableForm(o.Arg()) {
		return nil
	}

	v := a.aggregate(o.Arg())

	r, isRef := v.(*Ref)
	if !isRef {
		if _, bad := v.(*broken); !bad {
			a.report("OPTIONTYPE", o.Arg().Position(), o.Name, "a (2) FIXED BINARY(31) array", v.Type().String())
		}

		return nil
	}

	t := r.Type()

	switch {
	case t.Kind == Invalid:
		return nil
	case r.Sym.Array == nil || r.Sym.Array.Count != 2 || len(r.Sym.Array.Bounds) != 1 ||
		t.Kind != FixedBinary || t.Precision != MaxBinary || t.Scale != 0 || unconnected(r):
		a.report("OPTIONTYPE", o.Arg().Position(), o.Name, "a (2) FIXED BINARY(31) array", t.String())

		return nil
	}

	if o.Name != "RECORD_ID_TO" || a.writable(r.Sym, r) {
		return r
	}

	return nil
}

// fixedControl analyzes FIXED_CONTROL_FROM(v) or FIXED_CONTROL_TO(v)
// (18.1.5): v a variable, scalar or connected aggregate, not an unaligned
// bit string, whose storage is the record's fixed control.
func (a *analyzer) fixedControl(stmt *Record, o *ast.Option) bool {
	if o.Arg() == nil {
		a.report("ONEARG", o.Pos, o.Name)

		return false
	}

	saved := stmt.Data
	savedVarying, savedSize := stmt.Varying, stmt.Size
	if !a.recordData(stmt, o) {
		return false
	}

	stmt.FixedControl, stmt.FixedSize = stmt.Data, stmt.Data.Type().Size()
	if isWhole(stmt.Data) {
		stmt.FixedSize = nodeOf(stmt.Data).Size()
	}

	stmt.Data, stmt.Varying, stmt.Size = saved, savedVarying, savedSize

	return true
}

// variableForm reports whether an option's argument is written as a
// variable reference (a name, perhaps subscripted, qualified, or located),
// reporting it (NOTVARIABLE) if it is an expression, which target leaves
// to its caller.
func (a *analyzer) variableForm(e ast.Expr) bool {
	switch e.(type) {
	case *ast.Name, *ast.Apply, *ast.Qualified, *ast.Locate:
		return true
	}

	a.expr(e)
	a.report("NOTVARIABLE", e.Position(), "this", "an expression")

	return false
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

	if s.Key != nil {
		option := "KEY"
		if s.Kind == RecordWrite {
			option = "KEYFROM"
		}

		text += " " + option + "(" + Expression(s.Key) + ")"
	}

	if s.KeyTo != nil {
		text += " KEYTO(" + Expression(s.KeyTo) + ")"
	}

	if s.Options&RecMatchGreater != 0 {
		text += " MATCH_GREATER"
	}

	if s.Options&RecMatchGreaterEqual != 0 {
		text += " MATCH_GREATER_EQUAL"
	}

	if s.Options&RecFastDelete != 0 {
		text += " FAST_DELETE"
	}

	if s.Index != nil {
		text += " INDEX_NUMBER(" + Expression(s.Index) + ")"
	}

	if s.RecordID != nil {
		text += " RECORD_ID(" + Expression(s.RecordID) + ")"
	}

	if s.RecordIDTo != nil {
		text += " RECORD_ID_TO(" + Expression(s.RecordIDTo) + ")"
	}

	if s.FixedControl != nil {
		text += " FIXED_CONTROL(" + Expression(s.FixedControl) + ") " + strconv.Itoa(s.FixedSize) + " bytes"
	}

	return text
}
