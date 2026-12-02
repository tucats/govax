package sema

import (
	"math/big"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/source"
)

// PL/I's conditions (docs/planning/PHASE-127 - PLI conditions.md, Part
// A): the ON statement establishes an ON-unit for a condition, REVERT
// cancels it, and SIGNAL signals the condition (15.1 to 15.3).
//
// A condition is one of Table 15-1's twelve names, or NAME, govax's
// extension for GET DATA (PHASE-134). Five are a file's (ENDFILE,
// ENDPAGE, KEY, UNDEFINEDFILE, NAME), written with the file in
// parentheses; VAXCONDITION is written with an expression, a VMS condition
// value, evaluated when the ON, REVERT, or SIGNAL statement runs (15.1.4).
// The others take nothing in parentheses (CNDNAMEVAL).
//
// An ON-unit is a block nested in the block whose ON statement establishes
// it: a begin block as written, or, for a single statement, a begin block
// sema makes around it (wrapOnUnit). It runs as a procedure with no
// parameters when PLIGRTL's condition handler finds it (15.1.3), its
// static link the establishing block's frame, so it sees that block's
// variables. It may not RETURN (RETURNON).

// CondCode is a condition's number, as PLIGRTL's condition handler
// knows it (PLIRTL_CONDITION.MAR's table): what an ON-unit cell holds.
type CondCode int

// The conditions, by PLIGRTL's numbers.
const (
	CondNone CondCode = iota
	CondAny
	CondEndfile
	CondEndpage
	CondError
	CondFinish
	CondFixedOverflow
	CondKey
	CondOverflow
	CondUndefinedFile
	CondUnderflow
	CondVax
	CondZeroDivide

	// CondName is NAME, a file's condition: GET DATA found a name it can't
	// assign (PHASE-134's A.7). It is govax's extension from IBM's PL/I,
	// signaled as VMS's own PLI$_NAME.
	CondName

	// CondConversion is IBM's CONVERSION (a govax extension): a character
	// a conversion can't take, signaled as PLI$_CNVERR by the run-time
	// library, whose ON-unit may fix the text with ONSOURCE or ONCHAR
	// for the conversion to begin again. With no ON-unit it is ERROR, as
	// VAX-11 PL/I raises it; ANYCONDITION doesn't take it.
	CondConversion

	// CondSubscriptrange and CondStringrange are IBM's SUBSCRIPTRANGE and
	// STRINGRANGE (govax extensions): under /CHECK=BOUNDS, a subscript
	// outside its bounds, or SUBSTR's position or length outside its
	// string, signaled as its cause (PLI$_SUBRANGEn, PLI$_SUBSTR2 or 3)
	// before the ERROR VAX-11 PL/I raises, which follows if the ON-unit
	// returns. ANYCONDITION doesn't take them.
	CondSubscriptrange
	CondStringrange
)

// conditionNames are Table 15-1's conditions, and NAME, by name. VAX-11
// PL/I's manuals give no abbreviations.
var conditionNames = map[string]CondCode{
	"ANYCONDITION":   CondAny,
	"ENDFILE":        CondEndfile,
	"ENDPAGE":        CondEndpage,
	"ERROR":          CondError,
	"FINISH":         CondFinish,
	"FIXEDOVERFLOW":  CondFixedOverflow,
	"KEY":            CondKey,
	"OVERFLOW":       CondOverflow,
	"UNDEFINEDFILE":  CondUndefinedFile,
	"UNDERFLOW":      CondUnderflow,
	"VAXCONDITION":   CondVax,
	"CONDITION":      CondVax, // IBM's CONDITION(name): its value (programmerCondition)
	"ZERODIVIDE":     CondZeroDivide,
	"NAME":           CondName,
	"CONVERSION":     CondConversion,
	"CONV":           CondConversion,
	"SUBSCRIPTRANGE": CondSubscriptrange,
	"SUBRG":          CondSubscriptrange,
	"STRINGRANGE":    CondStringrange,
	"STRG":           CondStringrange,
}

// conditionValues are the condition values SIGNAL signals for each PL/I
// condition (the User's Guide's Table 17-1, footnote 1: the PLI$_ value of
// the condition's message). PLIMSG has no message for OVERFLOW or
// UNDERFLOW, so theirs are Table 17-1's ONCODE values, SS$_FLTOVF and
// SS$_FLTUND (Part A's A.16, unconfirmed).
var conditionValues = map[CondCode]string{
	CondAny:            "PLI$_ANYCOND",
	CondEndfile:        "PLI$_ENDFILE",
	CondEndpage:        "PLI$_ENDPAGE",
	CondError:          "PLI$_ERROR",
	CondFinish:         "PLI$_FINISH",
	CondFixedOverflow:  "PLI$_FIXOVF",
	CondKey:            "PLI$_KEY",
	CondOverflow:       "SS$_FLTOVF",
	CondUndefinedFile:  "PLI$_UNDFILE",
	CondUnderflow:      "SS$_FLTUND",
	CondZeroDivide:     "PLI$_ZERODIV",
	CondName:           "PLI$_NAME",
	CondConversion:     "PLI$_CNVERR",
	CondSubscriptrange: "PLI$_SUBRANGE",
	CondStringrange:    "PLI$_SUBSTR2",
}

// IsFile reports whether the condition is a file's, written with the
// file in parentheses.
func (c CondCode) IsFile() bool {
	return c == CondEndfile || c == CondEndpage || c == CondKey || c == CondUndefinedFile || c == CondName
}

// SignalValue is the global symbol whose value SIGNAL signals for the
// condition, "" for VAXCONDITION, which signals its expression's value.
func (c CondCode) SignalValue() string { return conditionValues[c] }

// OnCellSize is the bytes of one ON-unit cell in a frame's ON-unit table
// (PLIRTL_CONDITION.MAR): the condition's number, its file's cell or
// VAXCONDITION's value, the ON-unit routine's address, and a longword
// reserved.
const OnCellSize = 16

// OnTableSize is the bytes a block reserves at the top of its frame for its
// ON-unit table: the cells, a cell for each of its n ON statements, then,
// at -4(FP), the count of them. A main procedure always has the count, its
// condition handler (PLIG$MAIN_HANDLER) being there for PL/I's default
// handling; another block with no ON statements has no table.
func (b *Block) OnTableSize() int {
	if b.OnCells == 0 && !b.Main {
		return 0
	}

	return 4 + b.OnCells*OnCellSize
}

// Condition is a condition as ON, REVERT, and SIGNAL name it: Code, and
// for a file's condition File, the file constant, or for VAXCONDITION
// Value, a FIXED BINARY(31) expression.
type Condition struct {
	Code  CondCode
	Name  string
	File  *Symbol
	Value Expr
	Pos   source.Pos

	// FileVar is a file condition's FILE VARIABLE (or parameter), whose
	// value, the file's block, is read when the statement runs; File is
	// nil then.
	FileVar Expr
}

// On is an ON statement (15.1): it establishes Unit, an ON-unit block, for
// Cond in this activation of its block, in the frame's ON-unit table's
// cell Cell (each ON statement of a block its own).
type On struct {
	StmtBase
	Cond *Condition
	Unit *Block
	Cell int
}

// Revert is a REVERT statement (15.2): the block's ON-unit for Cond, if it
// has one, is cancelled.
type Revert struct {
	StmtBase
	Cond *Condition
}

// Signal is a SIGNAL statement (15.3): Cond is signaled.
type Signal struct {
	StmtBase
	Cond *Condition
}

// Resignal is CALL RESIGNAL() (15.4): the ON-unit being run, when it
// ends, passes its condition on to the next ON-unit rather than handling
// it.
type Resignal struct {
	StmtBase
}

// resignal analyzes CALL RESIGNAL, which takes no arguments.
func (a *analyzer) resignal(base StmtBase, name *ast.Name, apply *ast.Apply) Stmt {
	if apply != nil && len(apply.Args) > 0 {
		a.report("BUILTINARGS", name.Pos, name.Name, "no arguments")

		return nil
	}

	return &Resignal{StmtBase: base}
}

// wrapOnUnit makes a single statement that is an ON statement's ON-unit
// into a begin block holding it, so that every ON-unit is a block (15.1.3:
// it runs "as if it were a procedure having no parameters"). It is done
// while the block's declarations are read, before the walk goes into the
// unit, so the begin block is built with the others. A statement that
// can't be an ON-unit (15.1.1: DO, IF, ON, RETURN, SELECT, besides what
// no action may be, which the parser refused) is reported here.
func (a *analyzer) wrapOnUnit(s *ast.On) {
	if s.Unit == nil {
		return
	}

	if _, ok := s.Unit.(*ast.BlockStmt); ok {
		return
	}

	switch u := s.Unit.(type) {
	case *ast.Do, *ast.If, *ast.On, *ast.Return, *ast.Select:
		a.report("BADACTION", u.Base().Pos, diag.Article(statementName(u)), "an ON statement")
		s.Unit = &ast.Null{StmtBase: ast.StmtBase{Pos: u.Base().Pos}}
	}

	pos := s.Unit.Base().Pos
	s.Unit = &ast.BlockStmt{
		StmtBase: ast.StmtBase{Pos: pos},
		Block:    &ast.Block{Kind: ast.Begin, Pos: pos, Body: []ast.Stmt{s.Unit}},
	}
}

// onStatement analyzes an ON statement: its condition, then its ON-unit,
// a block nested in this one that may not RETURN (RETURNON).
func (a *analyzer) onStatement(base StmtBase, s *ast.On) Stmt {
	cond, ok := a.condition(s.Condition)

	unit, isBlock := s.Unit.(*ast.BlockStmt)
	if !isBlock {
		return nil // reported by the parser
	}

	block := a.blocks[unit.Block]
	block.OnUnit = true

	inOnUnit := a.inOnUnit
	a.inOnUnit = true
	a.nested(unit)
	a.inOnUnit = inOnUnit

	// A single statement made a block (wrapOnUnit) has no END: its
	// return is the statement's.
	if unit.Block.End == nil {
		block.EndPos = unit.Pos
	}

	if !ok {
		return nil
	}

	stmt := &On{StmtBase: base, Cond: cond, Unit: block, Cell: a.block.OnCells}
	a.block.OnCells++

	return stmt
}

// revertStatement analyzes a REVERT statement.
func (a *analyzer) revertStatement(base StmtBase, s *ast.Revert) Stmt {
	cond, ok := a.condition(s.Condition)
	if !ok {
		return nil
	}

	return &Revert{StmtBase: base, Cond: cond}
}

// signalStatement analyzes a SIGNAL statement.
func (a *analyzer) signalStatement(base StmtBase, s *ast.Signal) Stmt {
	cond, ok := a.condition(s.Condition)
	if !ok {
		return nil
	}

	return &Signal{StmtBase: base, Cond: cond}
}

// condition analyzes a condition name and what is in its parentheses: a
// file reference for a file's condition, a FIXED BINARY(31) value for
// VAXCONDITION (NOTINTVAL for a value that isn't an integer), and nothing
// for the others (CNDNAMEVAL). ok is false if it was reported.
func (a *analyzer) condition(c *ast.Condition) (*Condition, bool) {
	if c == nil {
		return nil, false
	}

	code, known := conditionNames[c.Name]
	if !known {
		a.report("CONDNAME", c.Pos, c.Name)

		return nil, false
	}

	cond := &Condition{Code: code, Name: c.Name, Pos: c.Pos}

	switch {
	case code.IsFile():
		if c.Arg == nil {
			a.report("CONDFILE", c.Pos, c.Name)

			return nil, false
		}

		name, isName := c.Arg.(*ast.Name)
		if !isName {
			a.notImpl(c.Arg.Position(), "a file reference that isn't a name")

			return nil, false
		}

		file, ok := a.fileRef(name)
		if !ok {
			return nil, false
		}

		// A condition's file is a file block's address, known when
		// compiling for a file constant; a FILE VARIABLE's is read when
		// the ON, REVERT, or SIGNAL runs (FileVar).
		if file.Class != File {
			cond.FileVar = a.fileExpr(name)

			return cond, cond.FileVar != nil
		}

		cond.File = file
	case code == CondVax && c.Name == "CONDITION":
		value, ok := a.programmerCondition(c)
		if !ok {
			return nil, false
		}

		cond.Value = value
	case code == CondVax:
		if c.Arg == nil {
			a.report("CONDVALUE", c.Pos)

			return nil, false
		}

		value := a.expr(c.Arg)
		if t := value.Type(); t.IsArithmetic() && !t.IsInteger() {
			a.report("NOTINTVAL", value.Position())
		}

		converted, ok := a.convertTo(value, Binary(MaxBinary), value.Position(), "")
		if !ok {
			return nil, false
		}

		cond.Value = converted
	case c.Arg != nil:
		a.report("CNDNAMEVAL", c.Arg.Position(), c.Name)

		return nil, false
	}

	return cond, true
}

// The longest strings ONFILE, ONKEY, and DATAFIELD return: a file
// constant's name, a PL/I identifier (31 characters); a key (255, govax's
// choice: an indexed file's longest key); and a GET DATA field (255,
// govax's choice, a longer one cut short).
const (
	OnfileLength    = 31
	OnkeyLength     = 255
	DatafieldLength = 255
)

// onBuiltin types ONCODE(), ONARGSLIST(), ONFILE(), ONKEY() (19.2), or
// DATAFIELD() (PHASE-134's A.7): in an ON-unit (or a begin block in one)
// the condition's value, the handler's argument list, the file's name, the
// key, or the field that raised NAME, which the IR reads
// from the ON-unit's argument list; anywhere else 0, a null pointer, or
// the null string ("If the function is used in any context other than an
// ON-unit, it returns zero").
func (a *analyzer) onBuiltin(c *builtinCall, fn Fn) Expr {
	if !a.argCount(c, 0, 0) {
		return &broken{pos: c.pos}
	}

	t := map[Fn]Type{
		FnOncode:     Binary(MaxBinary),
		FnOnargslist: pointerType,
		FnOnfile:     VaryingChar(OnfileLength),
		FnOnkey:      VaryingChar(OnkeyLength),
		FnDatafield:  VaryingChar(DatafieldLength),
		FnOnsource:   VaryingChar(OnkeyLength),
		FnOnchar:     VaryingChar(1),
	}[fn]

	if !a.inOnUnit {
		switch fn {
		case FnOncode:
			return &Const{T: Binary(MaxBinary), Value: big.NewInt(0), Pos: c.pos, Converted: true}
		case FnOnargslist:
			return &Const{T: pointerType, Value: big.NewInt(0), Text: "NULL()", Pos: c.pos, Converted: true}
		}

		return &Const{T: Char(0), Text: "", Pos: c.pos}
	}

	return &BuiltinCall{Fn: fn, T: t, Pos: c.pos}
}

// CondConst is a programmer-named condition's value (IBM's CONDITION, a
// govax extension): the address of an external datum of its name, the
// same in every module of a program, which VAXCONDITION's machinery
// signals and matches. The datum is a quadword's, so the address's low
// three bits, a condition value's severity, are 0, a warning: one no
// ON-unit takes is reported and the program goes on, as IBM's default
// action is.
type CondConst struct {
	Sym *Symbol
	Pos source.Pos
}

func (e *CondConst) Type() Type           { return Binary(MaxBinary) }
func (e *CondConst) Position() source.Pos { return e.Pos }

// programmerCondition is ON, SIGNAL, or REVERT CONDITION(name)'s value: the
// condition name's, declared CONDITION, or declared now, contextually, in
// the outermost block if it isn't (IBM's rule), EXTERNAL.
func (a *analyzer) programmerCondition(c *ast.Condition) (Expr, bool) {
	name, ok := c.Arg.(*ast.Name)
	if !ok {
		a.report("CONDNAMEARG", c.Pos)

		return nil, false
	}

	sym := a.find(name)
	if sym == nil {
		sym = &Symbol{Name: name.Name, Class: ConditionName, Pos: name.Pos, Contextual: true, External: true,
			Type: Binary(MaxBinary)}
		a.declareIn(a.outer, sym)
	}

	if sym.Class != ConditionName {
		a.report("NOTCONDITION", name.Pos, name.Name, sym.describe())

		return nil, false
	}

	return &CondConst{Sym: sym, Pos: name.Pos}, true
}
