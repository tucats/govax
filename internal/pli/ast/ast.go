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
	// declarations there are 11.1.4's, anything else an error. The parser
	// keeps them for sema to judge.
	Outside []Stmt

	// Parenthesized are the expressions written in parentheses of their
	// own, (X): an argument so written is passed as a dummy argument with
	// no warning (13.1.8.2).
	Parenthesized map[Expr]bool
}

// BlockKind is what kind of block a Block is.
type BlockKind int

// The kinds of block (7.1): a procedure, external or internal, and a
// begin block.
const (
	Procedure BlockKind = iota
	Begin
)

// Block is a procedure or a begin block: its PROCEDURE or BEGIN
// statement, its statements, and its END. An external procedure is one of
// File.Procedures; an internal procedure or a begin block stands where it
// was written in its parent's statements, as a BlockStmt.
type Block struct {
	Kind BlockKind

	// Pos is where the PROCEDURE or BEGIN statement starts (its label).
	Pos source.Pos

	// Label is the block's label in capitals, LabelPos where it stands: a
	// procedure's name, which it must have (13.1.2; the parser reports one
	// without it), or a begin block's optional label.
	Label    string
	LabelPos source.Pos

	// Params are the parameter names in the PROCEDURE statement's
	// parentheses (nil if there were none), Returns its RETURNS
	// descriptor's attributes, and Options its OPTIONS (MAIN, IDENT(...),
	// UNDERFLOW).
	Params  []*Name
	Returns []*Attr
	Options []*Option

	// Others are the PROCEDURE statement's other words (RECURSIVE, or
	// anything else), for sema to judge.
	Others []*Attr

	// Body is the block's statements, in order.
	Body []Stmt

	// End is the END statement that ends the block, or nil if the program
	// ended first (reported).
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
	// Pos is where the statement starts: its label or its keyword.
	Pos source.Pos

	// Label is the statement's label, in capitals, or "" if it has none,
	// and LabelPos where it stands. A statement has at most one (7.2.1).
	Label    string
	LabelPos source.Pos

	// LabelSubscript is the constant subscript of a label written as
	// PART(2):, which makes the label an element of the label array PART
	// (14.6.1); nil for a plain label.
	LabelSubscript Expr
}

// Base returns the statement's StmtBase.
func (b *StmtBase) Base() *StmtBase { return b }

// BlockStmt is an internal procedure or a begin block standing among its
// parent's statements: a begin block is executed where it stands (14.2),
// an internal procedure passed over (13.1). The statement's label is the
// block's.
type BlockStmt struct {
	StmtBase
	Block *Block
}

// Assign is an assignment, A = expression; or A, B = expression; (12.1).
type Assign struct {
	StmtBase
	Targets []Expr
	Value   Expr

	// Op is a compound assignment's operator, IBM's (+ for X += 1, the
	// target given X + (1)), at OpPos; 0 for a plain assignment.
	Op    lex.Kind
	OpPos source.Pos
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
	// DECLARE 1 S, 2 A ...; 0 if none.
	Level int

	// Name is the declared name, nil for a factored list.
	Name *Name

	// Dims are the array bounds after the name or the factored list, as
	// A(10) or A(0:9); nil if none.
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
	// An extent may be a Refer (CHARACTER(20 REFER(I))).
	Args   []Expr
	Parens bool

	// Initial are an INITIAL attribute's items.
	Initial []*InitItem

	// Descriptors are an ENTRY attribute's parameter descriptors, or a
	// RETURNS attribute's one returns descriptor (13.1.7, 13.2.1.1).
	Descriptors []*Descriptor

	// Options are the options in an ENVIRONMENT or OPTIONS attribute's
	// parentheses.
	Options []*Option

	// Then is what follows an attribute that takes an operand without
	// parentheses: PICTURE's string, LIKE's and DEFINED's reference.
	Then Expr
}

// Descriptor is a parameter or returns descriptor: the attributes of an
// entry's parameter or value with no name (13.1.8.1). A structure's
// descriptor is several, each with a level, as ENTRY (1, 2 FIXED, 2
// CHARACTER(40)); an array's has its bounds first, as ENTRY ((*) FIXED).
type Descriptor struct {
	Pos   source.Pos
	Level int
	Dims  []*Bound
	Attrs []*Attr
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

	// While and Until are a DoWhile's tests (either may be nil, and both
	// are for IBM's DO LOOP and DO FOREVER).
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

	// Thru is IBM's UPTHRU's or, with Down, DOWNTHRU's limit, tested after
	// each pass; nil if not written.
	Thru Expr
	Down bool
}

// Select is a SELECT group (14.5): its WHEN clauses in order, then its
// OTHERWISE clause if it has one, then its END.
type Select struct {
	StmtBase

	// Subject is IBM's SELECT (expression)'s, a govax extension: each
	// WHEN's expressions compared with it; nil for SELECT;.
	Subject Expr

	Whens     []*When
	Otherwise *When // nil if there is none
	End       *End  // nil if the program ended first (reported)
}

// When is a SELECT group's WHEN (test, ...) action, or its OTHERWISE
// action (Tests nil).
type When struct {
	Pos    source.Pos
	Tests  []Expr
	Action Stmt
}

// Entry is an ENTRY statement (13.1.3): label: ENTRY [(params)]
// [RETURNS(descriptor)]; the label is the entry's name.
type Entry struct {
	StmtBase
	KeywordPos source.Pos
	Params     []*Name // nil if there were no parentheses
	Returns    []*Attr
	Others     []*Attr
}

// Call is a CALL statement (13.1.4): Target is the entry reference, a Name,
// or an Apply holding the arguments (CALL X(); is an Apply with none).
type Call struct {
	StmtBase
	Target Expr
}

// Goto is a GOTO or GO TO statement (14.6), Target its label reference.
type Goto struct {
	StmtBase
	Target Expr
}

// Leave is a LEAVE statement (14.7), Target its label reference or nil;
// with Iterate, an ITERATE statement, IBM's, which goes on to its DO
// group's next pass rather than leaving it.
type Leave struct {
	StmtBase
	Target  Expr
	Iterate bool
}

// Allocate is an ALLOCATE (ALLOC) statement (9.5.3): one based or
// controlled variable, and SET's pointer reference or nil.
type Allocate struct {
	StmtBase
	Target Expr
	Set    Expr

	// Also are IBM's further items, ALLOCATE A SET(P), B SET(Q); (a
	// govax extension), each allocated in turn after this one.
	Also []*Allocate
}

// Free is a FREE statement (9.5.4).
type Free struct {
	StmtBase
	Target Expr

	// Also are IBM's further items, FREE A, B; (a govax extension).
	Also []Expr
}

// Condition is a condition name as ON, REVERT, and SIGNAL take it
// (15.1.4): ENDFILE(file), VAXCONDITION(expression), ERROR, and the rest;
// Arg is what is in the parentheses, or nil.
type Condition struct {
	Name string
	Pos  source.Pos
	Arg  Expr
}

// On is an ON statement (15.1): the condition and its on-unit, a
// statement or a begin block (a BlockStmt). Unit is nil only when it
// couldn't be read (reported).
type On struct {
	StmtBase
	Condition *Condition
	Unit      Stmt
}

// Revert is a REVERT statement (15.2).
type Revert struct {
	StmtBase
	Condition *Condition
}

// Signal is a SIGNAL statement (15.3).
type Signal struct {
	StmtBase
	Condition *Condition
}

// Format is a FORMAT statement (17.1.3): label: FORMAT (format-list);.
type Format struct {
	StmtBase
	Items []*FormatItem
}

// FormatItem is one item of a format list (Table 17-1): an item, as A(5),
// F(8,2), P'999V.99', SKIP, or R(label), or a parenthesized group of
// items; either perhaps with an iteration factor before it.
type FormatItem struct {
	Pos    source.Pos
	Factor Expr // the iteration factor, or nil

	// Name is the item's keyword in capitals (A, B3, COLUMN, ...), "" for
	// a group; Args are its parenthesized arguments (Parens says whether
	// there were parentheses), and Picture a P item's picture.
	Name    string
	Args    []Expr
	Parens  bool
	Picture *String

	// Group is a group's items.
	Group []*FormatItem
}

// Option is one option of an I/O statement (GET, PUT, OPEN, CLOSE, READ,
// WRITE, REWRITE, DELETE), or of an ENVIRONMENT or OPTIONS list: a keyword
// with what follows it, as written. Which options a statement takes is
// sema's to judge.
type Option struct {
	// Name is the option's keyword in capitals, and Pos where it stands.
	Name string
	Pos  source.Pos

	// Args are the expressions in parentheses after the keyword, as
	// FILE(F) or SKIP(2); Parens says whether there were parentheses.
	Args   []Expr
	Parens bool

	// Items are a LIST's, EDIT's, or DATA's data list (nil for DATA with
	// none), and Format EDIT's format list (17.1.1, 17.1.2).
	Items  []Expr
	Format []*FormatItem

	// Options are what an ENVIRONMENT or OPTIONS option holds.
	Options []*Option
}

// Arg is the option's one argument, or nil if it has not exactly one.
func (o *Option) Arg() Expr {
	if len(o.Args) == 1 {
		return o.Args[0]
	}

	return nil
}

// Put is a PUT statement (17.1.2): its options in the order written.
type Put struct {
	StmtBase
	Options []*Option
}

// Get is a GET statement (17.1.1): its options in the order written.
type Get struct {
	StmtBase
	Options []*Option
}

// Open is an OPEN statement (16.1.2): FILE(f) and the file's attributes
// and options, in the order written.
type Open struct {
	StmtBase
	Options []*Option
}

// Close is a CLOSE statement (16.1.3).
type Close struct {
	StmtBase
	Options []*Option
}

// RecordIO is a READ, WRITE, REWRITE, or DELETE statement (18.1), Keyword
// which, and its options in the order written.
type RecordIO struct {
	StmtBase
	Keyword    string
	KeywordPos source.Pos
	Options    []*Option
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

// Qualified is a structure member reference, Base.Field.
type Qualified struct {
	Base     Expr
	Field    string
	FieldPos source.Pos
}

// Locate is a pointer-qualified reference, Pointer->Target.
type Locate struct {
	Pointer, Target Expr
}

// Star is an asterisk standing as an argument, as A(*, 1).
type Star struct {
	Pos source.Pos
}

// Omitted is an argument left out, nothing between its commas, as the
// second of SYS$ASCTIM(,TIME,,) (the 1983 manual's B.2.3): allowed only in
// a call of an entry declared OPTIONS(VARIABLE), where it passes a zero
// longword, which a VMS routine reads as an argument not given.
type Omitted struct {
	Pos source.Pos
}

// Refer is an extent with the REFER option (10.2.2.2), Value REFER
// (Object): the length, bound, or area size a based structure is allocated
// with, and the member that holds it afterwards.
type Refer struct {
	Value  Expr
	Object Expr
}

// DataDo is a repetitive data list item (17.1.1.1), (A(I), B(I) DO I = 1
// TO 5): its items, each an expression or a DataDo, then its control
// variable and specifications, as a controlled DO's.
type DataDo struct {
	Pos   source.Pos
	Items []Expr
	Var   Expr
	Specs []*DoSpec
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

// Analyzed is an expression sema has already analyzed, standing in an
// expression sema builds of other built-ins (one IBM's PL/I defines in
// terms of VAX-11 PL/I's, such as LEFT): Value is sema's, returned as it
// is. The parser never makes one.
type Analyzed struct {
	Value any
	Pos   source.Pos
}

func (e *Analyzed) Position() source.Pos { return e.Pos }
func (e *Omitted) Position() source.Pos   { return e.Pos }
func (e *Refer) Position() source.Pos     { return e.Value.Position() }
func (e *DataDo) Position() source.Pos    { return e.Pos }
func (e *BadExpr) Position() source.Pos   { return e.Token.Pos }
