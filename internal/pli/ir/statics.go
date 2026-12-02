package ir

import (
	"fmt"
	"math/big"
	"sort"

	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/vaxfloat"
)

// STATIC storage (PHASE-121's A.8; sema's storage.go). Every variable that
// isn't in a frame is a Static of the program, made once whatever blocks
// declare it: an INTERNAL one for each declaration, an EXTERNAL,
// GLOBALDEF, or GLOBALREF one for each name. A Static's initial values
// are its Pieces, which the code generator writes into its program
// section; an uninitialized byte is zero (.BLKB), as a VAX image's
// demand-zero pages are. A GLOBALDEF VALUE variable has no storage: it is a
// GlobalValue, a global symbol given its INITIAL value.

// FilePrefix is the prefix of the symbols of the INTERNAL STATIC variables
// declared outside every procedure (11.1.4): $$FILE.X. No PL/I procedure
// is likely to be named it, and no PL/I name has a period, so it collides
// with no routine's symbols (*govax*).
const FilePrefix = "$$FILE"

// Static is a variable in a program section.
type Static struct {
	// Name is the variable's name; Prefix, for an INTERNAL one, the
	// routine (or FilePrefix) its symbol is named by, "" for a global one.
	Name, Prefix string

	// Home says which section and symbol: sema's StaticHome, ReadOnlyHome,
	// ExternalHome, GlobalDefHome, or GlobalRefHome. Psect is the section
	// ("" for GLOBALREF, which is another module's).
	Home  sema.Home
	Psect string

	// Size is how many bytes the variable takes (its every element), and
	// Align its boundary: a longword for a structure, as in a frame (A.8).
	Size, Align int

	// Sym is the variable's first declaration; Note says what it is, for
	// the storage map.
	Sym  *sema.Symbol
	Note string

	// Pieces are its initial values, in order of offset.
	Pieces []Piece
}

// PieceKind is what a piece of initial data holds.
type PieceKind int

// The kinds of piece.
const (
	// IntPiece is a FIXED BINARY value, of Size bytes.
	IntPiece PieceKind = iota

	// TextPiece is a CHARACTER value's characters.
	TextPiece

	// SymbolPiece is a VALUE global symbol's value, which the linker gives
	// (the User's Guide's 15.2.2), of Size bytes.
	SymbolPiece

	// AddrPiece is the address of another static, Ref, plus Value bytes: a
	// longword the linker gives. A file's declared ENVIRONMENT list names
	// its variables so (PHASE-129's A.8).
	AddrPiece

	// PackedPiece is a FIXED DECIMAL value, Packed, as packed decimal of
	// Digits digits.
	PackedPiece

	// FloatPiece is a FLOAT value, Float in Format (Size bytes).
	FloatPiece

	// bitsPiece is a bit string's value, Text its bits, Bit bits past
	// Offset: only while the pieces are gathered, which then merges every
	// bit string's bits into the bytes they share (mergeBits).
	bitsPiece
)

// Piece is one initial value of a Static: Offset bytes from its start.
type Piece struct {
	Offset int
	Kind   PieceKind
	Size   int
	Value  int64
	Text   string
	Symbol string
	Packed *big.Int
	Digits int
	Float  vaxfloat.Value
	Format vaxfloat.Format
	Bit    int

	// Ref is an AddrPiece's static.
	Ref *Static
}

// Bytes is how many bytes the piece fills.
func (p Piece) Bytes() int {
	switch p.Kind {
	case TextPiece:
		return len(p.Text)
	case PackedPiece:
		return p.Digits/2 + 1
	case FloatPiece:
		return p.Format.Size()
	}

	return p.Size
}

// PackedBytes is v as VAX packed decimal of digits digits (the VAX
// Architecture's 9.2.2): two digits to a byte, the most significant first,
// the last byte's low nibble the sign, 12 (^XC) for + and 13 (^XD) for -;
// an even number of digits leaves the first byte's high nibble 0.
func PackedBytes(v *big.Int, digits int) []byte {
	text := new(big.Int).Abs(v).String()
	nibbles := make([]byte, digits+1)

	for i := range text {
		nibbles[digits-len(text)+i] = text[i] - '0'
	}

	nibbles[digits] = 12
	if v.Sign() < 0 {
		nibbles[digits] = 13
	}

	if len(nibbles)%2 != 0 {
		nibbles = append([]byte{0}, nibbles...)
	}

	out := make([]byte, len(nibbles)/2)
	for i := range out {
		out[i] = nibbles[2*i]<<4 | nibbles[2*i+1]
	}

	return out
}

// FloatBytes is v, already rounded to format f, as f's bytes in memory, the
// VAX's word order (the Architecture's 1.2.4: the sign, exponent, and
// fraction's high bits in the first word).
func FloatBytes(f vaxfloat.Format, v vaxfloat.Value) []byte {
	bits, err := vaxfloat.Pack(f, v)
	if err != nil {
		bits = vaxfloat.Zero()
	}

	out := make([]byte, f.Size())
	for i := range out {
		if i < 8 {
			out[i] = byte(bits.Lo >> (8 * i))
		} else {
			out[i] = byte(bits.Hi >> (8 * (i - 8)))
		}
	}

	return out
}

// GlobalValue is a GLOBALDEF VALUE variable: a global symbol whose value is
// the variable's, NAME == value.
type GlobalValue struct {
	Name  string
	Value int64
	Sym   *sema.Symbol
}

// Symbolic is a VALUE variable's value: its global symbol as an immediate
// operand, #SS$_NORMAL, of a width.
type Symbolic struct {
	Name string
	W    Width
}

// Width returns the value's width.
func (v *Symbolic) Width() Width { return v.W }

// statics finds every STATIC variable of the file block and of each
// procedure: the procedures', and the outside ones, which the routines
// share.
type statics struct {
	prog *Program

	// bySym are the statics by declaration; byName the global ones by
	// their home and name, each made by its first declaration.
	bySym  map[*sema.Symbol]*Static
	byName map[string]*Static
	values map[string]bool
}

// newStatics makes the program's statics, from the file block's
// declarations and each procedure's.
func newStatics(p *sema.Program, prog *Program) *statics {
	s := &statics{prog: prog, bySym: map[*sema.Symbol]*Static{}, byName: map[string]*Static{}, values: map[string]bool{}}

	if p.File != nil {
		s.block(p.File, FilePrefix)
	}

	for _, b := range p.Procedures {
		s.block(b, b.Name)
	}

	return s
}

// block makes the statics of a block's variables, whose INTERNAL ones'
// symbols have the prefix.
func (s *statics) block(b *sema.Block, prefix string) {
	// A nested block's STATIC variables are named for its routine (the
	// file block's nested blocks are the external procedures, which come
	// on their own).
	if b.Kind != sema.FileBlock {
		for _, nb := range b.Blocks {
			s.block(nb, nestedName(prefix, nb))
		}
	}

	for _, sym := range b.Symbols {
		if sym.Class != sema.Variable || sym.Parameter || sym.Type.Kind == sema.Invalid {
			continue
		}

		switch home := sym.Home(); home {
		case sema.FrameHome, sema.BasedHome, sema.DefinedHome:
		case sema.ControlledHome:
			s.anchor(sym, prefix)
		case sema.ValueHome:
			s.value(sym)
		default:
			s.make(sym, home, prefix)
		}
	}
}

// anchor makes a CONTROLLED variable's anchor (9.6; Phase 126's A.6): a
// longword in $DATA, zero until ALLOCATE, holding the address of its
// newest generation's header.
func (s *statics) anchor(sym *sema.Symbol, prefix string) {
	st := &Static{
		Name:   sym.Name,
		Prefix: prefix,
		Home:   sema.StaticHome,
		Psect:  "$DATA",
		Size:   4,
		Align:  4,
		Sym:    sym,
		Note:   "the newest generation of " + variableNote(sym),
	}

	s.bySym[sym] = st
	s.prog.Statics = append(s.prog.Statics, st)
}

// value records a GLOBALDEF VALUE variable's symbol; a GLOBALREF VALUE one
// is another module's.
func (s *statics) value(sym *sema.Symbol) {
	if s.values[sym.Name] {
		return
	}

	s.values[sym.Name] = true

	if sym.Attributes.Global == sema.GlobalRef {
		s.prog.Externals = append(s.prog.Externals, sym.Name)

		return
	}

	s.prog.Values = append(s.prog.Values, &GlobalValue{Name: sym.Name, Value: constValue(sym.ValueOf()), Sym: sym})
}

// make makes a variable's Static, or finds the one its name already has.
func (s *statics) make(sym *sema.Symbol, home sema.Home, prefix string) {
	key := ""

	switch home {
	case sema.ExternalHome, sema.GlobalDefHome, sema.GlobalRefHome:
		key = fmt.Sprintf("%s %s", home, sym.Name)
		prefix = ""

		if st := s.byName[key]; st != nil {
			s.bySym[sym] = st

			return
		}
	}

	st := &Static{
		Name:   sym.Name,
		Prefix: prefix,
		Home:   home,
		Psect:  sym.Psect(),
		Size:   sym.Size(),
		Align:  sym.Type.Align(),
		Sym:    sym,
		Note:   variableNote(sym),
	}

	if home == sema.GlobalRefHome {
		s.prog.Externals = append(s.prog.Externals, sym.Name)
	} else {
		st.Pieces = initialPieces(sym)
	}

	if key != "" {
		s.byName[key] = st
	}

	s.bySym[sym] = st
	s.prog.Statics = append(s.prog.Statics, st)
}

// variableNote says what a variable is, for the storage map and the dump:
// its type, an array's bounds before it.
func variableNote(sym *sema.Symbol) string {
	note := sym.Type.String()
	if sym.Array != nil {
		note = sym.Array.String() + " " + note
	}

	return note
}

// initialPieces are a STATIC variable's INITIAL values, or a structure's
// members', as pieces of data at their offsets, in order. Sema has checked
// that each value is a constant (or a VALUE symbol), each factor too, and
// that the list fits.
func initialPieces(sym *sema.Symbol) []Piece {
	var pieces []Piece

	var walk func(m *sema.Symbol)

	walk = func(m *sema.Symbol) {
		if m.Initial != nil {
			pieces = append(pieces, listPieces(m)...)
		}

		if m.Member != nil {
			for _, inner := range m.Member.Members {
				walk(inner)
			}
		}
	}

	walk(sym)

	pieces = mergeBits(pieces)

	sort.SliceStable(pieces, func(i, j int) bool { return pieces[i].Offset < pieces[j].Offset })

	return pieces
}

// mergeBits makes the bit strings' pieces bytes: unaligned bit strings
// share bytes, so their bits are gathered into the bytes they lie in, each
// a piece of one byte, its first bit the lowest (Phase 124's A.2).
func mergeBits(pieces []Piece) []Piece {
	var out []Piece

	bytes := map[int]int64{}

	for _, p := range pieces {
		if p.Kind != bitsPiece {
			out = append(out, p)

			continue
		}

		for i := range len(p.Text) {
			at := p.Offset*8 + p.Bit + i
			if _, ok := bytes[at/8]; !ok {
				bytes[at/8] = 0
			}

			if p.Text[i] == '1' {
				bytes[at/8] |= 1 << (at % 8)
			}
		}
	}

	for offset, v := range bytes {
		out = append(out, Piece{Kind: IntPiece, Size: 1, Offset: offset, Value: int64(int8(v))})
	}

	return out
}

// listPieces are one variable's INITIAL list as pieces: each item's value
// at each element it gives one, in row-major order, a * item's elements
// left out.
func listPieces(sym *sema.Symbol) []Piece {
	var pieces []Piece

	base := 0
	if sym.Member != nil {
		base = int(sym.Member.Offset / 8)
	}

	number := int64(0)

	for _, item := range sym.Initial {
		for range item.Count {
			if item.Value != nil && sym.Type.Kind == sema.Bit {
				// A bit string's place in bits: its member's, then its
				// element's, counted in bits in a packed array.
				at := int64(0)
				if sym.Member != nil {
					at = sym.Member.Offset
				}

				element := int64(elementOffset(sym, number))
				if sym.Array == nil || !sym.Array.Bits {
					element *= 8
				}

				at += element
				pieces = append(pieces, Piece{Kind: bitsPiece, Offset: int(at / 8), Bit: int(at % 8), Text: item.Value.(*sema.Const).Text})
			} else if pair, ok := item.Value.(*sema.Pair); ok {
				// A complex value: its parts, side by side.
				part := sym.Type.Real()
				re, im := valuePiece(pair.Re, part), valuePiece(pair.Im, part)
				re.Offset = base + elementOffset(sym, number)
				im.Offset = re.Offset + part.Size()
				pieces = append(pieces, re, im)
			} else if item.Value != nil {
				p := valuePiece(item.Value, sym.Type)
				p.Offset = base + elementOffset(sym, number)

				// A VARYING string's value is its length word, then its
				// characters (8.3.2.2); the rest of its room is zeros.
				if sym.Type.Varying {
					pieces = append(pieces, Piece{Kind: IntPiece, Size: 2, Value: int64(len(p.Text)), Offset: p.Offset})
					p.Offset += 2
				}

				pieces = append(pieces, p)
			}

			number++
		}
	}

	return pieces
}

// valuePiece is an initial value as a piece of data of a type.
func valuePiece(e sema.Expr, t sema.Type) Piece {
	switch e := e.(type) {
	case *sema.Const:
		switch t.Kind {
		case sema.Character, sema.Picture:
			return Piece{Kind: TextPiece, Text: e.Text}
		case sema.FixedDecimal:
			return Piece{Kind: PackedPiece, Packed: fixedValue(e, t.Scale), Digits: t.Precision}
		case sema.FloatBinary, sema.FloatDecimal:
			return Piece{Kind: FloatPiece, Size: t.Size(), Float: floatValue(e, t.Format), Format: t.Format}
		}

		return Piece{Kind: IntPiece, Size: t.Size(), Value: constValue(e)}
	case *sema.Ref:
		return Piece{Kind: SymbolPiece, Size: t.Size(), Symbol: e.Sym.Name}
	}

	panic(fmt.Sprintf("ir: a STATIC initial value %T", e))
}

// elementOffset is where element number n of a variable is (counting from 0
// in row-major order), from the variable's first element: 0 for a scalar.
func elementOffset(sym *sema.Symbol, n int64) int {
	arr := sym.Array
	if arr == nil {
		return 0
	}

	offset := int64(0)

	for i := len(arr.Bounds) - 1; i >= 0; i-- {
		extent := arr.Extent(i)
		offset += n % extent * arr.Strides[i]
		n /= extent
	}

	return int(offset)
}

// Label is how the dump names a Static: PREFIX.NAME for an INTERNAL one,
// its name for a global one.
func (s *Static) Label() string {
	if s.Prefix == "" {
		return s.Name
	}

	return s.Prefix + "." + s.Name
}

// String is a piece as the dump shows it: 5.L, 'ABC', #SS$_NORMAL.L.
func (p Piece) String() string {
	switch p.Kind {
	case TextPiece:
		return "'" + p.Text + "'"
	case SymbolPiece:
		return fmt.Sprintf("#%s.%s", p.Symbol, widthNames[Width(p.Size)])
	case AddrPiece:
		return fmt.Sprintf("addr(%s)+%d", p.Ref.Name, p.Value)
	case PackedPiece:
		return fmt.Sprintf("%s.P%d", p.Packed, p.Digits)
	case FloatPiece:
		return p.Float.Text('E', floatDigits(p.Format)) + "." + p.Format.String()
	}

	return fmt.Sprintf("%d.%s", p.Value, widthNames[Width(p.Size)])
}
