package ir

import (
	"github.com/tucats/govax/internal/fortran/ast"
	"github.com/tucats/govax/internal/fortran/sema"
	"github.com/tucats/govax/internal/vaxfloat"
)

// Kind is what kind of routine a program unit becomes.
type Kind int

// The kinds of routine.
const (
	Main Kind = iota
	Subroutine
	Function
	BlockData
	Module
)

// String names the kind, for the dump.
func (k Kind) String() string {
	return [...]string{"main", "subroutine", "function", "block data", "module"}[k]
}

// Global reports whether the routine r is entered at a global .ENTRY: any but
// an internal procedure, whose host isn't a module.
func (r *Routine) Global() bool {
	return r.Host == nil || r.Host.Kind == Module
}

// NoCode reports whether a routine of the kind has no code: a block data
// subprogram's, or a module's, which are only storage and its initial values.
func (k Kind) NoCode() bool {
	return k == BlockData || k == Module
}

// Type is a value's type as the machine sees it: what size it is and
// which instructions work on it. FORTRAN's INTEGER*4 and LOGICAL*4 are
// both a longword, so both are Long here, and INTEGER*2 and LOGICAL*2 both
// a Word; the difference that matters (how a LOGICAL is tested, what a
// descriptor says it is) has been settled by the time a value is lowered.
type Type int

// The types. None is a subroutine's (absent) result.
const (
	None   Type = iota
	Long        // a longword: INTEGER*4, LOGICAL*4; the L of ADDL3
	Float       // F_floating: REAL*4; the F of ADDF3
	Byte        // a byte: BYTE, LOGICAL*1; the B of BISB3
	Word        // a word: INTEGER*2, LOGICAL*2; the W of ADDW3
	Double      // D_floating: REAL*8; the D of ADDD3
	GFloat      // G_floating: REAL*8 under /G_FLOATING; the G of ADDG3
	HFloat      // H_floating: REAL*16; the H of ADDH3
	Quad        // a quadword moved whole: COMPLEX*8; the Q of MOVQ
	Octa        // an octaword moved whole: COMPLEX*16; the O of MOVO

	// Hexa is 32 bytes, COMPLEX*32 (Fortran 90's COMPLEX(16)), two
	// H_floating parts. No VAX instruction takes one: the value is a place,
	// a constant, or an argument's address, but never loaded, moved, or
	// stored whole (lowering moves it as two Octas, and Check refuses a
	// Load or an Assign of one). An index into an array of them counts
	// whole values, as any index does; the code generator gives an address
	// of one with MOVAO and the index doubled.
	Hexa
)

// String is the type's letter, the suffix of the VAX instructions that
// work on it: L, F, B, W, D, G, H, Q, O; and X for Hexa, which no
// instruction has.
func (t Type) String() string {
	return [...]string{"", "L", "F", "B", "W", "D", "G", "H", "Q", "O", "X"}[t]
}

// Size is the type's size in bytes.
func (t Type) Size() int {
	return [...]int{0, 4, 4, 1, 2, 8, 8, 16, 8, 16, 32}[t]
}

// Integer reports whether t is an integer type: Byte, Word, or Long.
func (t Type) Integer() bool {
	return t == Byte || t == Word || t == Long
}

// Floating reports whether t is a floating type: Float, Double, GFloat, or
// HFloat.
func (t Type) Floating() bool {
	return t == Float || t == Double || t == GFloat || t == HFloat
}

// Format is a floating type's VAX format.
func (t Type) Format() vaxfloat.Format {
	switch t {
	case Double:
		return vaxfloat.D
	case GFloat:
		return vaxfloat.G
	case HFloat:
		return vaxfloat.H
	}

	return vaxfloat.F
}

// Width is how many registers a value of type t takes: one for a longword
// or less, two for a D, G, or Quad value (Rn and Rn+1, the low-addressed
// half in Rn), four for an H or Octa value.
func (t Type) Width() int {
	return max(t.Size()/4, 1)
}

// Routine is one program unit, lowered: its storage, its read-only data,
// and its code as a list of basic blocks.
type Routine struct {
	// Name is the routine's entry point: SQUARES, ISQ, SQUARES$MAIN.
	Name string

	// Checks is what the unit's /CHECK asks of its code. Overflow and Underflow are its
	// entry points' to set, and make what an optimizer may do differ (opt's mayFault).
	Checks sema.Checks

	Kind Kind

	// Result is a function's type, whose value Return leaves in R0 (and the
	// registers after it, for a value wider than a longword); None for a
	// function whose value goes through a hidden first argument.
	Result Type

	// Params are the dummy arguments, in order, after a function's hidden
	// argument if it has one: the function's name, the place of its value
	// or, for a CHARACTER function, the descriptor of that place.
	Params []*Param

	// Cells are the routine's static storage, its contribution to the
	// $LOCAL program section, in order: the program's variables and
	// arrays where semantic analysis put them, then the compiler's own
	// cells (DO loop counts and steps, temporaries, descriptors filled
	// at run time).
	Cells []*Cell

	// LocalSize is the size of the routine's $LOCAL storage, in bytes.
	LocalSize int

	// FrameSize is the size of the frame area, holding its AUTOMATIC variables,
	// that each entry point reserves on the stack, in bytes.
	FrameSize int

	// Reentrant says the routine may be active more than once at a time: its unit
	// is RECURSIVE (sema.Unit.Recursive). Its compiler's cells are then in the frame
	// area, as its unsaved variables are, so that no two activations share one
	// (NewCell); only a FORMAT's parsed form ($FCn) stays in $LOCAL, being the same
	// for every activation (docs/planning/PHASE-89 - reentrant FORTRAN.md, Decision 2).
	Reentrant bool

	// Data are the routine's read-only data, its contribution to the
	// $PDATA program section: constants passed by reference, texts,
	// descriptors, and I/O control blocks.
	Data []*Datum

	// Entries are a routine's entry points when its unit has ENTRY
	// statements, the header's first; nil otherwise (lowerentry.go).
	Entries []*Entry

	// VFEs are the routines of the FORMAT statements used here that have
	// variable format expressions (lowervfe.go).
	VFEs []*VFERoutine

	// Selector, in a function whose entry points return values of different
	// types, is the cell where each entry point leaves its Number, for the
	// return to go by; nil otherwise.
	Selector *Cell

	// Counted are the routine's loops of DO's kind that an optimizer could close on their
	// limits, as lowering wrote them; nil once it has looked.
	Counted []*CountedLoop

	// Blocks are the routine's code, in the order the code generator
	// lays them out; the first is the entry. A block data subprogram has
	// none: it has only storage and initial values.
	Blocks []*Block

	// Initials are the initial values of the routine's variables, in
	// order of place: bytes in the image, which no code stores.
	Initials []*sema.Initial

	// Externals are the names an EXTERNAL statement says are routines
	// outside the unit (a dummy argument's aside), which the object module
	// refers to whether or not any code calls them.
	Externals []string

	// Unit is the program unit the routine came from.
	Unit *sema.Unit

	// Host is the routine an internal procedure lies in, and Local the
	// procedure's own name, its Name being the host's, a period, and Local
	// (HOST.INNER); nil and "" for any other routine. An internal procedure is
	// entered at a local label, not a global .ENTRY, and reaches its host's cells
	// and dummy arguments by the host's own names for them (lowerinternal.go).
	Host  *Routine
	Local string

	// HostFP is, in an internal procedure of a host whose storage is in its
	// stack frame, the hidden last argument by which the host passes its FP,
	// after the dummy arguments (and not among Params); nil otherwise.
	// HostFrame says the procedure reaches a cell of that frame, which the code
	// generator reaches from a register loaded from HostFP.
	HostFP    *Param
	HostFrame bool
}

// Param is a dummy argument. Its value isn't the routine's: the
// argument list's longword Index (at 4*Index(AP)) holds the address of
// the caller's variable, array, or copy. In a routine with entry points,
// where that longword's place depends on the entry point, Through is the
// cell each entry point copies it to, and Index means nothing.
type Param struct {
	Name    string
	Index   int
	T       Type
	Sym     *sema.Symbol
	Through *Cell
}

// Entry is one of a routine's entry points: where a call by its name comes
// in. What it does is copy its argument list's addresses into the routine's
// cells (Args), say which entry point it is if the routine asks (Number), and
// go to First.
type Entry struct {
	Name string

	// Number is the entry point's place in Routine.Entries, from 1.
	Number int

	// Args are its argument list's longwords, a function's hidden argument
	// first if it has one.
	Args []EntryArg

	// First is the block its code starts at, and Source its ENTRY statement;
	// nil for the header's entry point, which comes before the first block.
	First  *Block
	Source ast.Stmt
}

// EntryArg is one longword of an entry point's argument list: longword Index
// (at 4*Index(AP)) holds Param's address.
type EntryArg struct {
	Index int
	Param *Param
}

// CellKind is what a cell holds.
type CellKind int

// The kinds of cell.
const (
	VariableCell   CellKind = iota // a scalar variable
	ArrayCell                      // an array
	ResultCell                     // a function's value: the function's own name
	CountCell                      // a DO loop's iteration count
	LimitCell                      // a DO loop's terminal value, where an optimizer dropped its count
	StepCell                       // a DO loop's step, when it isn't a constant
	TempCell                       // a temporary, for one statement's use
	DescriptorCell                 // a descriptor whose addresses are set at run time
	TextCell                       // a CHARACTER temporary, for one statement's use: a concatenation's value
	ArgCell                        // the address of a dummy argument, in a routine with ENTRY statements
	SelectorCell                   // which entry point the routine was called by
	FormatCell                     // where FTNRTL keeps a FORMAT statement's parsed form
	KeyListCell                    // what an OPEN's KEY= tells FTNRTL, filled in by the statement (lowerfile.go)
	NamelistCell                   // a NAMELIST group's block, filled in by the statement, for a group with a frame variable (lowerio.go)
	IndexCell                      // an array statement's loop index, for one statement's use (lowerarray.go)
	ArrayTempCell                  // an array temporary, for one statement's use (lowerarray.go)
	LengthCell                     // a dummy argument's CHARACTER length that isn't constant, set at each entry point (lowerlength.go)
)

// Cell is a place in the routine's static storage, or, if Frame is set, in the
// frame area its entry points reserve.
type Cell struct {
	// Name is the cell's name in the routine: a variable's FORTRAN
	// name, or the compiler's own ($C1, $T2, $D3). The code generator
	// makes it a MACRO symbol by putting the routine's name and a
	// period before it.
	Name string

	Kind CellKind

	// T is the type of the cell's value, or of each element of an
	// array; Long for a descriptor.
	T Type

	// Size is the cell's size in bytes, and Offset its place in $LOCAL,
	// or in its common block.
	Size, Offset int

	// Common is the common block the cell is in; nil for a cell in $LOCAL.
	Common *sema.CommonBlock

	// Frame says the cell is an AUTOMATIC variable: its Offset is its place in
	// the frame area, Routine.FrameSize bytes below FP, so its address is known
	// only when the routine runs.
	Frame bool

	// Sym is the variable, array, or function result the cell holds;
	// nil for the compiler's cells.
	Sym *sema.Symbol

	// Loop names a count's or step's DO loop: "DO 10" for the loop
	// ending at label 10, "DO (line 12)" for one END DO ends; and a
	// NamelistCell's group.
	Loop string

	// Dummy names an ArgCell's dummy argument, or the adjustable array a
	// descriptor cell ($B1) holds the bounds of.
	Dummy string

	// Desc is a descriptor cell's contents: what it describes, with
	// Target nil, since the address it holds is stored there when the
	// descriptor is used (see Descriptor).
	Desc *Descriptor

	// Register, an optimizer's, says the cell is a register and not memory: its
	// number, from 6 to 11 (and the ones after it, for a value wider than a
	// longword), or 0 for a cell in memory. Such a cell's Offset means nothing.
	Register int

	// Holds, in a cell an optimizer made for a register, says what it holds, for the
	// storage map: "I, during a loop", "A's address".
	Holds string

	// Points, in a cell an optimizer made to hold an address, is the place the address
	// is in, whichever part of that place it reaches.
	Points *Mem

	// Of, in a temporary an optimizer made for one of a variable's separate
	// lives (opt's webs.go), is the variable's name, for the storage map. Unlike
	// a cell with Holds, such a cell has storage of its own unless it is given
	// a register.
	Of string

	// From, in a cell an optimizer made for a call expanded in line (opt's
	// inline.go), is the routine whose cell it is a copy of, for the storage
	// map: "M.SQ". Of is then the name of the variable it was there, if it was
	// one.
	From string

	// Reached says an internal procedure of the routine reaches the cell, by host
	// association: any call may read or change it (lowerinternal.go).
	Reached bool

	// At, Base, and Arg, lowering's own, make a located cell: one with no
	// storage of its own, the descriptor of an array pointer component in its
	// record (lowerpointer.go's componentCell), or of an array pointer dummy
	// argument in its caller (dummyPointerCell). Its storage is at At, a place
	// with neither a computed address nor an index, at the address the cell
	// Base holds, or at the address the argument list holds for the dummy Arg.
	// No routine leaves lowering with a place naming such a cell: each is made
	// to name where it is (locate.go).
	At   *Mem
	Base *Cell
	Arg  *Param

	// Pointee, in a located cell at Base, is the Mem.Pointee of the record it
	// is in, which the places resolved to it take (locate.go): a descriptor in a
	// record reached through a pointer is in that pointer's target.
	Pointee *sema.Type
}

// Located reports whether the cell is a located cell (At, Base, Arg).
func (c *Cell) Located() bool {
	return c.At != nil || c.Base != nil || c.Arg != nil
}

// DatumKind is what a datum is.
type DatumKind int

// The kinds of datum.
const (
	ConstantDatum   DatumKind = iota // a numeric constant, passed by reference
	TextDatum                        // a character constant's text
	DescriptorDatum                  // a descriptor
	ControlDatum                     // an I/O statement's control block
	FormatDatum                      // a FORMAT statement's block
	NamelistDatum                    // a NAMELIST group's block
	ArrayDatum                       // a numeric array constant's elements (lowerctor.go)
)

// Datum is one item of the routine's read-only data. Two uses of the
// same constant, text, descriptor, or control block share one datum.
type Datum struct {
	// Name is the datum's name in the routine ($K1, $D2, $IO1), made a
	// MACRO symbol as a cell's name is.
	Name string

	Kind DatumKind

	// Value is a constant's.
	Value *Const

	// Text is a text's characters.
	Text string

	// Desc is a descriptor's contents.
	Desc *Descriptor

	// Control is a control block's contents.
	Control *Control

	// Format is a FORMAT statement's block.
	Format *FormatBlock

	// Namelist is a NAMELIST group's block.
	Namelist *NamelistBlock

	// Values are an array constant's elements, in array element order.
	Values []*Const
}

// DType is a descriptor's data type code (the OpenVMS Calling Standard's
// atomic data types, DSC$K_DTYPE_x): it tells a routine given the
// descriptor, such as FTNRTL's FTN$IO_ITEM, what kind of value it
// describes.
type DType int

// The data types in use.
const (
	DTypeBU  DType = 2  // a byte logical (unsigned): BYTE, LOGICAL*1
	DTypeZ   DType = 0  // unspecified: a record's bytes
	DTypeWU  DType = 3  // a word logical (unsigned): LOGICAL*2
	DTypeLU  DType = 4  // a longword logical (unsigned): LOGICAL*4
	DTypeB   DType = 6  // a byte integer: INTEGER*1, Fortran 90's INTEGER(1)
	DTypeW   DType = 7  // a word integer: INTEGER*2
	DTypeL   DType = 8  // a longword integer: INTEGER*4
	DTypeF   DType = 10 // F_floating: REAL*4
	DTypeD   DType = 11 // D_floating: REAL*8
	DTypeFC  DType = 12 // F_floating complex: COMPLEX*8
	DTypeDC  DType = 13 // D_floating complex: COMPLEX*16
	DTypeT   DType = 14 // text: a character string
	DTypeZEM DType = 23 // a procedure's entry mask
	DTypeG   DType = 27 // G_floating: REAL*8 under /G_FLOATING
	DTypeH   DType = 28 // H_floating: REAL*16
	DTypeGC  DType = 29 // G_floating complex: COMPLEX*16 under /G_FLOATING
	DTypeHC  DType = 30 // H_floating complex: COMPLEX*32, Fortran 90's COMPLEX(16)
)

// String is the code's name after DSC$K_DTYPE_: BU, WU, LU, B, W, L, F, D,
// FC, DC, G, H, GC, HC, T, ZEM.
func (d DType) String() string {
	switch d {
	case DTypeBU:
		return "BU"
	case DTypeWU:
		return "WU"
	case DTypeLU:
		return "LU"
	case DTypeB:
		return "B"
	case DTypeW:
		return "W"
	case DTypeL:
		return "L"
	case DTypeF:
		return "F"
	case DTypeD:
		return "D"
	case DTypeG:
		return "G"
	case DTypeH:
		return "H"
	case DTypeFC:
		return "FC"
	case DTypeDC:
		return "DC"
	case DTypeGC:
		return "GC"
	case DTypeHC:
		return "HC"
	case DTypeT:
		return "T"
	case DTypeZEM:
		return "ZEM"
	case DTypeZ:
		return "Z"
	}

	return "?"
}

// Class is a descriptor's class code (DSC$K_CLASS_x): how the rest of
// the descriptor is laid out.
type Class int

// The classes the subset uses.
const (
	ClassS Class = 1 // a scalar or a fixed-length string
	ClassD Class = 2 // a dynamic string, whose text LIB$SGET1_DD allocates
	ClassA Class = 4 // an array

	// ClassNCA is a noncontiguous array (the OpenVMS Calling Standard's 5.7):
	// class A's layout to the byte, but with a stride in bytes in each
	// dimension's longword where class A has a multiplier in elements, so that
	// an element is at A0 + S1*s1 + ... + Sn*sn. An allocatable array is one
	// (docs/planning/PHASE-104 - Fortran 90 dynamic arrays.md, findings 1 and 2).
	ClassNCA Class = 10

	// ClassZ is no class: in a NAMELIST group's block, the descriptor of an
	// object of a derived type, which holds only how many entities after it
	// make up the object, in its length (FTNRTL's mar/ftn_namelist.mar).
	ClassZ Class = 0
)

// String is the class's name after DSC$K_CLASS_: S, D, A, NCA.
func (c Class) String() string {
	switch c {
	case ClassS:
		return "S"
	case ClassD:
		return "D"
	case ClassA:
		return "A"
	case ClassNCA:
		return "NCA"
	case ClassZ:
		return "Z"
	}

	return "?"
}

// Descriptor is a VMS descriptor (the OpenVMS Calling Standard, chapter
// 7): how a routine is told where a value is and what it is. Every
// descriptor starts with the same two longwords, a word of length, a
// byte of data type, a byte of class, then the value's address
// (DSC$A_POINTER, at PointerOffset). An array's (class A) goes on with
// its scale, digits, flags, dimension count, and size in bytes, then
// A0 (at A0Offset), the address its element with every subscript zero
// would have, then a multiplier and a pair of bounds per dimension.
//
// The code generator lays the descriptor out. Lowering needs only the
// two address fields' places, to store addresses into a descriptor in
// a cell when they aren't known until the routine runs (a dummy
// argument's, an array element's with a subscript that isn't constant).
type Descriptor struct {
	DType DType
	Class Class

	// Length is the value's size in bytes, or an array element's.
	Length int

	// Target is what the descriptor describes, when that has an address
	// the linker knows; nil in a descriptor cell. Routine is the same for a
	// descriptor of a routine.
	Target  *Mem
	Routine string

	// Dims are an array's bounds.
	Dims []Bound

	// Strides are a class NCA descriptor's strides in bytes, one per
	// dimension, when the compiler knows them: a NAMELIST entity's elements
	// across an array of a derived type (lowerio.go's namelistDescriptor). nil
	// for an allocatable array's or an assumed-shape dummy's, which the program
	// fills in.
	Strides []int

	// Shape is a NAMELIST header's (class Z) shape, the class NCA descriptor of
	// its object's elements with no address, whose rank, bounds, and strides
	// FTNRTL reads; nil for a scalar object's header.
	Shape *Mem
}

// NCAFirst is how far a class NCA descriptor's first element is from where
// A0 points, the element with every subscript zero, in bytes: the sum of each
// dimension's lower bound times its stride.
func (d *Descriptor) NCAFirst() int {
	first := 0

	for i, b := range d.Dims {
		first += b.Lower * d.Strides[i]
	}

	return first
}

// The places, in a descriptor, of the fields lowering stores or reads: the
// length (a word, DSC$W_LENGTH, at the descriptor's start), the class byte,
// the address, and in an array's, its rank, size, and A0.
const (
	ClassOffset   = 3  // DSC$B_CLASS
	DimctOffset   = 11 // DSC$B_DIMCT, in an array's descriptor
	PointerOffset = 4  // DSC$A_POINTER
	ArsizeOffset  = 12 // DSC$L_ARSIZE, in a class A descriptor
	A0Offset      = 16 // DSC$A_A0, in a class A descriptor
)

// Clone is a copy of d, its dimensions its own.
func (d *Descriptor) Clone() *Descriptor {
	c := *d
	c.Dims = append([]Bound(nil), d.Dims...)

	return &c
}

// Bound is one dimension of an array: its lower and upper bounds.
type Bound struct {
	Lower, Upper int

	// Set is true for a dimension whose extent isn't known when compiling,
	// an adjustable or assumed-size array's in a descriptor the entry points
	// fill in; Lower or Upper is then 0 if it isn't known either.
	Set bool
}

// Elements is how many elements an array descriptor's array has.
func (d *Descriptor) Elements() int {
	n := 1

	for _, b := range d.Dims {
		if b.Set {
			return 0
		}

		n *= b.Upper - b.Lower + 1
	}

	return n
}

// MultiplierOffset is the place of dimension i's multiplier, from 0, in a class
// A descriptor: the longwords after its first five (DSC$L_Mi).
func (d *Descriptor) MultiplierOffset(i int) int {
	return 20 + 4*i
}

// StrideOffset is the place of dimension i's stride, from 0, in a class NCA
// descriptor: where class A has its multiplier (DSC$L_Si).
func (d *Descriptor) StrideOffset(i int) int {
	return d.MultiplierOffset(i)
}

// LowerOffset is the place of dimension i's lower bound in a class A descriptor,
// after the multipliers (DSC$L_Li). Its upper bound (DSC$L_Ui) is the next
// longword.
func (d *Descriptor) LowerOffset(i int) int {
	return 20 + 4*len(d.Dims) + 8*i
}

// ArrayFlags are a class A descriptor's flags (DSC$B_AFLAGS): its array is stored
// by columns (DSC$V_FL_COLUMN, bit 5), and it has its multipliers
// (DSC$V_FL_COEFF, bit 6) and bounds (DSC$V_FL_BOUNDS, bit 7).
const ArrayFlags = 1<<5 | 1<<6 | 1<<7

// Fixed is each longword of the descriptor that the compiler knows, by its
// offset: the length, type, and class; for class D a pointer of 0, the string
// LIB$SGET1_DD hasn't made yet; for class A the flags and dimension count, the
// size, and the multipliers and bounds, a Set dimension's as 0. It leaves out the
// addresses (the pointer and A0), which are stored at run time. A descriptor cell
// in the frame starts as whatever the stack held, so these are stored first each
// time it is used (lowerer.descriptorCell); one in $LOCAL has them as its initial
// values, as the code generator writes the descriptor.
func (d *Descriptor) Fixed() []FixedLong {
	first := uint32(uint16(d.Length)) | uint32(d.DType)<<16 | uint32(d.Class)<<24
	fixed := []FixedLong{{0, first}}

	switch d.Class {
	case ClassD:
		fixed = append(fixed, FixedLong{PointerOffset, 0})

	case ClassNCA:
		if d.Strides != nil {
			// Everything but the addresses: no flags, the rank, the size, and
			// each dimension's stride and bounds.
			fixed = append(fixed,
				FixedLong{8, uint32(len(d.Dims)) << 24},
				FixedLong{ArsizeOffset, uint32(d.Elements() * d.Length)})

			for i, b := range d.Dims {
				fixed = append(fixed,
					FixedLong{d.StrideOffset(i), uint32(int32(d.Strides[i]))},
					FixedLong{d.LowerOffset(i), uint32(int32(b.Lower))},
					FixedLong{d.LowerOffset(i) + 4, uint32(int32(b.Upper))})
			}

			break
		}

		// What ALLOCATE hasn't filled in yet: no flags (the Calling Standard
		// gives class NCA none of class A's), the rank, and a POINTER of 0, which
		// is what says an allocatable array isn't allocated.
		fixed = append(fixed,
			FixedLong{PointerOffset, 0},
			FixedLong{8, uint32(len(d.Dims)) << 24})

	case ClassA:
		fixed = append(fixed,
			FixedLong{8, uint32(ArrayFlags)<<16 | uint32(len(d.Dims))<<24},
			FixedLong{ArsizeOffset, uint32(d.Elements() * d.Length)})

		for i, b := range d.Dims {
			extent, lower, upper := b.Upper-b.Lower+1, b.Lower, b.Upper
			if b.Set {
				extent = 0
			}

			fixed = append(fixed,
				FixedLong{d.MultiplierOffset(i), uint32(int32(extent))},
				FixedLong{d.LowerOffset(i), uint32(int32(lower))},
				FixedLong{d.LowerOffset(i) + 4, uint32(int32(upper))})
		}
	}

	return fixed
}

// FixedLong is one longword of a descriptor that the compiler knows: its offset
// in the descriptor and its value.
type FixedLong struct {
	Offset int
	Value  uint32
}

// Size is the descriptor's own size in bytes: two longwords for class S;
// for class A five longwords, then a multiplier and two bounds for each
// dimension.
func (d *Descriptor) Size() int {
	if d.Class == ClassA || d.Class == ClassNCA {
		return 20 + 12*len(d.Dims)
	}

	return 8
}

// Control is an I/O statement's control block (Decision 12 of
// docs/planning/PHASE-74 - FORTRAN plan.md), which the statement's begin call is
// given first. Its layout is FTNRTL's (internal/ftnrtl's
// mar/ftn_statement.mar describes it); here it says which of the
// statement's optional parts it has, as ControlErr and the other flags.
// What changes from one execution to the next (the unit, the format) are
// the begin call's other arguments.
type Control struct {
	Flags int
}

// The control block's flags.
const (
	ControlErr       = 1 << 0 // ERR= is given
	ControlEnd       = 1 << 1 // END= is given
	ControlIOStat    = 1 << 2 // IOSTAT= is given
	ControlRunFormat = 1 << 3 // the format argument is a run-time format's descriptor

	// ControlF90 is set for every data transfer statement of a unit compiled
	// /F90: where Fortran 90 and VMS's FORRTL read the same text differently
	// when the program runs (B, EN, ES, r/, and quotation marks in a run-time
	// format; G of an INTEGER, LOGICAL, or CHARACTER item), FTNRTL reads it as
	// Fortran 90 does. Without it nothing changes (docs/planning/PHASE-109 -
	// Fortran 90 IO.md, finding 1).
	ControlF90 = 1 << 4

	// Fortran 90's nonadvancing I/O (docs/planning/PHASE-109 - Fortran 90
	// IO.md, findings 2 and 3). ControlNonadvancing is ADVANCE='NO': the
	// statement leaves its record open in the unit for the next one.
	// ControlEOR is EOR= given: an end of record is returned as -2 rather than
	// signaled (as it is with IOSTAT= too). ControlBadAdvance is the begin call
	// of a statement whose ADVANCE= value, known only when the program ran,
	// was neither YES nor NO: the statement fails with FOR$_BADADVANCE.
	ControlNonadvancing = 1 << 5
	ControlEOR          = 1 << 6
	ControlBadAdvance   = 1 << 7
)

// FormatBlock is a FORMAT statement's block in the routine's read-only
// data: where FTNRTL finds the specification's text, and Cache, a cell in
// $LOCAL where it keeps the parsed form after the first use (Decision 4 of
// docs/planning/PHASE-80 - FORTRAN formatted IO.md). An I/O statement passes the
// block's address; ASSIGN of the FORMAT's label stores it.
type FormatBlock struct {
	Label int
	Text  *Datum
	Cache *Cell

	// VFE is the routine that evaluates its variable format expressions,
	// or nil if it has none.
	VFE *VFERoutine
}

// VFERoutine is the routine FTNRTL calls for a FORMAT statement's variable
// format expressions (Decision 5 of docs/planning/PHASE-80 - FORTRAN formatted IO.md):
// F(n, ap, fp) returns the nth expression's value in R0, ap and fp being the AP and
// FP of the routine doing the I/O. Its code is one block (or more) per expression, each
// ending in a Return, among the routine's blocks, and shares the routine's
// cells and registers; it is written after the routine's entry points.
type VFERoutine struct {
	Name  string
	Label int
	Cases []*Block
}

// NamelistBlock is a NAMELIST group's block in the routine's read-only
// data, the layout VMS's FORTRAN run-time library takes (docs/planning/PHASE-80,
// "The namelist block"): the group's name, a count, and each entity's name
// and descriptor. Names are counted strings (.ASCIC).
type NamelistBlock struct {
	Group    string
	Name     *Datum
	Entities []NamelistEntity
}

// NamelistEntity is one variable or array of a group: its name, a counted
// string, and its descriptor.
type NamelistEntity struct {
	Name *Datum
	Desc *Datum
}

// Block is a basic block: statements run one after another, then a
// terminator that says where control goes next. Nothing jumps into the
// middle of a block, and nothing leaves it but its terminator, which is
// what lets a later pass reason about a block as a unit.
type Block struct {
	// Name is the block's name in the dump: B1, B2, ..., in layout
	// order.
	Name string

	// Label is the FORTRAN statement label at the block's start, or 0.
	Label int

	// Note says what the block is, when that isn't plain: "DO 10's
	// body", "ENTRY SINH".
	Note string

	// Rotated says an optimizer moved the block to the bottom of its loop, so that its
	// code comes after the source line it's from, which a comment says.
	Rotated bool

	// Inline, an optimizer's, says the block is another routine's code, copied
	// here where the routine was called (opt's inline.go); nil for the
	// routine's own code.
	Inline *Inline

	Stmts []Stmt
	End   Terminator
}

// Inline is one call expanded in line: a stretch of blocks that are the code
// of the routine called, written where the call was, with no call. The code
// generator marks where each stretch begins and ends, so that a traceback
// still shows the row the call would have had (internal/dbgtable's
// InlineBegin).
type Inline struct {
	// Routine is the global name of the routine whose code it is, as its own
	// .ENTRY names it (an internal procedure has none, and is named for the
	// routine it is in).
	Routine string

	// Call is the statement the call was in: the line the routine was called
	// from.
	Call ast.Stmt

	// Parent is the expansion this one is inside, when the routine called
	// had itself been expanded into another; nil for one made in the
	// routine's own code.
	Parent *Inline
}

// CountedLoop is a DO loop or implied-DO list with a Long variable and a constant step,
// what lowering wrote for it (countedLoop), for an optimizer to find those statements
// again without having to recognize them.
type CountedLoop struct {
	// Var is the variable, Limit the terminal value's expression, and Step the step.
	Var   *Mem
	Limit Expr
	Step  int32

	// Count is the iteration count's place.
	Count *Mem

	// Set stores the count before the loop, Advance adds the step to the variable, and
	// Less takes one from the count.
	Set, Advance, Less *Assign

	// Test is the branch past a loop of no trips, nil if the count is a constant. Close
	// is the branch at the loop's end, to Body or past it.
	Test, Close *Branch
	Body        *Block
}

// Stmt is a statement in a block: an Assign, a CharMove, a Call, a StackAllocate,
// a StackRelease, or a StackMark.
type Stmt interface {
	// Source is the FORTRAN statement the IR statement came from, which
	// says which source lines the code generator writes before its
	// instructions.
	Source() ast.Stmt
	stmtNode()
}

// Terminator ends a block: a Jump, a Branch, a Switch, a Sign, an
// IndirectJump, a Return, or a NoReturn.
type Terminator interface {
	Source() ast.Stmt
	terminator()
}

// origin is the FORTRAN statement an IR statement came from.
type origin struct {
	from ast.Stmt
}

// Source is the FORTRAN statement the IR statement came from.
func (o origin) Source() ast.Stmt { return o.from }

// The statements.
type (
	// Assign is Dst = Src. Src has Dst's type.
	//
	// InPlace says Src is an operation on Dst's own value and the code generator
	// is to find the place once: ADDF2 R0,C-244[R1], not one index for the operand
	// and another for the result (InPlaceOperand). An optimizer sets it.
	//
	// Moved, also an optimizer's, is the statement a value was taken from when it
	// was moved out of a loop, whose line the MACRO file's comment names; Source is
	// then where the code now is.
	//
	// Steps, lowering's, says the statement steps a DO loop's variable, a
	// Long, by a constant: I = I + 1. An optimizer that follows the ranges of
	// values (opt's ranges.go) takes that sum not to overflow, the
	// language's rule for a DO variable, where any other sum may wrap.
	Assign struct {
		origin
		Dst     *Mem
		Src     Expr
		InPlace bool
		Moved   ast.Stmt
		Steps   bool
	}

	// CharMove is Dst = Src for CHARACTER values (section 3.3 of the
	// language manual): Src's characters, cut to Dst's length, or filled
	// after with blanks to it. It is MOVC3 or MOVC5, which leave R0 to R5
	// changed (Decision 2 of docs/planning/PHASE-78 - FORTRAN expressions and
	// types.md): every operand is computed before the instruction runs, so
	// none is held across it. A Dst that overlaps Src is right, as the
	// instructions move characters as though Src were read first.
	//
	// Whole, lowering's, says the statement assigns one whole record to
	// another of its type (section 3.4): by the language's rule the two are
	// the same record or share no storage, unless an EQUIVALENCE or a union
	// lays one over part of the other. Pieces, an optimizer's, asks the code
	// generator to move the bytes a quadword at a time, lowest address first
	// (MOVQ, then MOVL, MOVW, and MOVB for what is left), which is right only
	// where the two places are the same place or share nothing, and where
	// both lengths are the same constant, no more than MaxPieces.
	CharMove struct {
		origin
		Dst, Src Text
		Whole    bool
		Pieces   bool
	}

	// Call is a call of an external routine, by CALLS: the arguments
	// pushed last to first, then their count in longwords. A function's
	// value goes to Result, from R0 up by its type's width (R0:R3 for an
	// Octa, an OTS$..._R3 routine's); nil for a subroutine.
	//
	// A dummy procedure has no name to call: Routine is "" and Through is
	// the place the routine is, as CALLS's operand reaches it (@F(AP), its
	// entry mask being what the argument list's longword points at).
	//
	// Local says Routine is an internal procedure of this module, called at its
	// local label (Routine.Local), not by a global name.
	//
	// Hidden says the function's value goes through a hidden first argument:
	// Args[0] is the address of the place the function builds a record's or a
	// COMPLEX*16's value in (not a CHARACTER or an array function's, whose
	// first argument is a descriptor or an array). The function only stores
	// there; an optimizer may make it the place the value is assigned to.
	Call struct {
		origin
		Routine string
		Local   bool
		Through *Mem
		Args    []Arg
		Result  *Mem
		Hidden  bool
	}
)

// MaxPieces is the longest block move the code generator makes in pieces
// (CharMove.Pieces): sixteen quadwords. Past that the instructions cost more
// than the memory references they save (docs/planning/PHASE-206 - FORTRAN
// performance.md, Decision 4).
const MaxPieces = 128

// The statements that move SP, making and giving back storage on the stack whose
// size is known only when the program runs (docs/planning/PHASE-104 - Fortran 90
// dynamic arrays.md, finding 6). Every entry point has made its fixed frame area
// before them, so a frame cell, reached from FP, is never in the way; CALLS and
// RET don't care where SP is, and RET puts SP back where the caller left it.
type (
	// StackAllocate takes Size bytes (a Long, rounded up to a longword) from
	// the stack, by moving SP down, and stores their address, the new SP, at
	// Dst: SUBL2 size,SP, BICL2 #3,SP, MOVL SP,dst. Size must not be negative.
	// An optimizer moves no StackAllocate, and assumes nothing of the storage.
	StackAllocate struct {
		origin
		Size Expr
		Dst  *Mem
	}

	// StackRelease gives back what the StackAllocates since SP was To's value
	// took: MOVL to,SP. Nothing in that storage may be read after it.
	StackRelease struct {
		origin
		To Expr
	}

	// StackMark stores SP's value at Dst, MOVL SP,dst: where a statement
	// whose temporaries StackAllocate makes starts, which its StackRelease
	// puts SP back to at its end.
	StackMark struct {
		origin
		Dst *Mem
	}
)

func (*Assign) stmtNode()        {}
func (*CharMove) stmtNode()      {}
func (*Call) stmtNode()          {}
func (*StackAllocate) stmtNode() {}
func (*StackRelease) stmtNode()  {}
func (*StackMark) stmtNode()     {}

// The terminators.
type (
	// Jump goes to To.
	Jump struct {
		origin
		To *Block
	}

	// Branch goes to True if Cond's bit 0 is set, and to False if it is
	// clear: a comparison's value, or a LOGICAL's (appendix C.4 of the
	// language manual: only bit 0 of a LOGICAL counts).
	Branch struct {
		origin
		Cond        Expr
		True, False *Block
	}

	// Switch goes to Targets[Index-Base] when Index, a Long, is from Base
	// to Base plus one less than the number of targets, and to Else
	// otherwise, which is CASEL: the computed GO TO (section 5.6.2 of the
	// language manual) with Base 1, and Fortran 90's SELECT CASE with the
	// lowest value its table holds (lowerselect.go).
	Switch struct {
		origin
		Index   Expr
		Base    int32
		Targets []*Block
		Else    *Block
	}

	// Sign goes to Neg, Zero, or Pos as Value, an integer or floating
	// value, is negative, zero, or positive: the arithmetic IF (section
	// 5.7.1), a TST and its branches. Two or three of the targets may be
	// the same block.
	Sign struct {
		origin
		Value          Expr
		Neg, Zero, Pos *Block
	}

	// IndirectJump goes to the address the Long at Through holds, which
	// an ASSIGN put there (a LabelAddr): the assigned GO TO (section
	// 5.6.3), JMP @Through. Targets are the blocks its list names, or with
	// no list every label the unit ASSIGNs. The list doesn't bind the jump
	// (section 5.6.3: it "does not affect statement execution"), so any
	// label the unit ASSIGNs is also a place it may go: opt's Graph adds them.
	IndirectJump struct {
		origin
		Through *Mem
		Targets []*Block
	}

	// Return returns from the routine, with Value in R0 (nil for most
	// subroutines): SS$_NORMAL from a main program, a function's value
	// from a function, the alternate return's number from a subroutine
	// that has them.
	//
	// VFE marks the return of a variable format expression's value.
	Return struct {
		origin
		Value Expr
		VFE   bool
	}

	// NoReturn ends a block that never goes on, as after a call of
	// FTN$STOP, which ends the image.
	NoReturn struct {
		origin
	}
)

// NewJump is a Jump to to that came from the statement from: what an optimizer
// makes of a branch whose way it has worked out.
func NewJump(from ast.Stmt, to *Block) *Jump {
	return &Jump{origin{from}, to}
}

// NewAssign is Dst = Src that came from the statement from: a value an optimizer
// computes ahead of the statement that wants it.
func NewAssign(from ast.Stmt, dst *Mem, src Expr) *Assign {
	return &Assign{origin: origin{from}, Dst: dst, Src: src}
}

// InPlaceOperand is the operand of a's value other than Dst's own, if the value is
// an operation the VAX has a two-operand form of that changes Dst where it is: Dst
// + Y or Y + Dst, and so on, but only Dst - Y and Dst / Y, since SUBL2 and DIVL2 can
// do no other. A .AND. is BIC of its second operand's complement from its first. It
// is nil if the value is none of these.
func InPlaceOperand(a *Assign) Expr {
	op, ok := a.Src.(*Op)
	if !ok || op.T != a.Dst.T || op.Y == nil {
		return nil
	}

	switch op.Op {
	case Add, Mul, Or, Xor:
		if isLoadOf(op.Y, a.Dst) && !isLoadOf(op.X, a.Dst) {
			return op.X
		}
	case Sub, Div, And:
	default:
		return nil
	}

	if isLoadOf(op.X, a.Dst) {
		return op.Y
	}

	return nil
}

// isLoadOf reports whether e reads the place m, as the dump would write it.
func isLoadOf(e Expr, m *Mem) bool {
	l, ok := e.(*Load)

	return ok && l.Mem.T == m.T && MemText(l.Mem) == MemText(m)
}

func (*Jump) terminator()         {}
func (*Branch) terminator()       {}
func (*Switch) terminator()       {}
func (*Sign) terminator()         {}
func (*IndirectJump) terminator() {}
func (*Return) terminator()       {}
func (*NoReturn) terminator()     {}

// Arg is an actual argument: by reference (Ref, whose address is
// passed) or by value (Value, as a null argument's 0 is, or each part of
// a complex value an OTS$ routine is given): a value of any type takes as
// many longwords of the argument list as its width, in the order memory
// holds them. A descriptor is passed by reference to the descriptor. A
// routine passed (an intrinsic function's name given as an argument) is
// Routine, whose address is passed: the address of its entry mask, where a
// CALLS of it begins.
type Arg struct {
	Ref     *Mem
	Value   Expr
	Routine string
}

// Mem is a place in memory: a base, which is a cell, a datum, the
// variable a dummy argument's address points at, or the address Ptr's value
// is; a constant byte offset from it; and an optional index, a Long
// expression multiplied by the type's size. That is the VAX's indexed
// addressing mode, base[Rx]: TABLE(I), with TABLE(1:10), is TABLE-4[I], the
// element at TABLE's address less 4 plus 4 times I.
//
// Ptr is a place reached through an address computed at run time: a
// CHARACTER dummy argument's text, whose address is in the descriptor its
// argument points at (the descriptor's DSC$A_POINTER), or a dynamic
// string's.
type Mem struct {
	Cell  *Cell
	Datum *Datum
	Param *Param
	Ptr   Expr

	Offset int
	Index  Expr

	// T is the type of the value there.
	T Type

	// Volatile says the place is part of a variable a VOLATILE statement names:
	// no reference to it may be optimized away or kept in a register,
	// since something outside the program's view (an AST routine, another
	// process sharing the memory) may read or change it at any moment.
	// The optimizer (package opt) asks.
	Volatile bool

	// Pointee, for a place reached through a Fortran 90 pointer, is the type of
	// what the pointer points at (docs/planning/PHASE-107 - Fortran 90
	// pointers.md, finding 11): a pointer's own type, or for a component of a
	// record reached through one, the record's. The optimizer's aliasing rule
	// needs nothing else: such a place may be only a TARGET's, another pointer's
	// target, or something in COMMON, of a type that may meet it
	// (sema.PointersMayMeet), whatever form the address takes after an
	// optimizer's pass has rewritten it. nil for every other place.
	Pointee *sema.Type

	// Deferred, an optimizer's, asks that a place with a Ptr and an Index be reached
	// through the address where it is, @S.$B1+16[R1], with Offset part of the index,
	// where the code generator can: not one move of the address to a register, and
	// (R0)[R1].
	Deferred bool
}

// Linked reports whether the linker knows the place's address, so that read-only
// data can hold it: not through an argument or a computed address, with no index,
// and not in the frame.
func (m *Mem) Linked() bool {
	return m.Param == nil && m.Ptr == nil && m.Index == nil && (m.Cell == nil || !m.Cell.Frame && !m.Cell.Located())
}

// Text is a CHARACTER value's place: Mem, a Byte place whose offset and
// index count bytes (the VAX's indexed mode multiplies an index by the
// operand's size, a byte's 1, so an element of a CHARACTER*8 array has its
// subscript times 8 as its index), and Len, its length in characters, a
// Long expression, constant where the compiler knows it.
type Text struct {
	Mem *Mem
	Len Expr
}

// Expr is an expression: a tree whose leaves are constants, loads,
// and addresses.
type Expr interface {
	Type() Type
	exprNode()
}

// Operator is an operation in an Op or a Cmp.
type Operator int

// The operators. Neg, Not, Cvt, Zext, Round, and Low have one operand; the
// comparisons are Cmp's.
const (
	Add Operator = iota
	Sub
	Mul
	Div
	Neg
	And // bit by bit, as .AND. is on LOGICALs stored as -1 and 0
	Or
	Xor
	Not
	Cvt // conversion to the Op's type: CVTLF, CVTFD, CVTDF (which rounds), or CVTFL (which truncates)
	Eq
	Ne
	Lt
	Le
	Gt
	Ge
	Zext  // conversion of an unsigned integer to a longer one: MOVZWL
	Round // a floating value rounded to the nearest Long, halves away from zero: CVTRFL
	Ash   // X shifted left Y places (right -Y), Longs, the sign copied in from the left: ASHL
	Low   // an integer's low bits, as a shorter type, with no check that it fits: MOVW of a Long
	LtU   // the comparisons of integers as unsigned, by BLSSU and so on: a character's order
	LeU
	GtU
	GeU
	Rot // X rotated left Y places, Longs: ROTL, which never overflows
)

// String is the operator's name in the dump.
func (o Operator) String() string {
	return [...]string{"add", "sub", "mul", "div", "neg", "and", "or", "xor", "not", "cvt",
		"eq", "ne", "lt", "le", "gt", "ge", "zext", "round", "ash", "low",
		"ltu", "leu", "gtu", "geu", "rot"}[o]
}

// The expressions.
type (
	// Const is a constant: Bits is its value as memory holds it, read
	// as a little-endian number (a Long's two's complement, an F_floating
	// longword's bits, 1.0 being ^X00004080, a D_floating quadword's), and
	// High the bytes of an H_floating value past its first eight. A
	// complex constant is a Quad, an Octa, or a Hexa, its real part first,
	// and Part is its parts' type (Float, Double, GFloat, or HFloat); a
	// Hexa's imaginary part is ImBits and ImHigh, as Bits and High hold its
	// real part. Raw is set for a
	// floating or complex constant whose bits needn't be a number (an octal,
	// hexadecimal, or Hollerith constant given the type): it may only be moved,
	// and only as an integer of its width, since a floating move faults on a
	// reserved operand.
	Const struct {
		T              Type
		Bits, High     uint64
		ImBits, ImHigh uint64
		Part           Type
		Raw            bool
	}

	// Load is the value at Mem.
	Load struct {
		Mem *Mem
	}

	// Addr is Mem's address, a Long.
	Addr struct {
		Mem *Mem
	}

	// LabelAddr is the address of Block's first instruction, a Long: what
	// ASSIGN stores for an assigned GO TO to jump to (section 3.5).
	LabelAddr struct {
		Block *Block
	}

	// RoutineAddr is the address of the routine Name, a Long: %LOC of a
	// procedure.
	RoutineAddr struct {
		Name string
	}

	// CallValue is what a Call just left in R0 (and R1, for a value of two
	// registers), which nothing has changed since: a subroutine's alternate
	// return number (section 5.9), in the Switch that follows the Call, or a
	// function's value read where the function left it (opt's
	// callvalues.go). T is the value's type; None, lowering's, is a Long.
	CallValue struct {
		T Type
	}

	// FramePointer is the routine's own FP, a Long: what a host whose storage is
	// in its stack frame passes its internal procedures as their hidden last
	// argument, so that they can reach that storage (lowerinternal.go).
	FramePointer struct{}

	// ArgPointer is the address the argument list holds for Param, a Long:
	// the longword at 4*Index(AP) itself, not what it points at. A
	// CHARACTER dummy's is its descriptor's address.
	ArgPointer struct {
		Param *Param
	}

	// Op is an arithmetic, logical, or conversion operation, computed in
	// type T; Y is nil for Neg, Not, Cvt, Zext, Round, and Low. A Cvt's,
	// Zext's, Round's, or Low's X has the type being converted from. An Ash's
	// Y is its count, a Long.
	Op struct {
		Op   Operator
		T    Type
		X, Y Expr
	}

	// Cmp is a comparison of X and Y, which have one type: as a value,
	// a LOGICAL, -1 if it holds and 0 if not; as a Branch's condition,
	// a test.
	Cmp struct {
		Op   Operator
		X, Y Expr
	}

	// InRange is X, a Long, which the program has asked to have checked: it is X's
	// value if Low <= X <= High, all Longs, and a subscript range trap otherwise, which
	// is what the INDEX instruction does (/CHECK=BOUNDS). The code generator writes it
	// INDEX X,Low,High,#1,#0,Rn, which leaves (0+X)*1 in Rn. An optimizer may take it
	// away only if it knows the value is in range: otherwise it counts as what can fault.
	InRange struct {
		X, Low, High Expr
	}

	// Guard is X, a Long, once Test, a Long, has been found not to be 0; nil
	// Test is X itself. If it is 0, Routine is called, an FTNRTL routine that
	// signals a severe condition and doesn't come back (/CHECK=POINTERS:
	// lowerguard.go). X is a pointer's target's address, or an element's, and
	// Test the pointer's or its descriptor's POINTER. The code generator writes
	//
	//	TSTL    PROG.P               (Test, or X)
	//	BNEQ    PROG.$5
	//	CALLS   #0,G^FTN$NOTASSOC
	//	PROG.$5:
	//
	// before X's value. An optimizer may take it away only if it knows Test
	// isn't 0: otherwise it counts as what can fault, as InRange does.
	Guard struct {
		X, Test Expr
		Routine string
	}

	// Field is the bit field of X, a Long, Size bits from bit Pos (bit 0 the
	// lowest), as an unsigned Long: EXTZV. Pos and Size are Longs, Pos from 0
	// to 31 and Size from 0 to 32 with Pos+Size at most 32.
	Field struct {
		X, Pos, Size Expr
	}

	// CharIndex is where the CHARACTER value Y first is in X, counted from
	// 1, or 0 if it isn't there (the INDEX intrinsic function): MATCHC,
	// which leaves R0 to R3 changed and says where it stopped as the bytes of
	// X after the match, R2. So it is only ever the whole of an Assign's Src,
	// as a CharCmp may be, and its value is Base less R2: Base is X's length
	// plus 1 less Y's, a constant or a Load of a temporary computed before
	// it, which needs no register.
	CharIndex struct {
		X, Y Text
		Base Expr
	}

	// CharCmp is a comparison of two CHARACTER values (section 2.3.3), in
	// the ASCII order, the shorter as if filled with blanks: CMPC3 or
	// CMPC5, which leave R0 to R3 changed. So that no register is held
	// across it, it is only ever a Branch's condition (or an operand of
	// that condition's And, Or, and Not, which branch as they go), or the
	// whole of an Assign's Src, its value a LOGICAL like Cmp's.
	CharCmp struct {
		Op   Operator
		X, Y Text
	}
)

// Type is the constant's type.
func (c *Const) Type() Type { return c.T }

// Type is the type of the value loaded.
func (l *Load) Type() Type { return l.Mem.T }

// Type is Long: an address is a longword.
func (*Addr) Type() Type { return Long }

// Type is Long: an address is a longword.
func (*ArgPointer) Type() Type { return Long }

// Type is Long: an address.
func (*LabelAddr) Type() Type { return Long }

func (*RoutineAddr) Type() Type  { return Long }
func (*FramePointer) Type() Type { return Long }

// Type is the type of the value the call left: a Long unless T says otherwise.
func (c *CallValue) Type() Type {
	if c.T == None {
		return Long
	}

	return c.T
}

// Type is the operation's type.
func (o *Op) Type() Type { return o.T }

// Type is Long: a comparison's value is a LOGICAL.
func (*Cmp) Type() Type { return Long }

// Type is Long: a comparison's value is a LOGICAL.
func (*CharCmp) Type() Type { return Long }

// Type is Long: a subscript's value.
func (*InRange) Type() Type { return Long }

// Type is Long: the field's value, zero-extended.
func (*Field) Type() Type { return Long }

// Type is Long: an address.
func (*Guard) Type() Type { return Long }

// Tested is what the guard g tests: Test, or X if there's no Test.
func (g *Guard) Tested() Expr {
	if g.Test == nil {
		return g.X
	}

	return g.Test
}

// Operands are g's operands in the order they're computed: Test first, if
// it has one, then X.
func (g *Guard) Operands() []Expr {
	if g.Test == nil {
		return []Expr{g.X}
	}

	return []Expr{g.Test, g.X}
}

// With is g with its operands x and test, test nil if g has none.
func (g *Guard) With(x, test Expr) *Guard {
	return &Guard{X: x, Test: test, Routine: g.Routine}
}

// Type is Long: a position.
func (*CharIndex) Type() Type { return Long }

func (*Const) exprNode()        {}
func (*Load) exprNode()         {}
func (*Addr) exprNode()         {}
func (*LabelAddr) exprNode()    {}
func (*RoutineAddr) exprNode()  {}
func (*CallValue) exprNode()    {}
func (*FramePointer) exprNode() {}
func (*ArgPointer) exprNode()   {}
func (*Op) exprNode()           {}
func (*Cmp) exprNode()          {}
func (*CharCmp) exprNode()      {}
func (*Field) exprNode()        {}
func (*InRange) exprNode()      {}
func (*Guard) exprNode()        {}
func (*CharIndex) exprNode()    {}

// LongConst is the Long constant n.
func LongConst(n int32) *Const {
	return &Const{T: Long, Bits: uint64(uint32(n))}
}

// IntConst is the constant n of the integer type t: its low bits, as memory
// holds a t.
func IntConst(t Type, n int32) *Const {
	bits := uint64(uint32(n))

	switch t {
	case Byte:
		bits &= 0xFF
	case Word:
		bits &= 0xFFFF
	}

	return &Const{T: t, Bits: bits}
}

// FloatConst is the F_floating constant v, which must already be one
// (rounded to F_floating's precision and range).
func FloatConst(v vaxfloat.Value) *Const {
	return RealConst(Float, v)
}

// RealConst is the constant v of the floating type t, which v must already
// be (rounded to t's precision and range).
func RealConst(t Type, v vaxfloat.Value) *Const {
	b, _ := vaxfloat.Pack(t.Format(), v)

	return &Const{T: t, Bits: b.Lo, High: b.Hi}
}

// ComplexConst is the complex constant whose parts are the constants re and
// im, both of one floating type: a Quad for two F_floating parts, an Octa
// for two D or G ones, a Hexa for two H ones.
func ComplexConst(re, im *Const) *Const {
	switch re.T {
	case Float:
		return &Const{T: Quad, Bits: re.Bits&0xFFFFFFFF | im.Bits<<32, Part: Float}
	case HFloat:
		return &Const{T: Hexa, Bits: re.Bits, High: re.High, ImBits: im.Bits, ImHigh: im.High, Part: HFloat}
	}

	return &Const{T: Octa, Bits: re.Bits, High: im.Bits, Part: re.T}
}

// RawConst is the floating or complex constant of type t whose memory holds b,
// lowest address first; part is a complex one's parts' type.
func RawConst(t, part Type, b []byte) *Const {
	c := &Const{T: t, Part: part, Raw: true}

	words := []*uint64{&c.Bits, &c.High, &c.ImBits, &c.ImHigh}

	for i, x := range b {
		*words[i/8] |= uint64(x) << (8 * (i % 8))
	}

	return c
}

// Parts are a complex constant's real and imaginary parts.
func (c *Const) Parts() (re, im *Const) {
	switch c.T {
	case Quad:
		return &Const{T: c.Part, Bits: c.Bits & 0xFFFFFFFF}, &Const{T: c.Part, Bits: c.Bits >> 32}
	case Hexa:
		return &Const{T: c.Part, Bits: c.Bits, High: c.High}, &Const{T: c.Part, Bits: c.ImBits, High: c.ImHigh}
	}

	return &Const{T: c.Part, Bits: c.Bits}, &Const{T: c.Part, Bits: c.High}
}

// Int is an integer constant's value, a Byte's or Word's sign-extended.
func (c *Const) Int() int32 {
	switch c.T {
	case Byte:
		return int32(int8(c.Bits))
	case Word:
		return int32(int16(c.Bits))
	}

	return int32(uint32(c.Bits))
}

// Real is a floating constant's value.
func (c *Const) Real() vaxfloat.Value {
	v, _ := vaxfloat.Unpack(c.T.Format(), vaxfloat.Bits{Lo: c.Bits, Hi: c.High})

	return v
}

// Longwords are a floating or complex constant's bits as the longwords
// memory holds, the lowest-addressed first: one for F, two for D, G, or a
// Quad, four for H or an Octa, eight for a Hexa.
func (c *Const) Longwords() []uint32 {
	n := c.T.Width()
	words := make([]uint32, n)
	quads := []uint64{c.Bits, c.High, c.ImBits, c.ImHigh}

	for i := range words {
		words[i] = uint32(quads[i/2] >> (32 * (i % 2)))
	}

	return words
}

// IsZero reports whether the constant is zero (0, 0.0, or (0.0, 0.0)).
func (c *Const) IsZero() bool {
	if c.Raw || c.T == Quad || c.T == Octa || c.T == Hexa {
		return c.Bits == 0 && c.High == 0 && c.ImBits == 0 && c.ImHigh == 0
	}

	if c.T.Floating() {
		return c.Real().IsZero()
	}

	return c.Int() == 0
}
