package sema

import (
	"math/big"

	"github.com/tucats/govax/internal/pli/source"
)

// Program is a compilation's analyzed procedures.
type Program struct {
	Procedures []*Block
}

// Block is an analyzed procedure: its names, its frame, and its typed
// statements. Only external procedures for now; BEGIN blocks and internal
// procedures (Phase 125) will have a Parent.
type Block struct {
	// Name is the procedure's name, and Pos where its PROCEDURE statement
	// starts.
	Name string
	Pos  source.Pos

	// Main is whether the procedure has OPTIONS(MAIN), where RUN starts
	// the program.
	Main bool

	// Symbols are the block's names in the order they were declared (a
	// DECLARE's, a label's) or, for a name used without a declaration,
	// first used.
	Symbols []*Symbol

	// FrameSize is how many bytes the block's AUTOMATIC variables take
	// below FP, rounded to a longword. Later passes add their own
	// temporaries beneath them.
	FrameSize int

	// Body is the procedure's statements, END excepted.
	Body []Stmt

	// EndPos is where the procedure's END statement stands (the program's
	// return when control reaches it).
	EndPos source.Pos

	names map[string]*Symbol
}

// Lookup returns the block's symbol named name (in capitals), or nil.
func (b *Block) Lookup(name string) *Symbol {
	return b.names[name]
}

// Class is what a name is.
type Class int

// The classes of name in the subset.
const (
	// Variable is an AUTOMATIC scalar variable.
	Variable Class = iota

	// Label is a label constant: the label of a statement in the block
	// (7.2.1). Nothing uses one in the subset (GOTO is Phase 125's).
	Label
)

// Symbol is one name of a block.
type Symbol struct {
	Name  string
	Class Class

	// Pos is where the name was declared: its DECLARE's mention, its
	// label, or its first use if it was never declared.
	Pos source.Pos

	// Attributes is the attribute set declared for the name (nil for a
	// label, or a name never declared).
	Attributes *Attributes

	// Type is a variable's type.
	Type Type

	// Implicit is whether a variable was never declared (11.1.1: it is
	// FIXED BINARY(31) AUTOMATIC, with a warning), and Defaulted whether it
	// was declared with no attributes (the same type, its own warning).
	Implicit, Defaulted bool

	// Initial is a variable's INITIAL value, a constant already converted
	// to the variable's type; nil if it has none. The block's entry code
	// assigns it at each activation (11.1.5).
	Initial *Const

	// Offset is a variable's place in the frame, a negative displacement
	// from FP.
	Offset int

	// broken is set on a variable whose declaration was reported wrong:
	// its uses report nothing more.
	broken bool
}

// Stmt is an analyzed statement.
type Stmt interface {
	// Base is the parts every statement has.
	Base() *StmtBase
}

// StmtBase is what every analyzed statement has: where it starts and its
// label.
type StmtBase struct {
	Pos   source.Pos
	Label string
}

// Base returns the statement's StmtBase.
func (b *StmtBase) Base() *StmtBase { return b }

// Assign is an assignment: Value converted to each target's type in turn
// (12.1). A FIXED DECIMAL constant is already converted to FIXED BINARY.
type Assign struct {
	StmtBase
	Targets []*Symbol
	Value   Expr
}

// If is IF Test THEN Then ELSE Else; Else is nil without an ELSE clause.
type If struct {
	StmtBase
	Test       Expr
	Then, Else Stmt
}

// DoKind is the kind of a Do, as in the syntax tree.
type DoKind int

// The kinds of DO the subset compiles (14.1).
const (
	DoGroup DoKind = iota
	DoWhile
	DoControlled
)

// Do is a DO group. A DoWhile has While; a DoControlled has Var, Start, To,
// and By (To nil for DO v = start;, which runs once; By nil for a step of
// 1). The limit and step are evaluated once, after the start (A.4).
type Do struct {
	StmtBase
	Kind       DoKind
	While      Expr
	Var        *Symbol
	Start, To  Expr
	By         Expr
	Body       []Stmt
	EndPos     source.Pos
	ByBeforeTo bool
}

// Put is PUT [SKIP[(n)]] [LIST(items)] to SYSPRINT. Skip is the number of
// lines SKIP moves (0 without SKIP), done before the items (17.1.2). Each
// item is FIXED BINARY, FIXED DECIMAL (a constant), or CHARACTER.
type Put struct {
	StmtBase
	Skip  int
	Items []Expr
}

// Return is RETURN; the main procedure's end.
type Return struct {
	StmtBase
}

// Stop is STOP; the program's end, wherever it is (14.8).
type Stop struct {
	StmtBase
}

// Null is the null statement.
type Null struct {
	StmtBase
}

// Expr is a typed expression.
type Expr interface {
	// Type is the expression's type.
	Type() Type

	// Position is where the expression's first token stands.
	Position() source.Pos
}

// Op is an operation of a Unary, Arith, Compare, or Logical.
type Op int

// The operations.
const (
	Add Op = iota
	Sub
	Mul
	Div
	Neg
	Not
	And
	Or
	Eq
	Ne
	Lt
	Le
	Gt
	Ge
)

// opNames are the operations as PL/I writes them.
var opNames = [...]string{"+", "-", "*", "/", "-", "^", "&", "|", "=", "^=", "<", "<=", ">", ">="}

// String is the operation as PL/I writes it.
func (o Op) String() string { return opNames[o] }

// Const is a constant: a FIXED value (Value), a CHARACTER one (Text), or a
// BIT(1) one (Value 0 or 1).
type Const struct {
	T     Type
	Value *big.Int
	Text  string
	Pos   source.Pos

	// Converted is set on a FIXED BINARY constant made from a decimal one
	// where it met a binary operand, a binary target, or a test against
	// one (the compiler's conversion: "The review").
	Converted bool
}

// Ref is a reference to a variable.
type Ref struct {
	Sym *Symbol
	Pos source.Pos
}

// Unary is -Operand (FIXED BINARY) or ^Operand (BIT(1)).
type Unary struct {
	Op      Op
	Operand Expr
	T       Type
	Pos     source.Pos
}

// Arith is Left Op Right for Add, Sub, Mul, and Div on FIXED BINARY
// values, T their derived type (A.3.3). A decimal constant operand has
// been converted to binary.
type Arith struct {
	Op          Op
	Left, Right Expr
	T           Type
}

// Compare is a comparison, BIT(1). Its operands are both FIXED BINARY
// (compared as longwords) or both CHARACTER (the shorter padded with
// blanks, 12.2.2).
type Compare struct {
	Op          Op
	Left, Right Expr
}

// Logical is Left & Right or Left | Right on BIT(1) values, which a test
// may stop evaluating once it knows the result (12.3).
type Logical struct {
	Op          Op
	Left, Right Expr
}

// Type returns the expression's type.
func (e *Const) Type() Type   { return e.T }
func (e *Ref) Type() Type     { return e.Sym.Type }
func (e *Unary) Type() Type   { return e.T }
func (e *Arith) Type() Type   { return e.T }
func (e *Compare) Type() Type { return bit1 }
func (e *Logical) Type() Type { return bit1 }

// Position returns where the expression starts.
func (e *Const) Position() source.Pos   { return e.Pos }
func (e *Ref) Position() source.Pos     { return e.Pos }
func (e *Unary) Position() source.Pos   { return e.Pos }
func (e *Arith) Position() source.Pos   { return e.Left.Position() }
func (e *Compare) Position() source.Pos { return e.Left.Position() }
func (e *Logical) Position() source.Pos { return e.Left.Position() }

// broken is the expression standing for one already reported: its type is
// Invalid, and nothing reports anything about it again.
type broken struct {
	pos source.Pos
}

func (e *broken) Type() Type           { return invalid }
func (e *broken) Position() source.Pos { return e.pos }
