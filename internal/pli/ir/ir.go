package ir

import (
	"math/big"
	"slices"

	"github.com/tucats/govax/internal/pli/picture"
	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/vaxfloat"
)

// Program is a compilation's lowered procedures, a Routine for each block,
// with the STATIC variables they share (statics.go): those in program
// sections, and the GLOBALDEF VALUE symbols.
type Program struct {
	Routines []*Routine
	Statics  []*Static
	Values   []*GlobalValue

	// Externals are the GLOBALREF names the program uses, each once: the
	// module's references to other modules' symbols.
	Externals []string

	// Debug is what /DEBUG's table needs to find a name whose place the
	// program works out when it runs, by symbol (DebugSlots).
	Debug map[*sema.Symbol]*DebugSlots

	// DebugSymbols is whether the program is compiled with /DEBUG's
	// symbols, so that the debugger will be told where each variable is.
	// The table says one place for a variable, for as long as its
	// routine runs; /OPTIMIZE's register allocator, which otherwise gives
	// each of a variable's separate lives a register of its own and uses
	// a register again once a value is no longer wanted, keeps a variable
	// in one register for the whole routine when this is set
	// (internal/pli/opt's registers.go).
	DebugSymbols bool

	// SeesFrames is set when the program uses ONARGSLIST. The argument
	// list that built-in gives an ON-unit has the mechanism array in it,
	// which says how many calls lie between the block the ON-unit is
	// established in and the code that raised the condition. A program
	// that reads that can tell a procedure that was called from one whose
	// code /OPTIMIZE put in its caller, so nothing is expanded in line in
	// it (internal/pli/opt's inline.go).
	SeesFrames bool
}

// DebugSlots are the slots a name's place is found through when its
// extents are known only when the program runs, for /DEBUG's table
// (internal/pli/codegen's debugtable.go). Each is nil, or 0, when the
// name has none.
type DebugSlots struct {
	// Descriptor is a DEFINED array's class A descriptor, or a sized
	// member array's, made at its block's entry in the frame.
	Descriptor *Slot

	// Past is a sized member's slot holding the address just past its
	// storage (lowersized.go), from which the names after it are found;
	// Place a sized string's, its address and its length.
	Past, Place *Slot

	// Arg is a parameter with * bounds' argument, which holds its class A
	// descriptor's address; -1 when its procedure's entry points have it
	// in different places.
	Arg int
}

// Hold is a statement's entry in Routine.Held: sets of the registers R0
// to R5, bit n for Rn.
type Hold struct {
	// Busy are the registers that hold a register cell's value the
	// statement reads, stores, or must leave as it is: none of them is
	// free for the code generator's own values in this statement.
	Busy uint8

	// Kept are those of Busy whose value must be the same after the
	// statement as before it: a cell that is wanted later and that the
	// statement doesn't store. (The others the statement may change: it
	// stores the cell, or the cell's value is not wanted after the
	// statement's last read of it.) The code generator's check of its
	// own work (VerifyRegisters) holds each statement's code to it.
	Kept uint8
}

// Routine is one block of the program, lowered: its frame, its constant
// data, and its code as basic blocks. An external procedure's Parent is
// nil; a nested block's (Phase 125) will be the block it is in, whose frame
// it reaches through a static link.
type Routine struct {
	// Name is the procedure's name, the routine's entry point; Main is
	// whether it has OPTIONS(MAIN), where RUN starts the program.
	Name string
	Main bool

	// Underflow is whether the procedure has OPTIONS(UNDERFLOW): its entry
	// code sets the PSW's FU bit, so a floating underflow traps (15.1.4).
	Underflow bool

	// Parent is the block this one is nested in; nil for an external
	// procedure. Link is the slot a nested block's entry code saves its
	// static link in, its parent's frame pointer (R1 at the call); Begin is
	// whether it is a begin block, whose RETURN returns 1 in R0 so that
	// the code that called it returns too (A.5).
	Parent *Routine
	Link   *Slot
	Begin  bool

	// OnUnit is whether the block is an ON-unit, a begin block the
	// condition handler calls (lowercondition.go).
	OnUnit bool

	// Block is the analyzed block the routine is, for what /DEBUG's table
	// says of its names that have no slot (a BASED variable's).
	Block *sema.Block

	// Params are the parameters' slots /OPTIMIZE's linkage pass moved to
	// the argument list (Slot.Arg), which are in no routine's Slots, for
	// /DEBUG's table.
	Params []*Slot

	// Pos is where the PROCEDURE statement stands, EndPos its END.
	Pos, EndPos source.Pos

	// Slots are the frame's places, below FP: the block's AUTOMATIC
	// variables at sema's offsets, then the temporaries lowering adds.
	Slots []*Slot

	// Statics are the block's own STATIC variables, in the order
	// declared, for the storage map; the program has them.
	Statics []*Static

	// FrameSize is how many bytes the frame takes below FP, a whole
	// number of longwords: the entry code's SUBL2 #FrameSize,SP.
	FrameSize int

	// Data is the routine's constant data, the $PDATA psect: string and
	// packed constants, descriptors, pictures. Each datum is
	// there once, however many statements use it.
	Data []*Datum

	// Blocks are the routine's code in layout order; the first is where
	// it starts.
	Blocks []*Block

	// Entries are its ENTRY statements' entry points, each a prologue
	// among the Blocks, after the body.
	Entries []*Entry

	// Registers are the routine's register cells (Slot.InRegister), for
	// the storage map; /OPTIMIZE's register allocator makes them.
	Registers []*Slot

	// Held says, for a statement or a terminator of the routine (the
	// map's key), which of the scratch registers R0 to R5 hold register
	// cells' values while its code runs. The code generator computes
	// expressions in those registers, and must keep its own values out
	// of the ones named here. Only /OPTIMIZE's register allocator sets
	// it; a statement not in the map has none.
	Held map[any]Hold

	// OnTable is the frame's ON-unit table, at its top: nil for a block
	// with no ON statements (lowercondition.go). ArgList is an ON-unit's
	// slot holding its AP, the handler's argument list, which the
	// condition built-ins read.
	OnTable, ArgList *Slot
}

// Entry is an ENTRY statement's entry point into a routine (PHASE-125's
// A.9): Name is its .ENTRY symbol, and First the block its prologue
// starts at, which makes the frame as the routine's own start does,
// copies its arguments' addresses, makes the block's AUTOMATIC variables,
// and goes to the ENTRY statement's place in the body.
type Entry struct {
	Name  string
	First *Block
}

// Width is the size in bytes of a FIXED BINARY value in memory or in an
// operation: a byte, a word, or a longword. Arithmetic is done in
// longwords (Part A's A.3.6); bytes and words are converted on the way.
type Width int

// The widths.
const (
	Byte Width = 1
	Word Width = 2
	Long Width = 4
)

// WidthOf is the width of a FIXED BINARY type's storage (8.2.1).
func WidthOf(t sema.Type) Width {
	return Width(t.Size())
}

// SlotKind is what a frame slot holds.
type SlotKind int

// The kinds of slot.
const (
	// Variable is an AUTOMATIC variable of the PL/I program.
	Variable SlotKind = iota

	// Temporary is a longword holding a value for a while: a PUT LIST
	// item's value, an assignment's value with several targets.
	Temporary

	// Control is a controlled DO's start, limit, or step, evaluated once
	// before the loop and held until it ends (14.1.4; Part A's E1, E2,
	// and E3).
	Control

	// DescriptorSlot is a descriptor built in the frame, because what it
	// describes is in the frame: written whole at each use, from a
	// prototype in $PDATA, then given its address.
	DescriptorSlot

	// PackedTemporary is a FIXED DECIMAL value for a while, packed
	// decimal: an operation's result, an operand moved to another scale
	// (lowerdecimal.go).
	PackedTemporary

	// FloatTemporary is a FLOAT value for a while, in its format: an
	// operation's result, an operand converted to another format
	// (lowerfloat.go).
	FloatTemporary
)

// Slot is a place in the routine's frame, a negative displacement from FP.
type Slot struct {
	// Name is the variable's name, or the temporary's: $Tn for a
	// Temporary, $En for a Control value, $Dn for a descriptor, $Pn for a
	// packed decimal value, $Fn for a floating one.
	Name string
	Kind SlotKind

	// Offset is the slot's displacement from FP (negative), Size its
	// bytes.
	Offset, Size int

	// Sym is a Variable's symbol.
	Sym *sema.Symbol

	// Note says what the slot holds, for the dump and the MACRO file's
	// storage map: a variable's type, a temporary's use.
	Note string

	// Routine is the routine whose frame the slot is in.
	Routine *Routine

	// Indirect is set on a variable's slot that holds the variable's
	// address, not the variable: a parameter's (its argument's address),
	// or a string of a run-time length's (made on the stack at entry); a
	// CHARACTER(*) string's slot holds its length after the address. The
	// variable's place is reached through it (Mem.Deferred).
	Indirect bool

	// Described is the class A descriptor of an array whose bounds are
	// computed at its block's entry (lowerdynamic.go), set on the array's
	// own slot, which holds its first element's address: where the
	// debugger's table says the array is described.
	Described *Slot

	// Arg, when it isn't 0, makes the slot the argument list's longword
	// Arg, 4*Arg(AP), not a place in the frame: a parameter's address read
	// where the caller put it, which /OPTIMIZE's linkage pass makes of a
	// parameter's slot that only held a copy (internal/pli/opt's
	// linkage.go). Such a slot is in no routine's Slots.
	Arg int

	// InRegister makes the slot a register cell: a longword that
	// /OPTIMIZE's register allocator keeps in a register, Register (R0
	// to R11), for one of its variable's lives or for several
	// (internal/pli/opt's registers.go). Such a slot is in the routine's
	// Registers, not its Slots: a plain place of it is the register, Rn,
	// and a place through it (a pointer kept in a register) is (Rn).
	InRegister bool
	Register   int

	// Cell is the register cell the allocator moved a frame slot's uses
	// to, for /DEBUG's table: where the slot's value is while the
	// routine runs. It is set only if one register holds the value
	// wherever the routine uses it.
	Cell *Slot

	// Partial is set on a register cell that holds its variable in only
	// some of the places the routine uses it (the variable has other
	// lives in other registers, or in the frame): the storage map shows
	// it, and /DEBUG's table, which can say one place for a variable,
	// says the frame slot.
	Partial bool
}

// DatumKind is what a datum holds.
type DatumKind int

// The kinds of datum.
const (
	// TextDatum is a character string constant's characters.
	TextDatum DatumKind = iota

	// PackedDatum is a FIXED DECIMAL constant, packed decimal of Digits
	// digits (⌊Digits/2⌋+1 bytes, 8.2.2).
	PackedDatum

	// LongDatum is a FIXED BINARY constant as a longword.
	LongDatum

	// DescriptorDatum is a descriptor (Descriptor): complete, if what it
	// describes is a datum, or a prototype a DescriptorSlot is copied
	// from.
	DescriptorDatum

	// FloatDatum is a FLOAT constant, Float in Format's bytes; Spelling
	// is how the program wrote it, for the MACRO file's comment.
	FloatDatum

	// BitsDatum is a bit-string constant, Text its bits as 0s and 1s, the
	// first in the first byte's lowest bit (Phase 124's A.2): ⌈n/8⌉ bytes.
	BitsDatum

	// PictureDatum is a picture's block for PLIGRTL's PLIG$PIC_
	// routines, Text the picture (package picture's Text): its length,
	// p, q, and whether it is signed, then a role byte per character,
	// then its EDITPC pattern (PLIRTL_PICTURE.MAR has the layout).
	PictureDatum

	// FormatDatum is a GET EDIT's or PUT EDIT's format list as
	// PLIGRTL's PLIRTL_EDIT.MAR walks it: Entries, 16 bytes
	// each (FormatEntry).
	FormatDatum
)

// FormatEntry is one entry of a compiled format list (FormatDatum): a
// format item, a group's start or end, or the list's end. Its 16 bytes
// are the kind (sema's FormatKind), the flags (FormatArg1 ...), a B
// item's bits per digit as a word, then three longwords: two arguments,
// each a constant or the index of its value in the statement's argument
// vector, and a third: a P item's picture block's address, or a group's
// start the number of entries to its end.
type FormatEntry struct {
	Kind    int
	Flags   int
	Base    int
	Args    [2]int64
	Picture *Datum
	ToEnd   int
}

// The flags of a FormatEntry: which arguments it has, and which of them
// are indexes into the argument vector rather than constants.
const (
	FormatArg1       = 1
	FormatArg1Vector = 2
	FormatArg2       = 4
	FormatArg2Vector = 8
)

// Datum is one item of the routine's constant data.
type Datum struct {
	// Name is the datum's name, $Kn.
	Name string
	Kind DatumKind

	// Text is a TextDatum's characters, or a BitsDatum's bits.
	Text string

	// Value and Digits are a PackedDatum's value and digits, or a
	// LongDatum's value (Digits unused).
	Value  *big.Int
	Digits int

	// Descriptor is a DescriptorDatum's descriptor.
	Descriptor *Descriptor

	// Entries are a FormatDatum's entries.
	Entries []FormatEntry

	// Float, Format, and Spelling are a FloatDatum's value, already
	// rounded to its format, the format, and the value as PL/I writes it.
	Float    vaxfloat.Value
	Format   vaxfloat.Format
	Spelling string
}

// Size is the datum's size in bytes.
func (d *Datum) Size() int {
	switch d.Kind {
	case TextDatum:
		return len(d.Text)
	case BitsDatum:
		return (len(d.Text) + 7) / 8
	case PictureDatum:
		p, _ := picture.Parse(d.Text)

		return 8 + p.Length + len(p.Pattern)
	case FormatDatum:
		return 16 * len(d.Entries)
	case PackedDatum:
		return d.Digits/2 + 1
	case DescriptorDatum:
		return d.Descriptor.Size()
	case FloatDatum:
		return d.Format.Size()
	}

	return 4
}

// Class is a descriptor's class, the calling standard's DSC$K_CLASS_x.
type Class int

// The classes used so far.
const (
	// ClassS is a scalar string: a CHARACTER value.
	ClassS Class = 1

	// ClassD is a dynamic string, whose storage LIBRTL's STR$ routines
	// allocate and free: a RETURNS(CHARACTER(*)) function's value.
	ClassD Class = 2

	// ClassVS is a varying string: DSC$W_MAXSTRLEN the most characters,
	// DSC$A_POINTER the length word before them (CHARACTER VARYING).
	ClassVS Class = 11

	// ClassSD is a scalar decimal: a number with its digits and scale,
	// which PLIGRTL needs for a FIXED value's LIST width (A.7).
	ClassSD Class = 9

	// ClassUBS is an unaligned bit string: DSC$L_POS bits past the byte
	// DSC$A_POINTER addresses, DSC$W_LENGTH bits long (Phase 124's A.2).
	ClassUBS Class = 13

	// ClassComplex is govax's own class for a complex value (the calling
	// standard leaves 192 to 255 to users): a longword (length 0, data
	// type 0, the class), then the real part's class SD descriptor and
	// the imaginary part's, 28 bytes, which PLIGRTL's conversions and
	// stream I/O take (lowercomplex.go's complexItem).
	ClassComplex Class = 192
)

// Dtype is a descriptor's data type, the calling standard's DSC$K_DTYPE_x.
type Dtype int

// The data types used so far.
const (
	DtypeZ  Dtype = 0  // unspecified
	DtypeB  Dtype = 6  // a byte integer
	DtypeW  Dtype = 7  // a word integer
	DtypeL  Dtype = 8  // a longword integer
	DtypeF  Dtype = 10 // F_floating
	DtypeD  Dtype = 11 // D_floating
	DtypeT  Dtype = 14 // text: CHARACTER
	DtypeNU Dtype = 15 // numeric string, unsigned: a picture's characters
	DtypeP  Dtype = 21 // packed decimal
	DtypeG  Dtype = 27 // G_floating
	DtypeH  Dtype = 28 // H_floating
	DtypeVU Dtype = 34 // unaligned bit string: BIT
	DtypeVT Dtype = 37 // varying text: CHARACTER VARYING
)

// String is the type's letter, as DSC$K_DTYPE_ names it.
func (t Dtype) String() string {
	switch t {
	case DtypeB:
		return "B"
	case DtypeW:
		return "W"
	case DtypeL:
		return "L"
	case DtypeT:
		return "T"
	case DtypeP:
		return "P"
	case DtypeF:
		return "F"
	case DtypeD:
		return "D"
	case DtypeG:
		return "G"
	case DtypeH:
		return "H"
	case DtypeNU:
		return "NU"
	case DtypeVU:
		return "VU"
	}

	return "?"
}

// DtypeOf is the descriptor data type of a binary value's width.
func DtypeOf(w Width) Dtype {
	switch w {
	case Byte:
		return DtypeB
	case Word:
		return DtypeW
	}

	return DtypeL
}

// FloatDtype is the descriptor data type of a floating format.
func FloatDtype(f vaxfloat.Format) Dtype {
	switch f {
	case vaxfloat.D:
		return DtypeD
	case vaxfloat.G:
		return DtypeG
	case vaxfloat.H:
		return DtypeH
	}

	return DtypeF
}

// Descriptor is a VAX calling standard descriptor: DSC$W_LENGTH,
// DSC$B_DTYPE, DSC$B_CLASS, DSC$A_POINTER, and for class SD DSC$B_SCALE
// (at byte 8) and DSC$B_DIGITS (at byte 9), then DSC$B_AFLAGS and a
// reserved byte, 12 bytes in all; for class UBS DSC$L_POS (at byte 8).
type Descriptor struct {
	Class Class
	Dtype Dtype

	// Length is DSC$W_LENGTH: a string's characters, a binary value's
	// bytes, a packed value's digits (the standard's rule for DTYPE_P), a
	// bit string's bits.
	Length int

	// Pos is a class UBS descriptor's DSC$L_POS: the bit string's first
	// bit, counted from the byte DSC$A_POINTER addresses.
	Pos int

	// Digits and Scale are a class SD descriptor's DSC$B_DIGITS and
	// DSC$B_SCALE: the precision, and the power of ten the stored integer
	// is multiplied by, so -q for FIXED DECIMAL(p,q) (the calling
	// standard's rule).
	Digits, Scale int

	// BinaryScale is DSC$B_AFLAGS's DSC$V_FL_BINSCALE (bit 3): the scale
	// is a power of two, not of ten (the calling standard's rule for a
	// scaled binary number), so -q for FIXED BINARY(p,q).
	BinaryScale bool

	// Points is the datum described; nil in a prototype, whose address
	// is filled in at each use.
	Points *Datum

	// Bounds and ArraySize are a class A descriptor's: each dimension's
	// lower and upper bounds, and DSC$L_ARSIZE, the array's bytes
	// (lowerstar.go). Its Length is an element's.
	Bounds    []sema.Bound
	ArraySize int
}

// Size is the descriptor's size in bytes: 8 for class S, 12 for SD and
// UBS, and for class A 20 and three longwords a dimension (its multiplier
// and its bounds).
func (d *Descriptor) Size() int {
	switch d.Class {
	case ClassSD, ClassUBS:
		return 12
	case ClassA:
		return 20 + 12*len(d.Bounds)
	}

	return 8
}

// Mem is a place in memory: Offset bytes past a frame slot, a datum, or a
// STATIC variable,
// and, for an array's element whose subscripts aren't all constants, Index
// times Scale bytes further. Index is a longword, an element's number from
// the virtual origin (sema's Array), and Scale the element's size, so the
// code generator can often use the VAX's indexed mode, which multiplies by
// the operand's size: MOVW A-22(FP)[R0], ... With an Index, Offset may lie
// outside the slot: it is the virtual origin's place, not an element's.
//
// A bit string's place may start inside a byte: Bit is how many bits past
// the byte the rest of the place names it starts, a constant or a longword,
// nil for none (Phase 124's A.7). Only a bit field's instructions, EXTZV
// and INSV, and a class UBS descriptor read it; it may be any longword,
// so an element of a packed array of bit strings is its array's start
// with the element's bit offset here, and no Index.
type Mem struct {
	Slot   *Slot
	Datum  *Datum
	Static *Static
	Offset int
	Index  Value
	Scale  int
	Bit    Value

	// Deferred is set on a place reached through the address in Slot: a
	// string made on the stack (A.8), @slot(FP). Its Offset is added as
	// an index would be.
	Deferred bool

	// Frame, when it isn't nil, is the frame pointer of the activation
	// whose frame Slot is in, a longword value (the static link walked,
	// PHASE-125's A.6): an outer block's variable, Slot(Rn).
	Frame Value
}

// Block is a basic block: statements that run one after another, then a
// terminator that says where control goes.
type Block struct {
	// Name is the block's name in dumps, Bn; the code generator names
	// its label.
	Name string

	// Note says what the block is, for the dump and the MACRO file: "DO's
	// body", "IF's ELSE".
	Note string

	Stmts []Stmt
	End   Terminator

	// Exported is set on a block a nested routine reaches by a non-local
	// GOTO or a LABEL value: its label is a symbol the other routine can
	// name (CodeAddr, SetLabel's Routine).
	Exported bool

	// Inline is set on a block whose code was written for another
	// routine and expanded here in place of a call of it (/OPTIMIZE's
	// inlining, internal/pli/opt's inline.go): which routine, and where
	// the call was. nil for the routine's own code.
	Inline *Inline
}

// Inline says that a block's code is another routine's, expanded in line
// where the routine was called. A traceback names a place in a program by
// the routines on the stack, one row for each call; code expanded in line
// has no call, so these are what keep its rows: the code generator marks
// each stretch of such code in the MACRO file, and the traceback shows a
// place inside one as a row for the routine it came from and then a row
// for the place of the call (internal/dbgtable's InlineBegin).
type Inline struct {
	// Routine is the name of the routine the code came from (its MACRO
	// symbol, as its entry point is named).
	Routine string

	// Line is the line of the statement that called it, as the listing
	// numbers lines; 0 if it isn't known.
	Line int

	// Parent is the code the call itself was in, when that was expanded
	// in line too: nil when the call was the routine's own.
	Parent *Inline
}

// Stmt is a statement of a block.
type Stmt interface {
	stmt()
}

// Line marks where a PL/I statement's code starts: the code generator
// writes the statement's source lines there.
type Line struct {
	Pos source.Pos

	// Inlined is set on the mark of a statement of another routine whose
	// code was expanded here (Block.Inline), and on the mark that comes
	// back to the calling statement after it: the code generator writes
	// only the line's number, so that a traceback names the right line,
	// and leaves the line's text where the routine it is in shows it.
	Inlined bool
}

// SaveSP stores the stack pointer at To, a longword: where a statement that
// makes strings on the stack (StackAlloc) began, so that RestoreSP can give
// the room back at its end (PHASE-124's A.8).
type SaveSP struct {
	To Mem
}

// RestoreSP sets the stack pointer to the longword at From: SaveSP's.
type RestoreSP struct {
	From Mem
}

// StackAlloc makes room on the stack for Size bytes, a longword value
// rounded up to longwords, and stores its address at To: a string whose
// length is known only when the program runs.
type StackAlloc struct {
	Size Value
	To   Mem
}

// SetLabel stores at To the LABEL value of the statement Block starts in
// this activation: its address, then the frame pointer (14.6.2). With
// Routine, Block is that outer routine's (exported), and Frame its
// activation's frame, the static link walked.
type SetLabel struct {
	To      Mem
	Block   *Block
	Routine *Routine
	Frame   Value
}

// SetEntry stores at To an ENTRY value (13.2.1.2): Routine's address, then
// Link, the static link a call through the value gives it (0 if nil: an
// external procedure needs none).
type SetEntry struct {
	To      Mem
	Routine string
	Link    Value
}

// SetHandler puts Routine, a condition handler, at 0(FP), where VMS looks
// for the frame's handler: MOVAB G^Routine,(FP).
type SetHandler struct {
	Routine string
}

// Assign stores Value at To, in Value's width.
type Assign struct {
	To    Mem
	Value Value
}

// Move copies a character string, padding it with blanks or cutting it to
// the target's length (12.1): MOVC3 when the lengths are the same
// (SameLength), else MOVC5. MOVC3 and MOVC5 are right for strings that
// overlap (the VAX Architecture), so S = SUBSTR(S,2) needs no temporary.
type Move struct {
	To, From Text

	// Apart says the two strings share no byte, which /OPTIMIZE's moves
	// pass has proved (internal/pli/opt's moves.go). MOVC3 copies strings
	// that overlap correctly whichever comes first in memory; a copy made
	// of several smaller moves (MOVQ, MOVL) doesn't, so the code generator
	// writes one for a string longer than a quadword only where this is
	// set.
	Apart bool

	// Whole says the move is the assignment of one variable to another
	// like it, whole: a structure to a structure, an array's element to
	// the other array's, a character-string variable to another. Of each
	// of those the language says the two variables' storage must not
	// overlap, "unless the arrays are identical" (Programming in VAX-11
	// PL/I, the chapters on assignment). So under /OPTIMIZE such a move
	// may be made of several smaller ones too, as an Apart one is, going
	// up from the lowest address, which is also right for a variable
	// assigned to itself. A move whose source is an expression's value
	// (SUBSTR(S, 2), which programs do assign to S itself) is never
	// marked.
	Whole bool
}

// MaxPieceMove is the longest string the code generator copies or fills a
// piece at a time, by MOVQ and MOVL, under /OPTIMIZE: eight quadwords.
// Past that the one instruction of a MOVC3 is the better bargain.
const MaxPieceMove = 64

// Fill stores Byte in each of the Length bytes at To: MOVC5 with nothing
// to copy, so all of it is fill. Lowering writes it only under /OPTIMIZE,
// for a whole bit array given one value (lowerarray.go's fillBits).
type Fill struct {
	To     Mem
	Length int
	Byte   byte
}

// Call calls a routine by the VAX calling standard: Args pushed last
// first, CALLS. An argument passed by reference is an Addr; by value, a
// longword. A function's value, R0, is stored at Result if it isn't nil:
// a place without an index; R0:R1, a quadword, if Quad is set. Link, when
// it isn't nil, is put in R1 just before the CALLS: a nested block's
// static link (PHASE-125's A.6).
//
// A call through an ENTRY value has no Routine: Via is the value's place,
// its first longword the routine's address (Link its second).
type Call struct {
	Routine string
	Via     *Mem
	Args    []Value
	Result  *Mem
	Quad    bool
	Link    Value
}

// Insert stores the low Size bits of Value, a longword, in the bit field
// at To (To's Bit its first bit): INSV. Size is a constant from 0 to 32 or
// a longword holding one; a field of 0 bits is no store. So a bit string
// of 32 bits or fewer is stored padded with zeros or cut on the right
// (8.4.2), since its value has zeros past its length (Field).
type Insert struct {
	To    Mem
	Size  Value
	Value Value
}

// Packed is a packed decimal operand: Digits digits at a place, ⌊Digits/2⌋+1
// bytes. Its scale isn't kept: lowering has lined the operands of every
// statement up (lowerdecimal.go), so the instructions see integers.
type Packed struct {
	At     Mem
	Digits int
}

// Decimal computes Left op Right into To, packed decimal: ADDP6, SUBP6,
// MULP, or DIVP for Add, Sub, Mul, and Div (no Neg: lowering subtracts from
// a zero). A result too large for To's digits is a decimal overflow trap
// (the entry mask's DV: FIXEDOVERFLOW), a division by zero a trap always.
// DIVP's quotient is truncated toward zero.
type Decimal struct {
	Kind            OpKind
	To, Left, Right Packed
}

// Shift stores From in To shifted Count digits, left for a positive count
// and right for a negative one, the digits shifted out truncated (A.1.1):
// ASHP, or MOVP for a copy of the same length. Round rounds instead, half
// away from zero, as ROUND does: ASHP's round operand 5, which it adds to
// the first digit shifted out. A value too large for To's digits is a
// decimal overflow trap.
type Shift struct {
	To, From Packed
	Count    int
	Round    bool
}

// Floating is a FLOAT operand: a value of a VAX floating format at a place
// (lowerfloat.go): F 4 bytes, D and G 8, H 16.
type Floating struct {
	At     Mem
	Format vaxfloat.Format

	// Complex makes the operand a complex value, two of Format's values
	// side by side, the real part first (lowercomplex.go): only a
	// MathCall's or a Power's operand or result is one.
	Complex bool
}

// Size is the operand's bytes: its format's, twice that for a complex one.
func (f Floating) Size() int {
	if f.Complex {
		return 2 * f.Format.Size()
	}

	return f.Format.Size()
}

// Float computes Left op Right into To, all of one format: ADDx3, SUBx3,
// MULx3, or DIVx3 (the two-operand forms when To is an operand), or for
// Neg, which has no Right, MNEGx. The result is rounded to the format; one
// too large is a floating overflow fault (OVERFLOW), a division by zero a
// fault always (ZERODIVIDE), and one too small zero, or a fault if the
// PSW's FU is set (UNDERFLOW, OPTIONS(UNDERFLOW)).
type Float struct {
	Kind            OpKind
	To, Left, Right Floating
}

// FloatMove stores From in To: MOVx for one format, else the conversion
// CVTxy, rounding (CVTRxy isn't needed: the VAX's floating conversions to a
// shorter format round). The VAX has no conversion between D and G, and
// lowering never asks for one: a compilation has only one of them.
type FloatMove struct {
	To, From Floating
}

// LongToPacked converts a longword to packed decimal: CVTLP From,To. A
// value too large for To's digits is a decimal overflow trap
// (FIXEDOVERFLOW). It changes R0 to R3.
type LongToPacked struct {
	To   Packed
	From Value
}

// PackedToLong converts packed decimal, an integer, to a longword at To:
// CVTPL From,To. A value that doesn't fit a longword is an integer
// overflow trap (FIXEDOVERFLOW). It changes R0 to R3.
type PackedToLong struct {
	To   Mem
	From Packed
}

// LongToFloat converts a longword to a floating format, rounding:
// CVTLx From,To.
type LongToFloat struct {
	To   Floating
	From Value
}

// FloatToLong converts a floating value to a longword at To, truncating
// toward zero: CVTxL From,To. A value that doesn't fit a longword is an
// integer overflow trap (FIXEDOVERFLOW).
type FloatToLong struct {
	To   Mem
	From Floating
}

// Power computes Base ** Exponent into To by one of MTHRTL's OTS$ routines
// (lowerpower.go): Routine takes its arguments by value, the base's
// longwords then the exponent's, and returns the result in R0 and up, two
// longwords for D and G, four for H (the _R3 routines). Integer is the
// exponent of an OTS$POWxJ routine, a longword; Real, of Base's format, an
// OTS$POWxx routine's, when Integer is nil. To has no index: the call
// changes the registers one would be in.
type Power struct {
	Routine  string
	To, Base Floating
	Integer  Value
	Real     Floating
}

// A Power whose operands are Complex (lowercomplex.go) is an OTS$ routine
// of complex values by value: OTS$POWCJ and its kind (Integer the
// exponent), OTS$DIVC and its kind (Real the divisor), each part's
// longwords pushed, the result's in R0 and up (R0:R1 for F, R0 to R3 for D
// and G).

// MathCall computes To by one of MTHRTL's MTH$ routines of To's format
// (lowerbuiltin.go): Args, of that format too, passed by reference, the
// result coming back in R0 or R0:R1, or, when it is longer (H, and a D, G,
// or H complex value), through a hidden first argument, To's address. To
// has no index: the call changes the registers one would be in. A Complex
// To or argument is MTHRTL's complex functions' and PLIGRTL's complex H
// routines' (lowercomplex.go): MTH$CSQRT returns R0:R1, MTH$CGSQRT through
// the hidden argument.
type MathCall struct {
	Routine string
	To      Floating
	Args    []Floating

	// Long, when it isn't nil, is a longword passed by reference after
	// Args: PLIG$CHPOWJ's integer exponent.
	Long *Mem
}

// When runs Then if If holds, else Else: a test inside the computing of one
// value (a built-in's, lowerbuiltin.go), which, unlike a Branch, can stand
// in a condition's Before statements. Then and Else are statements of the
// same block, neither with a terminator; either may be empty.
type When struct {
	If         Cond
	Then, Else []Stmt
}

func (*Line) stmt()         {}
func (*MathCall) stmt()     {}
func (*When) stmt()         {}
func (*Power) stmt()        {}
func (*Assign) stmt()       {}
func (*SetLabel) stmt()     {}
func (*SetHandler) stmt()   {}
func (*SetEntry) stmt()     {}
func (*SaveSP) stmt()       {}
func (*RestoreSP) stmt()    {}
func (*StackAlloc) stmt()   {}
func (*Move) stmt()         {}
func (*Fill) stmt()         {}
func (*Insert) stmt()       {}
func (*Call) stmt()         {}
func (*Decimal) stmt()      {}
func (*Shift) stmt()        {}
func (*Float) stmt()        {}
func (*FloatMove) stmt()    {}
func (*LongToPacked) stmt() {}
func (*PackedToLong) stmt() {}
func (*LongToFloat) stmt()  {}
func (*FloatToLong) stmt()  {}

// Text is a character string in memory: its first byte and its length.
// A string whose length is known only when the program runs (a VARYING
// variable's, a SUBSTR's of a computed length, Phase 124's A.8) has Len,
// the length as a value, a word or longword loaded from a place without
// an index (its VARYING length word, or a temporary): the character
// instructions take a length operand from memory, and the code generator
// needs no register for it. Length is then the most it can be: the room
// at At.
type Text struct {
	At     Mem
	Length int
	Len    Value
}

// SameLength reports whether two strings are surely of one length: both of
// the same length known when compiling, or both of the length a program
// reads from the same place.
func SameLength(a, b Text) bool {
	if a.Len == nil || b.Len == nil {
		return a.Len == nil && b.Len == nil && a.Length == b.Length
	}

	x, okA := a.Len.(*Load)
	y, okB := b.Len.(*Load)

	return okA && okB && *x == *y
}

// Terminator ends a block.
type Terminator interface {
	terminator()
}

// Jump goes to another block.
type Jump struct {
	To *Block
}

// Branch goes to Then if the condition holds, else to Else.
type Branch struct {
	If         Cond
	Then, Else *Block
}

// Return returns from the routine with Status in R0. A main procedure
// returns 1, SS$_NORMAL (5.2). A function whose value is returned in
// registers returns instead the quadword at Result in R0:R1 (Status is
// then nil).
type Return struct {
	Status Value
	Result *Mem
}

// NoReturn ends a block that control never leaves: after a call of
// PLIG$STOP.
type NoReturn struct{}

// Switch goes to Targets[i - Low] for an Index value i from Low to
// Low+len(Targets)-1, and to Default for any other: the VAX's CASEL, a
// GOTO to an element of a label array (14.6.1).
type Switch struct {
	Index   Value
	Low     int64
	Targets []*Block
	Default *Block
}

// JumpVia goes to the statement the LABEL value at At holds (two
// longwords, the address and the activation's frame): a GOTO through a
// LABEL variable. A value of another activation is a nonlocal GOTO, which
// until Phase 127 stops the program (PLIG$ERROR).
type JumpVia struct {
	At Mem
}

func (*Jump) terminator()     {}
func (*Branch) terminator()   {}
func (*Return) terminator()   {}
func (*NoReturn) terminator() {}
func (*Switch) terminator()   {}
func (*JumpVia) terminator()  {}

// Value is an expression tree of FIXED BINARY values: constants, loads,
// addresses, and operations, each of a width.
type Value interface {
	Width() Width
}

// Register is a register's value, a longword: R1, where a nested block's
// caller puts its static link, or FP, the current activation's frame
// pointer (PHASE-125's A.6).
type Register struct {
	N int
}

// The registers a Register names.
const (
	R1 = 1
	AP = 12
	FP = 13
)

// Width returns the value's width.
func (*Register) Width() Width { return Long }

// Arg is the nth longword of the routine's argument list, n from 1: n(AP),
// an argument's address (or a descriptor's), which the entry code copies
// to its parameter's slot.
type Arg struct {
	N int
}

// Width returns the value's width.
func (*Arg) Width() Width { return Long }

// Const is a constant of a width.
type Const struct {
	Value int64
	W     Width
}

// Load is the value at From, of width W.
type Load struct {
	From Mem
	W    Width
}

// Addr is the address of a place, a longword.
type Addr struct {
	Of Mem
}

// CodeAddr is the address of Block, a block of Routine (an outer routine's,
// Exported, the target of a non-local GOTO), a longword.
type CodeAddr struct {
	Routine *Routine
	Block   *Block
}

// Width returns the value's width.
func (*CodeAddr) Width() Width { return Long }

// GlobalAddr is the address of a global symbol, a longword: a routine of
// PLIGRTL (PLIG$HANDLER, put at 0(FP) as a frame's condition handler)
// or of the program (an ON-unit's routine). MACRO writes it G^name, which
// LINK resolves wherever the symbol is, in this image or a shareable one.
type GlobalAddr struct {
	Name string
}

// Width returns the value's width.
func (*GlobalAddr) Width() Width { return Long }

// OpKind is an operation of Op.
type OpKind int

// The operations, all on longwords. Integer overflow traps (the entry
// mask's IV), and division by zero always.
const (
	Add OpKind = iota
	Sub
	Mul
	Div // truncating toward zero, DIVL's rule (A.3.3)
	Neg

	// Ash is Left shifted Right bits to the left, Right a constant count
	// (ASHL): a scaled FIXED BINARY value moved to a larger scale. A bit
	// shifted out that isn't the sign traps (FIXEDOVERFLOW). Shifts to
	// the right truncate toward zero, and are divisions (lowerbinary.go).
	Ash

	// BitAnd, BitOr, and BitXor are the logical operations on every bit of
	// two longwords, which never trap: a bit string of 32 bits or fewer
	// held in a longword, its first bit the lowest (Phase 124's A.7). They
	// are MCOML and BICL3, BISL3, and XORL3.
	BitAnd
	BitOr
	BitXor
)

// opNames are the operations' names in dumps.
var opNames = [...]string{"add", "sub", "mul", "div", "neg", "ash", "and", "or", "xor"}

// String is the operation's name.
func (k OpKind) String() string { return opNames[k] }

// Op is an operation on longwords; Neg has no Right.
type Op struct {
	Kind        OpKind
	Left, Right Value
}

// WideKind is a Wide operation.
type WideKind int

// The wide operations.
const (
	// WideMul is trunc(Left·Right / 2^Shift): a scaled FIXED BINARY
	// product whose scale the 31-digit cap made smaller than the operands'
	// together, computed exactly in a quadword (EMUL), then divided back
	// into a longword (EDIV), which traps if the quotient doesn't fit.
	WideMul WideKind = iota

	// WideDiv is trunc(Left·2^Shift / Right): a scaled FIXED BINARY
	// quotient, the dividend shifted in a quadword (EMUL by 1, ASHQ) so
	// that the quotient has its scale (A.8), then EDIV.
	WideDiv
)

// wideNames are the wide operations' names in dumps.
var wideNames = [...]string{"wmul", "wdiv"}

// String is the operation's name.
func (k WideKind) String() string { return wideNames[k] }

// Wide is an operation on longwords done through a quadword (lowerbinary.go):
// a longword result, truncated toward zero, trapping if it doesn't fit a
// longword (the entry mask's IV: FIXEDOVERFLOW), or for a zero divisor.
// Shift is from 1 to 31 for WideMul and 1 to 63 for WideDiv.
type Wide struct {
	Kind        WideKind
	Left, Right Value
	Shift       int
}

// Field is the value of a bit field: Size bits at At (At's Bit its first
// bit), zero-extended to a longword: EXTZV. Size is a constant from 0 to
// 32 or a longword holding one. A bit string of 32 bits or fewer is a
// Field, its first bit the value's lowest and zeros past its length (Phase
// 124's A.7). Signed sign-extends instead (EXTV): the INT built-in's
// field read as a signed integer.
type Field struct {
	At     Mem
	Size   Value
	Signed bool
}

// BitOrder compares two bit strings of 32 bits or fewer held in longwords
// (Field's form), as PL/I orders bit strings (Phase 124's A.4): the first
// bit that differs decides, the string with 1 there the greater; zeros past
// a string's length make the shorter as though padded. Its value is -1, 0,
// or 1, as Left is less than, equal to, or greater than Right: XORL3, then
// the differing bits' lowest isolated and tested in Left.
type BitOrder struct {
	Left, Right Value
}

// Convert is a value converted to another width: CVTBL, CVTLW, and the
// rest. A conversion to a narrower width traps when the value doesn't fit
// (FIXEDOVERFLOW: A.1.1, a binary target judged by its storage).
type Convert struct {
	To   Width
	From Value
}

// Width returns the value's width.
func (v *Const) Width() Width    { return v.W }
func (v *Load) Width() Width     { return v.W }
func (v *Addr) Width() Width     { return Long }
func (v *Op) Width() Width       { return Long }
func (v *Wide) Width() Width     { return Long }
func (v *Convert) Width() Width  { return v.To }
func (v *Field) Width() Width    { return Long }
func (v *BitOrder) Width() Width { return Long }

// Cond is a condition a Branch tests.
type Cond interface {
	cond()
}

// Relation is a comparison's relation.
type Relation int

// The relations.
const (
	Eq Relation = iota
	Ne
	Lt
	Le
	Gt
	Ge
)

// relationNames are the relations' names in dumps.
var relationNames = [...]string{"eq", "ne", "lt", "le", "gt", "ge"}

// String is the relation's name.
func (r Relation) String() string { return relationNames[r] }

// Cmp compares two longwords, signed. Before are the statements that
// compute what its operands read (a conversion's), as DecimalCmp's.
type Cmp struct {
	Rel         Relation
	Left, Right Value
	Before      []Stmt
}

// TextCmp compares two character strings, the shorter padded with blanks
// (12.2.2): CMPC3, or CMPC5 with a blank fill, then an unsigned branch.
// Before are the statements that compute the operands (a || or a SUBSTR),
// as DecimalCmp's.
type TextCmp struct {
	Rel         Relation
	Left, Right Text
	Before      []Stmt
}

// And holds if both its conditions do; Left is tested first, and Right
// only if it holds (12.3 lets a test stop once its value is known).
type And struct {
	Left, Right Cond
}

// Or holds if either of its conditions does; Left is tested first.
type Or struct {
	Left, Right Cond
}

// Not holds if its condition doesn't.
type Not struct {
	Of Cond
}

// DecimalCmp compares two packed decimal values of one scale, signed:
// CMPP3 for operands of one length, else CMPP4.
type DecimalCmp struct {
	Rel         Relation
	Left, Right Packed

	// Before are the statements that compute the operands, written just
	// before the comparison, so that they run only when the test does.
	Before []Stmt
}

// FloatCmp compares two FLOAT values of one format, signed: CMPx. Before
// are the statements that compute the operands, as DecimalCmp's.
type FloatCmp struct {
	Rel         Relation
	Left, Right Floating
	Before      []Stmt
}

func (*Cmp) cond()        {}
func (*TextCmp) cond()    {}
func (*DecimalCmp) cond() {}
func (*FloatCmp) cond()   {}
func (*And) cond()        {}
func (*Or) cond()         {}
func (*Not) cond()        {}

// Successors are the blocks a terminator can go to, each once, in the
// order it names them. A JumpVia's are whichever blocks the routine has
// made LABEL values of, which the terminator doesn't name: nil here, and
// a caller that needs them finds them (internal/pli/opt's graph).
func Successors(t Terminator) []*Block {
	var list []*Block

	add := func(b *Block) {
		if b != nil && !slices.Contains(list, b) {
			list = append(list, b)
		}
	}

	switch t := t.(type) {
	case *Jump:
		add(t.To)
	case *Branch:
		add(t.Then)
		add(t.Else)
	case *Switch:
		for _, b := range t.Targets {
			add(b)
		}

		add(t.Default)
	}

	return list
}
