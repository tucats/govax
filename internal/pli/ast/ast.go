package ast

import (
	"github.com/tucats/govax/internal/pli/lex"
	"github.com/tucats/govax/internal/pli/source"
)

// File is one compilation: the external procedures it holds, in order.
type File struct {
	// Procedures are the external procedures (7.1).
	Procedures []*Block

	// Outside are the statements found outside every procedure, in order:
	// declarations there are 11.1.4's (Phase 121's), anything else an
	// error. The parser keeps them for sema to judge.
	Outside []Stmt
}

// BlockKind is what kind of block a Block is.
type BlockKind int

// The kinds of block. Only procedures for now; BEGIN blocks come with
// Phase 125.
const (
	Procedure BlockKind = iota
)

// Block is a procedure: its PROCEDURE statement, its statements, and its
// END.
type Block struct {
	Kind BlockKind

	// Pos is where the PROCEDURE statement starts (its label).
	Pos source.Pos

	// Label is the procedure's name, its PROCEDURE statement's label, in
	// capitals, and LabelPos where it stands. A procedure must have one
	// (13.1.1); the parser reports one without it.
	Label    string
	LabelPos source.Pos

	// Prefixes are the PROCEDURE statement's condition prefixes, if any.
	Prefixes []*Name

	// Params are the parameter names in the PROCEDURE statement's
	// parentheses, Returns its RETURNS attributes, and Options its OPTIONS
	// keywords (MAIN). Each Attr keeps the keyword and its arguments.
	Params  []*Name
	Returns []*Attr
	Options []*Attr

	// Others are the PROCEDURE statement's other options (RECURSIVE,
	// REDUCIBLE, ...), for sema to report.
	Others []*Attr

	// Body is the procedure's statements, in order.
	Body []Stmt

	// End is the END statement that ends the procedure, or nil if the
	// program ended first (reported).
	End *End
}

// End is an END statement, kept by the group or block it ends.
type End struct {
	Pos source.Pos

	// Name is the identifier after END, in capitals, or "" if none, and
	// NamePos where it stands.
	Name    string
	NamePos source.Pos

	// Label is the END statement's own label, if it has one.
	Label string
}

// Stmt is a statement.
type Stmt interface {
	// Base is the parts every statement has.
	Base() *StmtBase
}

// StmtBase is what every statement has.
type StmtBase struct {
	// Pos is where the statement starts: its first prefix, label, or
	// keyword.
	Pos source.Pos

	// Label is the statement's label, in capitals, or "" if it has none,
	// and LabelPos where it stands. A statement has at most one (7.2.1).
	Label    string
	LabelPos source.Pos

	// Prefixes are the condition prefixes before the label, as
	// (SUBSCRIPTRANGE): in order.
	Prefixes []*Name
}

// Base returns the statement's StmtBase.
func (b *StmtBase) Base() *StmtBase { return b }

// Assign is an assignment, A = expression; or A, B = expression; (12.1).
type Assign struct {
	StmtBase
	Targets []Expr
	Value   Expr
}

// Declare is a DECLARE (or DCL) statement (11.1).
type Declare struct {
	StmtBase
	Items []*DeclItem
}

// DeclItem is one declaration in a DECLARE statement: a name with its
// attributes, or a factored list of declarations sharing attributes
// (11.1.3), as DECLARE (A, B FIXED) BINARY(15).
type DeclItem struct {
	Pos source.Pos

	// Level is a structure level number before the name, as the 1 in
	// DECLARE 1 S, 2 A ...; 0 if none (Phase 126's).
	Level int

	// Name is the declared name, nil for a factored list.
	Name *Name

	// Dims are the array bounds after the name, as A(10) or A(0:9);
	// nil if none (Phase 121's).
	Dims []*Bound

	// Factored are the declarations inside a factored list's parentheses,
	// each with attributes of its own, which those outside add to.
	Factored []*DeclItem

	// Attrs are the attributes written after the name or list, in order.
	Attrs []*Attr
}

// Bound is one dimension of an array declaration: Lower (nil if not
// written) and Upper, or Star for (*).
type Bound struct {
	Lower, Upper Expr
	Star         bool
}

// Attr is one attribute or option, as written: a keyword with what follows
// it.
type Attr struct {
	// Name is the keyword in capitals (FIXED, BINARY, INITIAL), and Pos
	// where it stands.
	Name string
	Pos  source.Pos

	// Args are the expressions in parentheses after the keyword, as the
	// 31 of BINARY(31); nil if there were no parentheses, empty for ().
	Args   []Expr
	Parens bool

	// Initial are an INITIAL attribute's items.
	Initial []*InitItem

	// Raw is the text in the parentheses of an attribute whose argument
	// isn't a list of expressions (ENTRY(FIXED, CHAR), say), kept only to
	// be shown.
	Raw string

	// Then is what follows an attribute that takes an operand without
	// parentheses: PICTURE's string, LIKE's and DEFINED's reference.
	Then Expr
}

// InitItem is one item of an INITIAL list (11.1.5): a value, perhaps with
// an iteration factor before it, as (3) 0; or * for an element left
// uninitialized.
type InitItem struct {
	Pos    source.Pos
	Factor Expr // the iteration factor, or nil
	Star   bool // the item is *
	Value  Expr // the value, nil if Star or Inner

	// Inner is the item after a factor that is itself factored, as the
	// (3)0 of (2)(3)0.
	Inner *InitItem
}

// If is an IF statement (14.4): IF test THEN action [ELSE action].
type If struct {
	StmtBase
	Test Expr
	Then Stmt
	Else Stmt // nil if there is no ELSE clause
}

// DoKind is what kind of DO a Do is.
type DoKind int

// The kinds of DO (14.1).
const (
	// DoGroup is a simple DO; ... END;, run once.
	DoGroup DoKind = iota

	// DoWhile is DO WHILE (test), DO UNTIL (test), or both.
	DoWhile

	// DoControlled is DO variable = specification, ...;
	DoControlled
)

// Do is a DO statement and the group it begins, up to its END (14.1).
type Do struct {
	StmtBase
	Kind DoKind

	// While and Until are a DoWhile's tests (either may be nil).
	While, Until Expr

	// Var is a DoControlled's control variable, and Specs its
	// specifications, separated by commas (DO I = 1 TO 5, 10;).
	Var   Expr
	Specs []*DoSpec

	// Body is the group's statements.
	Body []Stmt

	// End is the group's END statement, or nil if the program ended first
	// (reported).
	End *End
}

// DoSpec is one specification of a controlled DO: start [TO end] [BY step]
// (in either order) or start REPEAT next, each perhaps with WHILE and UNTIL
// clauses.
type DoSpec struct {
	Pos          source.Pos
	Start        Expr
	To, By       Expr // nil if not written
	Repeat       Expr // nil if not written
	While, Until Expr // nil if not written
	ByBeforeTo   bool // BY was written before TO
}

// Put is a PUT statement (17.1.2): its options in the order written.
type Put struct {
	StmtBase
	Options []*PutOption
}

// PutOption is one option of a PUT statement: SKIP[(n)], PAGE, LINE(n),
// FILE(f), STRING(s), OPTIONS(...), or a data list, LIST(...), EDIT(...)
// (...), or DATA(...).
type PutOption struct {
	// Name is the option's keyword in capitals, and Pos where it stands.
	Name string
	Pos  source.Pos

	// Arg is the expression in parentheses after SKIP, LINE, FILE, or
	// STRING; nil if none.
	Arg Expr

	// Items are a data list's items.
	Items []Expr

	// Raw is the text of what the parser kept only to show: EDIT's format
	// lists, OPTIONS's argument.
	Raw string
}

// Return is a RETURN statement (13.1.6), with its value if one is given.
type Return struct {
	StmtBase
	Value Expr // nil for RETURN;
}

// Stop is a STOP statement (14.8).
type Stop struct {
	StmtBase
}

// Null is the null statement, a semicolon alone (14.9).
type Null struct {
	StmtBase
}

// Pending is a statement PL/I has and the compiler doesn't compile yet: sema
// reports it by its keyword. A pending statement that opens a group holds
// the statements up to its END.
type Pending struct {
	StmtBase

	// Keyword is the statement's keyword in capitals (GOTO for GO TO), and
	// KeywordPos where it stands.
	Keyword    string
	KeywordPos source.Pos

	// Body and End are the group a BEGIN, SELECT, internal PROCEDURE, or ON
	// unit's BEGIN opens, or a WHEN's or OTHERWISE's action; nil otherwise.
	Body []Stmt
	End  *End
}

// Bad is a statement the parser couldn't read, already reported. If it
// began with a keyword that opens a group (DO, say) its group is still
// parsed, so the group's END isn't taken for another's.
type Bad struct {
	StmtBase
	Body []Stmt
	End  *End
}

// Expr is an expression.
type Expr interface {
	// Position is where the expression's first token stands.
	Position() source.Pos
}

// Name is an identifier: a variable, a function, a label, or a keyword in a
// place that takes one.
type Name struct {
	Pos  source.Pos
	Name string // in capitals
}

// Number is an arithmetic constant: Kind is lex.Number, lex.Float, or
// lex.BinaryNumber, and Token has its text, value, precision, and scale.
type Number struct {
	Token lex.Token
}

// String is a character-string constant, Token its lexer token (its value
// and replication factor).
type String struct {
	Token lex.Token
}

// BitString is a bit-string constant, Token its lexer token.
type BitString struct {
	Token lex.Token
}

// Prefix is a prefix operation, Op one of lex.Plus, lex.Minus, lex.Not.
type Prefix struct {
	Pos     source.Pos
	Op      lex.Kind
	Operand Expr
}

// Infix is an infix operation: arithmetic, comparison, concatenation, or
// logical, Op its operator's kind and OpPos where it stands.
type Infix struct {
	Op          lex.Kind
	OpPos       source.Pos
	Left, Right Expr
}

// Apply is a reference with arguments, Fn(Args...): an array element, a
// function reference, or a built-in's, which sema tells apart.
type Apply struct {
	Fn   Expr
	Args []Expr
}

// Qualified is a structure member reference, Base.Field (Phase 126's).
type Qualified struct {
	Base     Expr
	Field    string
	FieldPos source.Pos
}

// Locate is a pointer-qualified reference, Pointer->Target (Phase 126's).
type Locate struct {
	Pointer, Target Expr
}

// Star is an asterisk standing as an argument, as A(*, 1).
type Star struct {
	Pos source.Pos
}

// DataDo is a repetitive data list item, (A(I) DO I = 1 TO 5), kept only as
// text until Phase 128.
type DataDo struct {
	Pos source.Pos
	Raw string
}

// BadExpr is a token the lexer couldn't read, already reported, standing where
// an operand would.
type BadExpr struct {
	Token lex.Token
}

// Position returns where the expression starts.
func (e *Name) Position() source.Pos      { return e.Pos }
func (e *Number) Position() source.Pos    { return e.Token.Pos }
func (e *String) Position() source.Pos    { return e.Token.Pos }
func (e *BitString) Position() source.Pos { return e.Token.Pos }
func (e *Prefix) Position() source.Pos    { return e.Pos }
func (e *Infix) Position() source.Pos     { return e.Left.Position() }
func (e *Apply) Position() source.Pos     { return e.Fn.Position() }
func (e *Qualified) Position() source.Pos { return e.Base.Position() }
func (e *Locate) Position() source.Pos    { return e.Pointer.Position() }
func (e *Star) Position() source.Pos      { return e.Pos }
func (e *DataDo) Position() source.Pos    { return e.Pos }
func (e *BadExpr) Position() source.Pos   { return e.Token.Pos }
