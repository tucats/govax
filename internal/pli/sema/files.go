package sema

import (
	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/source"
)

// A file's description attributes (Table 16-1) as bits, the form both the
// file's block (a declaration's) and an OPEN statement give them to
// GOVAX$PLIRTL, whose PLIRTL_FILE.MAR has the same numbers (PHASE-128's
// A.2, A.3).
const (
	FileStream = 1 << iota
	FileRecord
	FileInput
	FileOutput
	FileUpdate
	FilePrint
	FileSequential
	FileDirect
	FileKeyed
)

// An OPEN statement's flags beside the attributes: which of TITLE,
// LINESIZE, and PAGESIZE it gives.
const (
	OpenTitle    = 1 << 16
	OpenLineSize = 1 << 17
	OpenPageSize = 1 << 18
)

// The ENVIRONMENT options this phase applies, as bits (the rest are
// recorded for Phase 129, PHASE-128's A.18 question 9).
const (
	// EnvIgnoreLineMarks is IGNORE_LINE_MARKS: a line's end doesn't end a
	// GET's field (the User's Guide's 6.2.24).
	EnvIgnoreLineMarks = 1 << iota

	// EnvDefaultName is DEFAULT_FILE_NAME: its text is given (16.2.1).
	EnvDefaultName
)

// MaxFileName is the longest name of a file constant the file's block
// holds: an identifier's 31 characters.
const MaxFileName = 31

// fileType is a FILE value's type.
var fileType = Type{Kind: FileValue}

// FileConst is a file constant used as a value (16.1.1): its block's
// address.
type FileConst struct {
	Sym *Symbol
	Pos source.Pos
}

// Type is FILE.
func (e *FileConst) Type() Type { return fileType }

// Position is where the name stands.
func (e *FileConst) Position() source.Pos { return e.Pos }

// FileDescription is what a file constant's declaration says of it, the
// description its block holds: its attributes (bits), its ENVIRONMENT
// flags, and DEFAULT_FILE_NAME's text.
type FileDescription struct {
	Attrs       int
	Env         int
	DefaultName string
}

// Open is an OPEN statement (16.1.2): the file; the attributes written,
// with OpenTitle, OpenLineSize, and OpenPageSize for the options given;
// the ENVIRONMENT flags; and the options' values (Title and DefaultName
// CHARACTER, LineSize and PageSize FIXED BINARY(31)).
type Open struct {
	StmtBase
	File               Expr
	Attrs, Env         int
	Title, DefaultName Expr
	LineSize, PageSize Expr

	// EnvList is the rest of ENVIRONMENT's options (environment.go).
	EnvList []EnvValue
}

// Close is a CLOSE statement (16.1.3), with ENVIRONMENT's options a CLOSE
// takes (BATCH, DELETE, REWIND_ON_CLOSE, SPOOL, TRUNCATE).
type Close struct {
	StmtBase
	File    Expr
	EnvList []EnvValue
}

// openAttributes are OPEN's description attributes, by option name.
var openAttributes = map[string]int{
	"STREAM": FileStream, "RECORD": FileRecord, "INPUT": FileInput,
	"OUTPUT": FileOutput, "UPDATE": FileUpdate, "PRINT": FilePrint,
	"SEQUENTIAL": FileSequential, "SEQ": FileSequential,
	"DIRECT": FileDirect, "KEYED": FileKeyed,
}

// fileBits are a declaration's description attributes as bits.
func fileBits(set *Attributes) int {
	bits := 0

	switch set.Direction {
	case InputFile:
		bits |= FileInput
	case OutputFile:
		bits |= FileOutput
	case UpdateFile:
		bits |= FileUpdate
	}

	switch set.Transmission {
	case StreamFile:
		bits |= FileStream
	case RecordFile:
		bits |= FileRecord
	}

	switch set.Access {
	case SequentialFile:
		bits |= FileSequential
	case DirectFile:
		bits |= FileDirect
	}

	if set.Print {
		bits |= FilePrint
	}

	if set.Keyed {
		bits |= FileKeyed
	}

	return bits
}

// Description is a file constant's description, from its declaration: none
// for SYSIN and SYSPRINT used undeclared. ENVIRONMENT's DEFAULT_FILE_NAME
// and IGNORE_LINE_MARKS are taken from a declaration when their values are
// constants (envOption reported any that isn't).
func (sym *Symbol) Description() FileDescription {
	var d FileDescription

	if sym.Attributes == nil {
		return d
	}

	d.Attrs = fileBits(sym.Attributes)

	for _, o := range sym.Attributes.Environment {
		switch o.Name {
		case "IGNORE_LINE_MARKS":
			if o.Arg() == nil || constTrue(o.Arg()) {
				d.Env |= EnvIgnoreLineMarks
			}
		case "DEFAULT_FILE_NAME":
			if s, ok := o.Arg().(*ast.String); ok {
				d.Env |= EnvDefaultName
				d.DefaultName = s.Token.Value
			}
		}
	}

	return d
}

// constTrue reports whether a Boolean option's argument, as written, is a
// constant that isn't zero ('1'B, 1): an ENVIRONMENT option given in a
// declaration (UG 6.1.1.3).
func constTrue(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.BitString:
		for _, c := range e.Token.Value {
			if c != '0' {
				return true
			}
		}

		return false
	case *ast.Number:
		for _, c := range e.Token.Value {
			if c >= '1' && c <= '9' {
				return true
			}
		}

		return false
	}

	return true
}

// checkDeclaredEnvironment checks a file declaration's ENVIRONMENT options
// this phase applies: DEFAULT_FILE_NAME's value a character-string
// constant, IGNORE_LINE_MARKS's a constant, in a declaration (where there
// is nothing to evaluate an expression in).
func (a *analyzer) checkDeclaredEnvironment(sym *Symbol, set *Attributes) {
	if len(set.Environment) > 0 {
		a.envs = append(a.envs, pendingEnv{sym, set})
	}

	for _, o := range set.Environment {
		switch o.Name {
		case "DEFAULT_FILE_NAME":
			if _, ok := o.Arg().(*ast.String); !ok {
				a.notImpl(o.Pos, "DEFAULT_FILE_NAME in a declaration with a value that isn't a string constant")

				sym.broken = true
			}
		case "IGNORE_LINE_MARKS":
			switch o.Arg().(type) {
			case nil, *ast.BitString, *ast.Number:
			default:
				a.notImpl(o.Pos, "IGNORE_LINE_MARKS in a declaration with a value that isn't a constant")

				sym.broken = true
			}
		}
	}
}

// fileExpr analyzes a file reference (FILE(...)'s, OPEN's, CLOSE's): a file
// constant (its block, FileConst), SYSIN or SYSPRINT used undeclared (made
// file constants of the file block, fileRef), or an expression of type
// FILE, a FILE VARIABLE or parameter. It returns nil when it reported the
// reference.
func (a *analyzer) fileExpr(e ast.Expr) Expr {
	if name, ok := e.(*ast.Name); ok {
		sym := a.find(name)
		if sym == nil || sym.Class == File {
			sym, ok := a.fileRef(name)
			if !ok {
				return nil
			}

			return &FileConst{Sym: sym, Pos: name.Pos}
		}
	}

	value := a.expr(e)

	switch t := value.Type(); {
	case t.Kind == Invalid:
		return nil
	case t.Kind != FileValue:
		a.report("FILEEXPR", e.Position(), t.String())

		return nil
	}

	return value
}

// defaultFile is SYSIN or SYSPRINT where a GET or PUT names no file
// (17.1.1.1, 17.1.2.1): a file constant of the file block.
func (a *analyzer) defaultFile(name string, pos source.Pos) Expr {
	sym, ok := a.fileRef(&ast.Name{Name: name, Pos: pos})
	if !ok {
		return nil
	}

	return &FileConst{Sym: sym, Pos: pos}
}

// open analyzes an OPEN statement (16.1.2): FILE, the description
// attributes (their conflicts are the run time's, after the declaration's
// are merged, PHASE-128's A.3, but those within the statement are
// reported here), TITLE as CHARACTER, LINESIZE and PAGESIZE as integers,
// and ENVIRONMENT's DEFAULT_FILE_NAME and IGNORE_LINE_MARKS.
func (a *analyzer) open(base StmtBase, s *ast.Open) Stmt {
	if !a.checkOptions("OPEN", base.Pos, s.Options) {
		return nil
	}

	stmt := &Open{StmtBase: base}
	ok := true

	for _, o := range s.Options {
		if bit, isAttr := openAttributes[o.Name]; isAttr {
			stmt.Attrs |= bit

			continue
		}

		switch o.Name {
		case "FILE":
			stmt.File = a.fileExpr(o.Arg())
			ok = ok && stmt.File != nil
		case "TITLE":
			stmt.Attrs |= OpenTitle
			stmt.Title = a.textOption(o)
			ok = ok && stmt.Title != nil
		case "LINESIZE":
			stmt.Attrs |= OpenLineSize
			stmt.LineSize = a.integerOption(o)
			ok = ok && stmt.LineSize != nil
		case "PAGESIZE":
			stmt.Attrs |= OpenPageSize
			stmt.PageSize = a.integerOption(o)
			ok = ok && stmt.PageSize != nil
		case "ENVIRONMENT", "ENV":
			ok = a.openEnvironment(stmt, o.Options) && ok
		}
	}

	if conflict := attributeConflict(stmt.Attrs); conflict != "" && ok {
		a.report("OPENCONFLICT", base.Pos, conflict)

		ok = false
	}

	if !ok {
		return nil
	}

	return stmt
}

// attributeConflict names two of an OPEN's attributes that conflict
// (16.1.2.1, the start of chapter 17), "" if none do.
func attributeConflict(bits int) string {
	pairs := []struct {
		a, b int
		text string
	}{
		{FileInput, FileOutput, "INPUT and OUTPUT"},
		{FileInput, FileUpdate, "INPUT and UPDATE"},
		{FileOutput, FileUpdate, "OUTPUT and UPDATE"},
		{FileStream, FileRecord, "STREAM and RECORD"},
		{FileStream, FileKeyed, "STREAM and KEYED"},
		{FileStream, FileDirect, "STREAM and DIRECT"},
		{FileStream, FileSequential, "STREAM and SEQUENTIAL"},
		{FileStream, FileUpdate, "STREAM and UPDATE"},
		{FilePrint, FileInput, "PRINT and INPUT"},
		{FilePrint, FileRecord, "PRINT and RECORD"},
		{FilePrint, FileUpdate, "PRINT and UPDATE"},
		{FilePrint, FileKeyed, "PRINT and KEYED"},
		{FilePrint, FileSequential, "PRINT and SEQUENTIAL"},
		{FilePrint, FileDirect, "PRINT and DIRECT"},
		{FileSequential, FileDirect, "SEQUENTIAL and DIRECT"},
	}

	for _, p := range pairs {
		if bits&p.a != 0 && bits&p.b != 0 {
			return p.text
		}
	}

	return ""
}

// openEnvironment takes an OPEN's ENVIRONMENT options this phase applies;
// the others are read and left for Phase 129.
func (a *analyzer) openEnvironment(stmt *Open, options []*ast.Option) bool {
	list, ok := a.envList(options, false, false)
	stmt.EnvList = append(stmt.EnvList, list...)

	for _, o := range options {
		switch o.Name {
		case "DEFAULT_FILE_NAME":
			stmt.Env |= EnvDefaultName
			stmt.DefaultName = a.textOption(o)
			ok = ok && stmt.DefaultName != nil
		case "IGNORE_LINE_MARKS":
			if o.Arg() == nil || constTrue(o.Arg()) {
				stmt.Env |= EnvIgnoreLineMarks
			}
		}
	}

	return ok
}

// textOption is an option's one argument as a CHARACTER value (TITLE,
// DEFAULT_FILE_NAME): a string as it is; anything else reported.
func (a *analyzer) textOption(o *ast.Option) Expr {
	if o.Arg() == nil {
		a.report("ONEARG", o.Pos, o.Name)

		return nil
	}

	value := a.expr(o.Arg())

	switch t := value.Type(); {
	case t.Kind == Invalid:
		return nil
	case t.Kind == Character:
		return value
	case t.Kind == Picture:
		return picText(value)
	default:
		a.report("OPTIONTYPE", o.Arg().Position(), o.Name, "a character string", t.String())

		return nil
	}
}

// integerOption is an option's one argument as FIXED BINARY(31) (LINESIZE,
// PAGESIZE, SKIP, LINE): an arithmetic value converted, its fraction
// truncated.
func (a *analyzer) integerOption(o *ast.Option) Expr {
	if o.Arg() == nil {
		a.report("ONEARG", o.Pos, o.Name)

		return nil
	}

	return a.integerValue(o.Name, o.Arg())
}

// integerValue is an option's expression as FIXED BINARY(31).
func (a *analyzer) integerValue(name string, e ast.Expr) Expr {
	value := a.integer(a.expr(e))

	switch t := value.Type(); {
	case t.Kind == Invalid:
		return nil
	case !t.IsArithmetic():
		a.report("OPTIONTYPE", e.Position(), name, "an integer", t.String())

		return nil
	}

	converted, ok := a.convertTo(value, Binary(MaxBinary), e.Position(), "")
	if !ok {
		return nil
	}

	return converted
}

// printBuiltin types LINENO(f) or PAGENO(f) (19.2): a file's current line
// or page, FIXED BINARY(15), which GOVAX$PLIRTL keeps (0 for a file never
// opened; a closed file's last).
func (a *analyzer) printBuiltin(c *builtinCall, fn Fn) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	file := a.fileExpr(c.args[0])
	if file == nil {
		return &broken{pos: c.pos}
	}

	return &BuiltinCall{Fn: fn, Args: []Expr{file}, T: Binary(15), Pos: c.pos}
}

// closeStmt analyzes a CLOSE statement (16.1.3): FILE; ENVIRONMENT's
// options take effect at a close (Phase 129).
func (a *analyzer) closeStmt(base StmtBase, s *ast.Close) Stmt {
	if !a.checkOptions("CLOSE", base.Pos, s.Options) {
		return nil
	}

	stmt := &Close{StmtBase: base}
	ok := true

	for _, o := range s.Options {
		switch o.Name {
		case "FILE":
			stmt.File = a.fileExpr(o.Arg())
			ok = ok && stmt.File != nil
		case "ENVIRONMENT", "ENV":
			list, good := a.envList(o.Options, false, true)
			stmt.EnvList = append(stmt.EnvList, list...)
			ok = ok && good
		}
	}

	if !ok {
		return nil
	}

	return stmt
}
