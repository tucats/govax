package sema

import (
	"math/big"

	"github.com/tucats/govax/internal/pli/ast"
	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/vaxfloat"
)

// Program is a compilation's analyzed blocks: the file block, which holds
// what is declared outside every procedure, and the external procedures in
// it, each holding its nested blocks.
type Program struct {
	// File is the file block (A.4): the scope around the external
	// procedures, holding their entry constants, the declarations outside
	// every procedure (11.1.4), and SYSIN and SYSPRINT when used.
	File *Block

	// Procedures are the external procedures, in order.
	Procedures []*Block
}

// BlockKind is what kind of block a Block is.
type BlockKind int

// The kinds of block: the file block around the external procedures, a
// procedure (external or internal), and a begin block (7.1).
const (
	FileBlock BlockKind = iota
	ProcedureBlock
	BeginBlock
)

// Block is an analyzed block: its names, its frame, its typed statements,
// and the blocks nested in it. Each is a scope (11.2): a name declared in
// it hides one of the same name in the blocks around it, in it and in the
// blocks it contains.
type Block struct {
	Kind BlockKind

	// Name is a procedure's name, or a begin block's label ("" if it has
	// none), and Pos where its PROCEDURE or BEGIN statement starts.
	Name string
	Pos  source.Pos

	// Parent is the block around this one, nil for the file block; Blocks
	// are the blocks nested directly in it, in the order written.
	Parent *Block
	Blocks []*Block

	// Main is whether the procedure has OPTIONS(MAIN), where RUN starts
	// the program.
	Main bool

	// Signature is a procedure's PROCEDURE statement's parameters and
	// RETURNS (entries.go); Entries are its ENTRY statements' entry
	// points, in the order written.
	Signature
	Entries []*EntryPoint

	// Mixed is set on a function with an entry point that is a
	// subroutine (entryReturns): a RETURN with no value, or its END, then
	// returns no value.
	Mixed bool

	// UsesLink is set on a nested block whose code, or a block's nested in
	// it, reaches a variable, label, or procedure of a block around it, so
	// that it needs the static link its caller gives it.
	UsesLink bool

	// Underflow is whether the procedure has OPTIONS(UNDERFLOW): a
	// floating result too small for its format is then the UNDERFLOW
	// condition, not zero (15.1.4), which the PSW's FU bit makes the
	// hardware's floating underflow trap.
	Underflow bool

	// OnCells is how many ON statements the block's own statements have,
	// each a cell of its frame's ON-unit table (conditions.go); OnUnit is
	// set on a block that is an ON statement's ON-unit.
	OnCells int
	OnUnit  bool

	// Symbols are the block's names in the order they were declared (a
	// DECLARE's, a label's, a nested procedure's) or, for a name used
	// without a declaration, first used.
	Symbols []*Symbol

	// FrameSize is how many bytes the block's AUTOMATIC variables take
	// below FP, rounded to a longword. Later passes add their own
	// temporaries beneath them.
	FrameSize int

	// Body is the block's statements, END excepted.
	Body []Stmt

	// EndPos is where the block's END statement stands (the program's
	// return when control reaches it).
	EndPos source.Pos

	// names are the block's own names; members its structures' members,
	// by their own names, each perhaps several (10.2.3).
	names   map[string]*Symbol
	members map[string][]*Symbol
}

// Lookup returns the block's own symbol named name (in capitals), or nil;
// the blocks around it aren't searched.
func (b *Block) Lookup(name string) *Symbol {
	return b.names[name]
}

// Find returns the symbol a name means in the block: the block's own, or
// the nearest enclosing block's (11.2); nil if no block declares it.
func (b *Block) Find(name string) *Symbol {
	for in := b; in != nil; in = in.Parent {
		if sym := in.names[name]; sym != nil {
			return sym
		}
	}

	return nil
}

// Class is what a name is.
type Class int

// The classes of name.
const (
	// Variable is a variable: a name declared with a data type (or none),
	// or used without a declaration.
	Variable Class = iota

	// Label is a label constant: the label of a statement in the block
	// (7.2.1), or, with Subscripts, a label array constant (14.6.1).
	Label

	// Entry is an entry constant: a procedure's name, or an ENTRY
	// statement's label (13.1.1.1), or a name declared ENTRY without
	// VARIABLE.
	Entry

	// File is a file constant: a name declared FILE without VARIABLE, or
	// SYSIN or SYSPRINT used where a file is wanted (16.1.1).
	File

	// Builtin is a built-in function or subroutine: a name declared
	// BUILTIN, or a built-in's name used undeclared before an argument
	// list (13.1.5).
	Builtin

	// ConditionName is IBM's programmer-named condition (a govax extension):
	// a name declared CONDITION, or one ON, SIGNAL, or REVERT
	// CONDITION(name) names undeclared. It has no storage of its own in
	// the frame; its condition value is an external datum's address.
	ConditionName
)

// classNames describe each class in messages.
var classNames = [...]string{"a variable", "a label", "an entry", "a file", "a built-in", "a condition"}

// Symbol is one name of a block.
type Symbol struct {
	Name  string
	Class Class

	// FileEnv is a file constant's declared ENVIRONMENT list, beside
	// Phase 128's DEFAULT_FILE_NAME and IGNORE_LINE_MARKS (environment.go).
	FileEnv []EnvValue

	// Pos is where the name was declared: its DECLARE's mention, its
	// label, its procedure's name, or its first use if it was never
	// declared.
	Pos source.Pos

	// Block is the block the name belongs to.
	Block *Block

	// Attributes is the name's completed attribute set (nil for a label,
	// an entry or file constant no DECLARE gave, or a name never declared),
	// and Declared the same set as written, before completion. A set with
	// a conflict isn't completed: Attributes is then Declared's copy,
	// Broken.
	Attributes, Declared *Attributes

	// Type is a variable's type: an array's elements' type.
	Type Type

	// Array is an array variable's layout (arrays.go), nil for a scalar.
	// A structure member's has the dimensions it inherits first.
	Array *Array

	// Member is where a name of a structure stands in it (structures.go),
	// nil for any other name. A structure's type is Structure.
	Member *Member

	// Implicit is whether a variable was never declared (11.1.1: it is
	// FIXED BINARY(31) AUTOMATIC, with a warning), and Defaulted whether it
	// was declared with no attributes (the same type, its own warning).
	Implicit, Defaulted bool

	// Contextual is whether the name was declared by its use rather than
	// a DECLARE: SYSIN or SYSPRINT as a file, a built-in's name before
	// arguments (A.4).
	Contextual bool

	// External is whether the name is EXTERNAL (9.4): every declaration of
	// it in the compilation denotes one object.
	External bool

	// Parameter is whether the name is a parameter of its block's
	// procedure, named in its PROCEDURE or an ENTRY statement.
	Parameter bool

	// Subscripts are a label array's subscripts, in the order written
	// (14.6.1); nil for a plain label.
	Subscripts []int64

	// Proc is a procedure's block, for its entry constant (the
	// procedure's name, or an ENTRY statement's label, whose EntryPoint
	// is Entry); nil for any other name.
	Proc  *Block
	Entry *EntryPoint

	// locator is a BASED variable's declared locator, analyzed at its
	// first reference (declaredLocator); area an OFFSET variable's
	// declared area (offsetArea).
	locator Expr
	area    Expr

	// Defined is a DEFINED variable's base reference, and Position its
	// POSITION, a FIXED BINARY(31) value (nil if none), both analyzed in
	// its block when it is first used (defineOf; definedDone says that
	// has been done) and lowered at each reference.
	Defined     Expr
	Position    Expr
	definedDone bool

	// Refer is a REFER'd member's REFER (refer.go), and ReferAfter the
	// REFER'd members before a member of the same structure, whose sizes
	// its place adds to its constant offset.
	Refer      *Refer
	ReferAfter []*Symbol

	// Pass is how a declared entry's parameter is passed: PL/I's way, or
	// by VALUE, ANY VALUE, or ANY (13.2.2).
	Pass PassMode

	// Sig is a declared entry's parameter descriptors and RETURNS, for an
	// entry constant declared with ENTRY (an external procedure), an
	// ENTRY variable, or an ENTRY parameter (13.2.1): what its calls are
	// checked against.
	Sig *Signature

	// ExtentAST is an AUTOMATIC CHARACTER(n)'s n when it is an expression,
	// and Extent that expression analyzed, a FIXED BINARY(31) value the
	// block's entry code computes (Phase 125's A.7).
	ExtentAST ast.Expr
	Extent    Expr

	// Initial is a variable's INITIAL list, analyzed (initial.go); nil if
	// it has none. An AUTOMATIC variable's is assigned by the block's
	// entry code at each activation (11.1.5).
	Initial []*InitItem

	// Offset is a variable's place in the frame, a negative displacement
	// from FP.
	Offset int

	// Mentions are the references to the name, in the order analyzed, for
	// the cross reference (refs.go): every one resolve found, so not its
	// declaration.
	Mentions []Mention

	// broken is set on a variable whose declaration was reported wrong:
	// its uses report nothing more.
	broken bool

	// dynamic is set on an AUTOMATIC or BASED major structure whose
	// bounds are expressions, until it is laid out as a Dynamic array of
	// structures; referArray on a BASED structure's member array whose
	// bounds are REFER'd (refer.go).
	dynamic, referArray bool

	// sizedArray is set on an AUTOMATIC structure's member array whose
	// bounds are expressions, or a structure parameter's with * bounds:
	// its bounds, and so its size, are found when its block starts
	// (sized.go).
	sizedArray bool

	// starArray is set on a structure parameter that is an array with *
	// bounds: an array of structures whose bounds, and its members', are
	// its argument's, from a class A descriptor.
	starArray bool
}

// Size is how many bytes a variable takes: an array's every element. (A
// member inheriting dimensions isn't connected: its size isn't asked.) An
// array whose bounds are computed at its block's entry takes a longword
// of the frame, the address of the storage its block makes for it then.
func (s *Symbol) Size() int {
	if s.Array != nil && s.Array.Dynamic {
		return 4
	}

	if s.Member != nil && s.Member.Major == s && s.Member.Sized {
		// A structure whose size is found when its block starts takes
		// the address of its storage, as an array of computed bounds
		// does (sized.go).
		return 4
	}

	if s.Array != nil && s.Array.Bits {
		// A packed array: its elements' bits, a bit string's length or a
		// structure's of nothing but unaligned bit strings.
		bits := int64(s.Type.Length)
		if s.Member != nil {
			bits = s.Member.Bits
		}

		return int((s.Array.Count*bits + 7) / 8)
	}

	if s.Array != nil {
		return int(s.Array.Count) * s.Type.Size()
	}

	return s.Type.Size()
}

// describe is what a symbol is, as messages name it: "a label", "an
// entry".
func (s *Symbol) describe() string {
	if s.Class == Label && s.Subscripts != nil {
		return "a label array"
	}

	return classNames[s.Class]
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
// Each target is a Ref or an Elem; a Ref to an array is the whole array,
// given the value in every element, or, if Value is an array too, the
// value's elements (10.1.4).
type Assign struct {
	StmtBase
	Targets []Expr
	Value   Expr
}

// If is IF Test THEN Then ELSE Else; Else is nil without an ELSE clause.
// TestStacked says the test makes a string on the stack (analyzer.test).
type If struct {
	StmtBase
	Test        Expr
	TestStacked bool
	Then, Else  Stmt
}

// DoKind is the kind of a Do, as in the syntax tree.
type DoKind int

// The kinds of DO the subset compiles (14.1).
const (
	DoGroup DoKind = iota
	DoWhile
	DoControlled
)

// Do is a DO group (14.1). A DoWhile has While, Until, or both: While
// tested before each pass, Until after. A DoControlled has Var, its control
// variable (a Ref or an Elem), and Specs, its specifications, each run in
// turn with the one Body (several are IBM's; Phase 125's A.2).
type Do struct {
	StmtBase
	Kind         DoKind
	While, Until Expr
	Var          Expr

	// WhileStacked and UntilStacked say the test makes a string on the
	// stack (analyzer.test).
	WhileStacked, UntilStacked bool

	Specs  []*DoSpec
	Body   []Stmt
	EndPos source.Pos
}

// DoSpec is one specification of a controlled DO: start [TO limit] [BY
// step] or start REPEAT next, then [WHILE (w)] [UNTIL (u)] (14.1.4,
// 14.1.5). The limit and step are evaluated once, after the start.
//
// A FIXED BINARY(p) variable with integer parts, alone, with no WHILE,
// UNTIL, or REPEAT, has them all FIXED BINARY and Next nil: the IR's
// longword loop. Any other has Start converted to the variable's type, To
// and By in their own types, Next the variable's next value (v + step, or
// REPEAT's value, converted to its type; nil when there is neither TO, BY,
// nor REPEAT, so the specification runs once), and Test, when there is a
// limit, the test before each pass; both read the limit and step as Held
// values, the IR's temporaries, unless they are constants. While is tested
// after the variable is set, before each pass; Until after each pass,
// before the variable is stepped (14.1.4).
type DoSpec struct {
	Start, To, By Expr
	Test, Next    Expr
	While, Until  Expr
	ByBeforeTo    bool
	Repeat        bool

	// WhileStacked and UntilStacked are Do's, for this specification's.
	WhileStacked, UntilStacked bool

	// Thru is IBM's UPTHRU or DOWNTHRU (a govax extension): To is its
	// limit, held, with no Test before a pass; Thru, after each pass's
	// UNTIL and before the step, is true when the variable has reached
	// the limit, and the specification ends. Next is the variable plus
	// 1, or minus 1 for DOWNTHRU, so it never steps past the limit.
	Thru Expr
}

// Call is a CALL statement (13.1.4): Callee what it invokes, Args its
// arguments, one per parameter.
type Call struct {
	StmtBase
	Callee
	Args []*Argument
}

// Argument is one argument of a call (13.1.8.2): Value, the written
// argument, passed by reference when ByRef (a variable of the parameter's
// type, or an array or structure), else as a dummy argument, Value
// converted to Param's type in a temporary.
//
// To a non-PL/I procedure (13.2.2), an argument may instead go ByValue, a
// longword in the list (Value converted to As), or ByDesc, the address of
// a descriptor of Value's place (a dummy's of type As if Value isn't a
// variable); As, when not nil, is a dummy's type where it isn't the
// parameter's (an ANY parameter's, by UG 14.3.3.2's table).
//
// An Omitted argument, nothing written between its commas (allowed only
// for an OPTIONS(VARIABLE) entry), has no Value: a zero longword stands in
// the list, which a VMS routine reads as the argument not given.
//
// An array given to a parameter with * bounds goes by a class A
// descriptor (ArrayDesc): one made for it, or, for a parameter with *
// bounds passed on, the descriptor it came with.
type Argument struct {
	Value     Expr
	Param     *Symbol
	ByRef     bool
	ByValue   bool
	ByDesc    bool
	Omitted   bool
	ArrayDesc bool
	As        *Type

	// Dope is set on a structure's argument to a structure parameter with
	// * extents or bounds in its members: it is passed by the address of
	// a dope vector, its address and those extents and bounds
	// (sized.go).
	Dope bool
}

// Begin is a begin block where it stands among its parent's statements
// (14.2): Block, its own block, is run there, a routine with its own
// AUTOMATIC storage.
type Begin struct {
	StmtBase
	Block *Block
}

// Leave is LEAVE [label] (14.7): Target is the DO group it leaves.
type Leave struct {
	StmtBase
	Target  *Do
	Iterate bool
}

// HeldPart is which part of a controlled DO a Held value is.
type HeldPart int

// The parts of a controlled DO the IR holds in temporaries. Sema writes
// only HeldLimit and HeldStep; the IR holds the start too, when the limit
// or step computed after it may read the variable (DO I = I+1 TO I*2).
const (
	HeldLimit HeldPart = iota
	HeldStep
	HeldStart

	// HeldSelect is SELECT (e)'s e (Select.Subject).
	HeldSelect

	// HeldSubscript is the IR's own: a GET DATA's subscripts, as the
	// input gave them, the n-th (from 0) HeldSubscript+n.
	HeldSubscript
)

// Held is a controlled DO's limit, step, or start as the loop reads it: the
// value the IR computed once, before the loop, into a temporary of type T.
type Held struct {
	Part HeldPart
	T    Type
	Pos  source.Pos
}

// Return is RETURN; the main procedure's end.
//
// A function's RETURN(e) has Value, e converted to the RETURNS type (for
// RETURNS(CHARACTER(*)), a character string of its own length), stored in
// Target, the procedure's Result, before it returns (13.1.6).
type Return struct {
	StmtBase
	Value  Expr
	Target Expr
}

// EntryStmt is an ENTRY statement (13.1.3): where its entry point's
// prologue goes on in the procedure's body. Reached in sequence, it does
// nothing.
type EntryStmt struct {
	StmtBase
	Entry *EntryPoint
}

// Allocate is ALLOCATE (9.5.3): Size bytes (a FIXED BINARY(31) value) of
// new storage for Sym, a based variable, their address stored in Set, a
// pointer variable (the SET option's, or the one Sym's declaration names).
//
// Of a structure with REFER, Refers are the REFER elements, stored in
// their objects once the storage is got, and Size the constant part, each
// element adding its value.
type Allocate struct {
	StmtBase
	Sym    *Symbol
	Size   Expr
	Set    Expr
	Refers []ReferInit

	// SetArea is the area Set is relative to when Set is an OFFSET: the
	// storage's pointer is given to it converted, as by an assignment
	// (9.5.1.2); nil when Set is a POINTER.
	SetArea Expr

	// Also are the statement's further items (IBM's list, a govax
	// extension), allocated in turn after this one.
	Also []*Allocate
}

// Free is FREE (9.5.4): the storage of Sym, a based variable, at Locator's
// pointer given back; for a CONTROLLED variable (no Locator), its newest
// generation (9.6).
type Free struct {
	StmtBase
	Sym     *Symbol
	Locator Expr

	// Also are the statement's further items, as Allocate's.
	Also []*Free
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

// Const is a constant: a FIXED value (Value, scaled: consts.go), a FLOAT
// one (Float), a CHARACTER one (Text), or a BIT one (Text, its bits as 0s
// and 1s, the first leftmost as PUT LIST writes them).
type Const struct {
	T     Type
	Value *big.Int
	Float vaxfloat.Value
	Text  string
	Pos   source.Pos

	// Exact is set on a FLOAT constant the program wrote: Float is its
	// decimal value to 1,024 bits, rounded only where it is used.
	Exact bool

	// Converted is set on a constant the compiler converted to another
	// arithmetic type: a decimal one where it met a binary operand, a
	// binary target, or a test against one (Phase 120's review), or any
	// one assigned to a target of another type (convertConst).
	Converted bool
}

// Ref is a reference to a variable: to an array, the whole array, which
// stands only as an assignment's target or value and a PUT LIST item.
//
// A reference to a BASED variable (or a member or element of one) has a
// Locator, the POINTER value its storage is at (9.5.5): written before it
// with ->, or the one its declaration gives, evaluated at each reference.
type Ref struct {
	Sym     *Symbol
	Pos     source.Pos
	Locator Expr
}

// Elem is a reference to an array's element, its subscripts FIXED BINARY
// (10.1.2); Locator as Ref's.
type Elem struct {
	Sym        *Symbol
	Subscripts []Expr
	Pos        source.Pos
	Locator    Expr
}

// Unary is -Operand (arithmetic) or ^Operand (a bit string, each bit
// complemented: 12.2.1).
type Unary struct {
	Op      Op
	Operand Expr
	T       Type
	Pos     source.Pos
}

// Arith is Left Op Right for Add, Sub, Mul, and Div, T their derived type
// (arith.go). Its operands are of T's kind, binary, decimal, or FLOAT,
// perhaps of other scales or formats, which the IR lines up: an operand of
// another kind has been converted, a constant now, any other by a Convert.
type Arith struct {
	Op          Op
	Left, Right Expr
	T           Type
}

// Power is Base ** Exponent of FLOAT type T (PHASE-123's A.6), computed
// when the program runs by one of MTHRTL's OTS$ routines: Base is of type
// T, and Exponent either an integer, FIXED BINARY(p,0) (OTS$POWxJ, the
// exponent a longword), or a FLOAT value of type T (OTS$POWxx). A power of
// a FIXED base to a small unsigned integer constant is no Power: sema
// writes it as its products (power.go).
type Power struct {
	Base, Exponent Expr
	T              Type
}

// Fn is an arithmetic built-in function the IR computes (PHASE-123's A.9).
// The others are written as what they compute: ADD as a sum converted, a
// conversion built-in as a Convert, TRUNC of a FIXED value as a Convert to
// scale 0 (builtinarith.go).
type Fn int

// The built-ins a BuiltinCall computes.
const (
	FnAbs Fn = iota
	FnSign
	FnMax
	FnMin
	FnMod
	FnFloor
	FnCeil
	FnTrunc
	FnRound

	// The mathematical built-ins (builtinmath.go), each a call of MTHRTL.
	FnAcos
	FnAsin
	FnAtan
	FnAtand
	FnAtanh
	FnCos
	FnCosd
	FnCosh
	FnExp
	FnLog
	FnLog10
	FnLog2
	FnSin
	FnSind
	FnSinh
	FnSqrt
	FnTan
	FnTand
	FnTanh

	// FnValid is VALID(x), x a reference to a picture (19.2): BIT(1).
	FnValid

	// The string built-ins a program computes (19.2; Phase 124's A.9),
	// typed in sema's stringfns.go: INDEX, SEARCH, and VERIFY are FIXED
	// BINARY(31); COPY, HIGH, LOW, TRANSLATE, and TRIM strings; BOOL a bit
	// string; FnCharacter and FnBit are CHARACTER(x, n) and BIT(x, n) of a
	// computed n, their x already converted to a string.
	FnIndex
	FnSearch
	FnVerify
	FnCopy
	FnHigh
	FnLow
	FnTranslate
	FnTrim
	FnBool
	FnCharacter
	FnBit

	// FnByte is BYTE(x), CHARACTER(1); FnRank RANK(c), FIXED BINARY(15).
	FnByte
	FnRank

	// FnAddr is ADDR(x), x's POINTER (19.2); FnAllocation ALLOCATION(x),
	// a CONTROLLED variable's generations.
	FnAddr
	FnAllocation

	// FnSize is SIZE(x), computed (19.2); FnInt and FnPosint INT and
	// POSINT, their arguments x, p, and l.
	FnSize
	FnInt
	FnPosint

	// FnOncode, FnOnargslist, FnOnfile, and FnOnkey are the condition
	// built-ins (19.2), no arguments, inside an ON-unit (conditions.go):
	// ONCODE() FIXED BINARY(31), ONARGSLIST() POINTER, ONFILE() and
	// ONKEY() CHARACTER VARYING.
	FnOncode
	FnOnargslist
	FnOnfile
	FnOnkey

	// FnDatafield is DATAFIELD(), CHARACTER VARYING: in an ON-unit, the
	// field of GET DATA's input that raised NAME (govax's extension,
	// PHASE-134's A.7).
	FnDatafield

	// FnLineno and FnPageno are LINENO(f) and PAGENO(f) (19.2), a print
	// file's line and page, FIXED BINARY(15); PAGENO(f) is a
	// pseudovariable too (12.5). Args[0] is the file.
	FnLineno
	FnPageno

	// FnDate and FnTime are DATE() and TIME() (19.2), the date when the
	// program runs as CHARACTER(6) yymmdd, and the time of day as
	// CHARACTER(8) hhmmssxx, xx hundredths of a second.
	FnDate
	FnTime

	// FnDimension, FnHbound, and FnLbound are DIMENSION(a,d), HBOUND(a,d),
	// and LBOUND(a,d) of a parameter with * bounds (19.2), read from its
	// descriptor; Args[0] is the array, Args[1] the dimension, a
	// constant. (Of an array of constant bounds each is a constant.)
	FnDimension
	FnHbound
	FnLbound

	// IBM's string built-ins that a program computes (govax extensions,
	// ibmstrings.go): REVERSE(x), x's characters in reverse order, x's
	// type; INDEXR(s, c, n), SEARCHR(s, c, n), and VERIFYR(s, c, n),
	// INDEX's, SEARCH's, and VERIFY's from the right, starting at n;
	// TALLY(s, c), how many times c stands in s; MAXLENGTH(x), a CHARACTER
	// (*) VARYING parameter's maximum, FIXED BINARY(31); and DATETIME(),
	// CHARACTER(17), yyyymmddhhmmssttt.
	FnReverse
	FnIndexr
	FnSearchr
	FnVerifyr
	FnTally
	FnMaxlength
	FnDatetime

	// IBM's integer built-ins (ibmints.go), FIXED BINARY(31) of FIXED
	// BINARY(31) arguments: IAND, IOR, IEOR (INOT is IEOR with -1),
	// ISLL and ISRL (x, n), and RAISE2 (x, n) of an integer.
	FnIand
	FnIor
	FnIeor
	FnIsll
	FnIsrl
	FnRaise2

	// FnOnsource and FnOnchar are IBM's ONSOURCE() and ONCHAR() in a
	// CONVERSION ON-unit (conditions.go): the text a conversion couldn't
	// convert, CHARACTER(255) VARYING, and its bad character; each a
	// pseudovariable too, to fix it.
	FnOnsource
	FnOnchar
)

// fnNames are the built-ins' names.
var fnNames = [...]string{
	"ABS", "SIGN", "MAX", "MIN", "MOD", "FLOOR", "CEIL", "TRUNC", "ROUND",
	"ACOS", "ASIN", "ATAN", "ATAND", "ATANH", "COS", "COSD", "COSH", "EXP", "LOG",
	"LOG10", "LOG2", "SIN", "SIND", "SINH", "SQRT", "TAN", "TAND", "TANH",
	"VALID", "INDEX", "SEARCH", "VERIFY", "COPY", "HIGH", "LOW", "TRANSLATE", "TRIM",
	"BOOL", "CHARACTER", "BIT", "BYTE", "RANK", "ADDR", "ALLOCATION", "SIZE", "INT", "POSINT",
	"ONCODE", "ONARGSLIST", "ONFILE", "ONKEY", "DATAFIELD", "LINENO", "PAGENO",
	"DATE", "TIME", "DIMENSION", "HBOUND", "LBOUND",
	"REVERSE", "INDEXR", "SEARCHR", "VERIFYR", "TALLY", "MAXLENGTH", "DATETIME",
	"IAND", "IOR", "IEOR", "ISLL", "ISRL", "RAISE2", "ONSOURCE", "ONCHAR",
}

// String is the built-in's name.
func (f Fn) String() string { return fnNames[f] }

// IsMath reports whether the built-in is a mathematical one, computed by
// MTHRTL's routine of its name.
func (f Fn) IsMath() bool { return f >= FnAcos && f <= FnTanh }

// BuiltinCall is an arithmetic built-in function's value, of type T, which the
// IR computes with a test or two (lowerbuiltin.go). Sema has made each
// argument what the IR wants:
//
//	ABS(x)          x of type T
//	SIGN(x)         x of any arithmetic type; T FIXED BINARY(31)
//	MAX, MIN, MOD   two arguments of T's kind, FLOAT ones of T's type, FIXED
//	                ones of their own scales, which the IR lines up at T's
//	FLOOR, CEIL     a FLOAT x of type T, or a FIXED x of T's kind with a
//	                scale above 0, T's being 0
//	TRUNC           a FLOAT x of type T
//	ROUND(x,k)      Args is x alone, FIXED DECIMAL of a scale above k, T's
//	ACOS ... TANH   FLOAT arguments, one (two for ATAN and ATAND), T's type
//	                or, for a FLOAT one, of its own format, which the IR
//	                converts to T's
//
// A constant argument is folded instead, so only a BuiltinCall with at least
// one argument the program computes is made.
type BuiltinCall struct {
	Fn   Fn
	Args []Expr
	T    Type
	Pos  source.Pos
}

// Convert is Operand's value converted to the arithmetic type T, of
// another kind, or of another scale where no operation lines it up
// (PHASE-123's A.5): FIXED BINARY and FIXED DECIMAL truncated toward zero
// to T's scale, a FIXED target judged by its storage (binary) or its
// precision (decimal), FLOAT rounded to T's format. Sema writes one
// wherever a value the program computes meets a type of another kind: an
// operand of a mixed operation, an assignment's value, a value where an
// integer is needed (NOTINT); and for a built-in that converts (BINARY,
// DECIMAL, FIXED, FLOAT, ADD's sum to its precision, TRUNC), perhaps to a
// type of the same kind. A constant is converted when compiling instead
// (convertConst), so Operand is never one.
type Convert struct {
	Operand Expr
	T       Type
}

// Concat is Left || Right of CHARACTER values or of BIT values (12.2.2),
// CHARACTER(l1+l2) or BIT(l1+l2): VARYING, its length known only when the
// program runs, if either operand is, its maximum the two maxima's sum, at
// most 32767 (Phase 124's A.8). Two constants are folded instead.
type Concat struct {
	Left, Right Expr
	T           Type
}

// Substr is SUBSTR(String, Start[, Length]) of a CHARACTER or BIT value
// (19.2): the Length characters or bits from Start, or the rest of the
// string when Length is nil. Start and Length are FIXED BINARY integers. T is CHARACTER(j) for a
// constant length j (or a fixed string's rest from a constant start);
// otherwise VARYING, at most the string's maximum. As an assignment's target
// (the pseudovariable, 12.5) String is a variable or element, and the
// characters are stored in place, a VARYING string's length unchanged.
type Substr struct {
	String, Start, Length Expr
	T                     Type
	Pos                   source.Pos
}

// Unspec is UNSPEC(Of) (19.2): the storage of a scalar variable or element
// as a bit string, its first bit the storage's lowest; BIT(n), n its
// storage's bits (a bit string's own bits). As an assignment's target (the
// pseudovariable, 12.5) the value is stored into that storage.
type Unspec struct {
	Of  Expr
	T   Type
	Pos source.Pos
}

// StringOf is STRING(Of) (19.2): the characters or bits of a variable's or
// element's whole storage, an array's elements or a structure's members in
// order, one string (they are suited to overlay defining: all characters
// or pictures, or all unaligned bits). As a target (12.5), the value is
// stored across them.
type StringOf struct {
	Of  Expr
	T   Type
	Pos source.Pos
}

// StringLength is LENGTH(Of) of a CHARACTER or BIT value whose length is known
// only when the program runs (19.2: a VARYING string's current length):
// FIXED BINARY(31). A length known when compiling is a constant instead.
type StringLength struct {
	Of  Expr
	Pos source.Pos
}

// Compare is a comparison, BIT(1). Its operands are both of one
// arithmetic kind, converted to their derived type's as Arith's are, both
// CHARACTER (the shorter padded with blanks, 12.2.2), or both BIT (the
// shorter padded with zeros, the first differing bit deciding, 1 above 0).
type Compare struct {
	Op          Op
	Left, Right Expr
}

// Logical is Left & Right or Left | Right on bit strings, of type
// BIT(max(l1,l2)), the shorter padded with zeros (Phase 124's A.4). On two
// BIT(1) operands a test may stop evaluating once it knows the result
// (12.3); on longer ones a test can't, since '10'B & '01'B is false though
// each is true, and the value is computed, then tested.
type Logical struct {
	Op          Op
	Left, Right Expr
	T           Type
}

// FuncCall is a function reference (13.1.5): Callee, a function, invoked
// with Args; its value is of T, its RETURNS type (a VARYING string on the
// stack for RETURNS(CHARACTER(*))).
type FuncCall struct {
	Callee
	Args []*Argument
	T    Type
	Pos  source.Pos
}

// Shared is an expression that stands in several places of one
// expression's tree but is computed once, at its first place, and read
// again at the others: a power's base, written as its products
// (power.go), when it has a function reference in it.
type Shared struct {
	Of Expr
}

func (e *FuncCall) Type() Type           { return e.T }
func (e *Shared) Type() Type             { return e.Of.Type() }
func (e *FuncCall) Position() source.Pos { return e.Pos }
func (e *Shared) Position() source.Pos   { return e.Of.Position() }

// Type returns the expression's type.
func (e *Const) Type() Type        { return e.T }
func (e *Ref) Type() Type          { return e.Sym.Type }
func (e *Elem) Type() Type         { return e.Sym.Type }
func (e *Unary) Type() Type        { return e.T }
func (e *Arith) Type() Type        { return e.T }
func (e *Convert) Type() Type      { return e.T }
func (e *Power) Type() Type        { return e.T }
func (e *BuiltinCall) Type() Type  { return e.T }
func (e *Held) Type() Type         { return e.T }
func (e *Compare) Type() Type      { return bit1 }
func (e *Concat) Type() Type       { return e.T }
func (e *Substr) Type() Type       { return e.T }
func (e *Unspec) Type() Type       { return e.T }
func (e *StringOf) Type() Type     { return e.T }
func (e *StringLength) Type() Type { return Binary(MaxBinary) }
func (e *Logical) Type() Type      { return e.T }

// Position returns where the expression starts.
func (e *Const) Position() source.Pos        { return e.Pos }
func (e *Ref) Position() source.Pos          { return e.Pos }
func (e *Elem) Position() source.Pos         { return e.Pos }
func (e *Unary) Position() source.Pos        { return e.Pos }
func (e *Arith) Position() source.Pos        { return e.Left.Position() }
func (e *Convert) Position() source.Pos      { return e.Operand.Position() }
func (e *Power) Position() source.Pos        { return e.Base.Position() }
func (e *BuiltinCall) Position() source.Pos  { return e.Pos }
func (e *Held) Position() source.Pos         { return e.Pos }
func (e *Compare) Position() source.Pos      { return e.Left.Position() }
func (e *Concat) Position() source.Pos       { return e.Left.Position() }
func (e *Substr) Position() source.Pos       { return e.Pos }
func (e *Unspec) Position() source.Pos       { return e.Pos }
func (e *StringOf) Position() source.Pos     { return e.Pos }
func (e *StringLength) Position() source.Pos { return e.Pos }
func (e *Logical) Position() source.Pos      { return e.Left.Position() }

// broken is the expression standing for one already reported: its type is
// Invalid, and nothing reports anything about it again.
type broken struct {
	pos source.Pos
}

func (e *broken) Type() Type           { return invalid }
func (e *broken) Position() source.Pos { return e.pos }
