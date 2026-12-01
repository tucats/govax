package codegen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/macgen"
	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/pli/sema"
)

// STATIC storage (PHASE-121's A.8): each STATIC variable in its program
// section, with its initial values, and the symbols it is reached by.
//
// The sections follow the User's Guide's Table 18-2, but for INTERNAL
// READONLY, which govax keeps in $PDATA beside the compiler's constants
// rather than in $CODE, and GLOBALDEF with no section named, which shares
// $DATA's attributes, since one section can't have two sets ("The
// review", question 6):
//
//	INTERNAL STATIC     $DATA   PIC,CON,REL,LCL,NOSHR,NOEXE,RD,WRT
//	INTERNAL READONLY   $PDATA  PIC,CON,REL,LCL,SHR,NOEXE,RD,NOWRT
//	EXTERNAL STATIC     name    PIC,OVR,REL,GBL,SHR,NOEXE,RD,WRT (NOWRT if READONLY)
//	a file constant     name    PIC,OVR,REL,GBL,NOSHR,NOEXE,RD,WRT
//	GLOBALDEF(psect)    psect   PIC,CON,REL,GBL,SHR,NOEXE,RD,WRT (NOWRT if READONLY)
//
// each on a longword. An EXTERNAL variable's section is overlaid, so every
// module's contribution starts at the same place and LINK makes the
// section as long as the longest: every module declaring the name shares
// its storage, as FORTRAN's COMMON blocks do (18.1.3).
//
// The symbols: an INTERNAL variable is BLOCK.NAME, as a frame slot is
// (SQUARES.TABLE), or $$FILE.NAME if declared outside every procedure; an
// EXTERNAL one is NAME.$BASE, at its section's start, local to the module
// (the section, not a symbol, is what modules share); a GLOBALDEF one is
// its name, a global symbol (NAME::); a GLOBALREF one is its name, another
// module's, reached by general addressing (G^NAME), which LINK resolves in
// this image or through a shareable one's.

const dataPsect = "$DATA,PIC,CON,REL,LCL,NOSHR,NOEXE,RD,WRT,LONG"

// staticSymbol is the symbol a STATIC variable is reached by.
func staticSymbol(names *macgen.Names, s *ir.Static) string {
	switch s.Home {
	case sema.ExternalHome:
		return names.Routine(s.Name).Symbol("$BASE")
	case sema.GlobalDefHome, sema.GlobalRefHome:
		return s.Name
	}

	name := s.Name
	if strings.HasPrefix(name, "$") {
		name = "$" + name // as slotSymbol: no compiler's name starts with $$
	}

	return names.Routine(s.Prefix).Symbol(name)
}

// staticPlace is the operand for a place in a STATIC variable, without an
// index: SQUARES.TABLE+4, or G^NAME+4 for another module's.
func staticPlace(names *macgen.Names, s *ir.Static, offset int) string {
	text := withOffset(staticSymbol(names, s), offset)
	if s.Home == sema.GlobalRefHome {
		return "G^" + text
	}

	return text
}

// psectAttributes are a STATIC variable's section and its attributes, as
// .PSECT takes them.
func psectAttributes(s *ir.Static) string {
	write := "WRT"
	if s.Sym.ReadOnly() {
		write = "NOWRT"
	}

	switch {
	case s.Psect == "$DATA":
		return dataPsect
	case s.Psect == "$PDATA":
		return pdataPsect
	case s.Home == sema.ExternalHome && s.Sym != nil && s.Sym.Class == sema.File:
		// A file constant's block: as an EXTERNAL STATIC variable's
		// section, but NOSHR (the User's Guide's Table 18-2, footnote 2).
		return s.Psect + ",PIC,OVR,REL,GBL,NOSHR,NOEXE,RD,WRT,LONG"
	case s.Home == sema.ExternalHome:
		return s.Psect + ",PIC,OVR,REL,GBL,SHR,NOEXE,RD," + write + ",LONG"
	}

	return s.Psect + ",PIC,CON,REL,GBL,SHR,NOEXE,RD," + write + ",LONG"
}

// homeText is where a STATIC variable is, as the storage map says it.
func homeText(s *ir.Static) string {
	switch s.Home {
	case sema.StaticHome:
		return "STATIC in $DATA"
	case sema.ReadOnlyHome:
		return "READONLY in $PDATA"
	case sema.ExternalHome:
		return "EXTERNAL, section " + s.Psect
	case sema.GlobalDefHome:
		return "GLOBALDEF in " + s.Psect
	}

	return "GLOBALREF, another module's"
}

// writeStatics writes the program's GLOBALDEF VALUE symbols, the GLOBALREF
// names it uses, and its STATIC variables, each section's in the order
// declared, a variable on its own boundary. It returns how many bytes of
// $PDATA it wrote, so the routines' constant data after it stays aligned.
func writeStatics(w *macgen.Writer, prog *ir.Program, names *macgen.Names) int {
	if len(prog.Values) > 0 {
		w.Blank()

		for _, v := range prog.Values {
			w.GlobalAssignment(v.Name, strconv.FormatInt(v.Value, 10), v.Name+", GLOBALDEF VALUE")
		}
	}

	if len(prog.Externals) > 0 {
		w.Blank()

		for _, name := range prog.Externals {
			w.Statement("", ".EXTRN", name, "GLOBALREF")
		}
	}

	// The sections in the order first used, each with its variables.
	var order []string

	bySection := map[string][]*ir.Static{}

	for _, s := range prog.Statics {
		if s.Home == sema.GlobalRefHome {
			continue
		}

		if _, seen := bySection[s.Psect]; !seen {
			order = append(order, s.Psect)
		}

		bySection[s.Psect] = append(bySection[s.Psect], s)
	}

	pdata := 0

	for _, psect := range order {
		list := bySection[psect]

		w.Blank()
		w.Statement("", ".PSECT", psectAttributes(list[0]), "")

		size := 0

		for _, s := range list {
			if s.Align > 1 && size%s.Align != 0 {
				w.Statement("", ".ALIGN", alignName(s.Align), "")
				size += s.Align - size%s.Align
			}

			label := staticSymbol(names, s)
			if s.Home == sema.GlobalDefHome {
				label += ":" // NAME::, a global label
			}

			w.LabelComment(label, s.Name+", "+s.Note+", "+homeText(s))
			writePieces(w, addresses(names, settled(s.Pieces)), s.Size)

			size += s.Size
		}

		if psect == "$PDATA" {
			pdata = size
		}
	}

	return pdata
}

// alignName is a boundary as .ALIGN takes it. A frame's or section's
// alignment is a byte, word, or longword (A.8).
func alignName(align int) string {
	if align == 2 {
		return "WORD"
	}

	return "LONG"
}

// settled are a variable's pieces with no two overlapping: where a later
// one (a union's member declared after another) covers an earlier one's
// bytes, the later wins, as the entry code of an AUTOMATIC variable would
// leave them, and what is left of the earlier one is written a byte at a
// time (a VALUE symbol's longword can't be cut, and is left out whole:
// *govax*).
func settled(pieces []ir.Piece) []ir.Piece {
	end := 0
	overlap := false

	for _, p := range pieces {
		if p.Offset < end {
			overlap = true
		}

		end = max(end, p.Offset+p.Bytes())
	}

	if !overlap {
		return pieces
	}

	// Each byte's piece and value, the later pieces written over the
	// earlier, then the bytes back into pieces.
	owner := map[int]int{}
	value := map[int]int64{}

	for i, p := range pieces {
		for k := range p.Bytes() {
			owner[p.Offset+k] = i

			switch p.Kind {
			case ir.TextPiece:
				value[p.Offset+k] = int64(p.Text[k])
			case ir.IntPiece:
				value[p.Offset+k] = p.Value >> (8 * k) & 0xFF
			case ir.PackedPiece:
				value[p.Offset+k] = int64(ir.PackedBytes(p.Packed, p.Digits)[k])
			case ir.FloatPiece:
				value[p.Offset+k] = int64(ir.FloatBytes(p.Format, p.Float)[k])
			}
		}
	}

	var out []ir.Piece

	for i, p := range pieces {
		whole := true

		for k := range p.Bytes() {
			whole = whole && owner[p.Offset+k] == i
		}

		switch {
		case whole:
			out = append(out, p)
		case p.Kind == ir.SymbolPiece, p.Kind == ir.AddrPiece:
		default:
			for k := range p.Bytes() {
				if owner[p.Offset+k] == i {
					out = append(out, ir.Piece{Offset: p.Offset + k, Kind: ir.IntPiece, Size: 1, Value: value[p.Offset+k]})
				}
			}
		}
	}

	sortPieces(out)

	return out
}

// addresses gives each AddrPiece the operand it is written as: its
// static's symbol, plus its offset.
func addresses(names *macgen.Names, pieces []ir.Piece) []ir.Piece {
	for i, p := range pieces {
		if p.Kind == ir.AddrPiece {
			pieces[i].Symbol = withOffset(staticSymbol(names, p.Ref), int(p.Value))
		}
	}

	return pieces
}

// sortPieces puts pieces in order of offset.
func sortPieces(p []ir.Piece) {
	for i := 1; i < len(p); i++ {
		for j := i; j > 0 && p[j].Offset < p[j-1].Offset; j-- {
			p[j], p[j-1] = p[j-1], p[j]
		}
	}
}

// directives are the data directives by size.
var directives = map[int]string{1: ".BYTE", 2: ".WORD", 4: ".LONG"}

// writePieces writes a variable's size bytes: its pieces, in order, and
// .BLKB for the bytes between them. A run of numbers with one value next to
// each other is one statement, .LONG 0[10].
func writePieces(w *macgen.Writer, pieces []ir.Piece, size int) {
	at := 0

	for i := 0; i < len(pieces); {
		p := pieces[i]

		if p.Offset > at {
			w.Statement("", ".BLKB", strconv.Itoa(p.Offset-at), "")
		}

		n := 1

		switch p.Kind {
		case ir.TextPiece:
			for _, part := range macgen.ASCII(p.Text) {
				w.Statement("", ".ASCII", part, "")
			}
		case ir.SymbolPiece:
			w.Statement("", directives[p.Size], p.Symbol, "a VALUE symbol's value")
		case ir.AddrPiece:
			w.Statement("", ".ADDRESS", p.Symbol, "a variable's address")
		case ir.PackedPiece:
			w.Statement("", ".PACKED", packed(p.Packed, p.Digits), fmt.Sprintf("FIXED DECIMAL(%d)", p.Digits))
		case ir.FloatPiece:
			writeFloat(w, p.Format, p.Float)
		default:
			for i+n < len(pieces) && sameNumber(pieces[i+n], p, p.Offset+n*p.Size) {
				n++
			}

			operand := strconv.FormatInt(p.Value, 10)
			if n > 1 {
				operand += "[" + strconv.Itoa(n) + "]"
			}

			w.Statement("", directives[p.Size], operand, "")
		}

		at = p.Offset + n*p.Bytes()
		i += n
	}

	if size > at {
		w.Statement("", ".BLKB", strconv.Itoa(size-at), "")
	}
}

// sameNumber reports whether q is a number like p at offset next: the same
// size and value, just after the run so far.
func sameNumber(q, p ir.Piece, next int) bool {
	return q.Kind == ir.IntPiece && q.Size == p.Size && q.Value == p.Value && q.Offset == next
}

// memberRows are a structure's members as storage map rows, under its own
// row: each name indented by its depth, its type (or bounds and type), and
// its place from the structure's start, in bytes, or bytes and bits as
// +1.3 for an unaligned bit string.
func memberRows(sym *sema.Symbol) [][]string {
	if sym == nil || !sym.IsStructure() {
		return nil
	}

	var rows [][]string

	var walk func(m *sema.Symbol)

	walk = func(m *sema.Symbol) {
		for _, inner := range m.Member.Members {
			note := "structure"
			if !inner.IsStructure() {
				note = inner.Type.String()
			}

			if inner.Member.Own > 0 && inner.Array != nil {
				own := inner.Array.Bounds[len(inner.Array.Bounds)-inner.Member.Own:]
				note = (&sema.Array{Bounds: own}).String() + " " + note
			}

			place := "+" + strconv.FormatInt(inner.Member.Offset/8, 10)
			if bits := inner.Member.Offset % 8; bits != 0 {
				place += "." + strconv.FormatInt(bits, 10)
			}

			rows = append(rows, []string{strings.Repeat("  ", inner.Member.Depth-1) + "." + inner.Name, note, place, ""})
			walk(inner)
		}
	}

	walk(sym)

	return rows
}

// mapRows lays out a storage map's rows in columns, as comments.
func mapRows(w *macgen.Writer, rows [][]string) {
	widths := make([]int, 4)

	for _, row := range rows {
		for i, cell := range row {
			widths[i] = max(widths[i], len(cell))
		}
	}

	for _, row := range rows {
		var b strings.Builder

		for i, cell := range row {
			b.WriteString("  ")

			if i < len(row)-1 {
				b.WriteString(cell + strings.Repeat(" ", widths[i]-len(cell)))
			} else {
				b.WriteString(cell)
			}
		}

		w.Comment(strings.TrimRight(b.String(), " "))
	}
}

// writeOutsideMap writes the storage map of the variables declared outside
// every procedure (11.1.4), if there are any: each STATIC.
func writeOutsideMap(w *macgen.Writer, prog *ir.Program, names *macgen.Names) {
	var rows [][]string

	for _, s := range prog.Statics {
		if s.Sym.Block.Kind != sema.FileBlock {
			continue
		}

		rows = append(rows, []string{s.Name, s.Note, homeText(s), staticSymbol(names, s)})
		rows = append(rows, memberRows(s.Sym)...)
	}

	if len(rows) == 0 {
		return
	}

	w.Blank()
	w.Comment("Storage map for the variables declared outside every procedure")
	mapRows(w, rows)
}
