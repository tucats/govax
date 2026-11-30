package codegen

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/fortran/ir"
	"github.com/tucats/govax/internal/fortran/sema"
	"github.com/tucats/govax/internal/fortran/source"
	"github.com/tucats/govax/internal/macgen"
)

// The program sections a FORTRAN module's routines contribute to
// (Decision 10 of docs/planning/PHASE-74 - FORTRAN plan.md): the instructions,
// read-only data (constants, descriptors, I/O control blocks), and the
// static storage of variables and the compiler's cells.
//
// After a section's name come its attributes, which tell LINK how to treat
// it: PIC (position independent: it works wherever it's loaded), CON
// (concatenated: each module's contribution follows the one before, where
// a COMMON block's sections are OVR, overlaid), REL (relocatable: its
// addresses are fixed by LINK, not here), LCL (local to the cluster LINK
// puts it in), SHR or NOSHR (whether processes may share one copy), EXE or
// NOEXE (instructions or not), RD (readable), WRT or NOWRT (writable or
// read-only), and last the alignment: LONG starts it on a longword
// boundary. $LOCAL's alignment is left off here because it is chosen per
// module (localAlignment).
const (
	codePsect  = "$CODE,PIC,CON,REL,LCL,SHR,EXE,RD,NOWRT,LONG"
	pdataPsect = "$PDATA,PIC,CON,REL,LCL,SHR,NOEXE,RD,NOWRT,LONG"
	localPsect = "$LOCAL,PIC,CON,REL,LCL,NOSHR,NOEXE,RD,WRT,"
)

// localAlignment is the alignment of the module's $LOCAL section, as a power of
// two: a longword, unless /ALIGN placed a record in one of its routines on a
// stricter boundary (sema.Unit.LocalAlign). A module writes one section however
// many routines it has, so they must all give it the same attributes.
func localAlignment(routines []*ir.Routine) int {
	align := sema.DefaultAlign

	for _, r := range routines {
		align = max(align, r.Unit.LocalAlign)
	}

	return align
}

// commonAttributes are a common block's program section's attributes
// (Table 10-1 of the Language Reference Manual, Decision 10): overlaid, so
// that LINK starts every module's contribution at the same place and makes
// the section as long as the longest; and unless CDEC$ PSECT says otherwise,
// global, so that it is one section across clusters, shared, writable, and on
// a longword.
func commonAttributes(attrs sema.PsectAttrs) string {
	scope, share, write := "GBL", "SHR", "WRT"

	if attrs.Local {
		scope = "LCL"
	}

	if attrs.NoShare {
		share = "NOSHR"
	}

	if attrs.NoWrite {
		write = "NOWRT"
	}

	return ",PIC,OVR,REL," + scope + "," + share + ",NOEXE,RD," + write + "," + alignmentName(attrs.Align)
}

// alignmentName is the alignment, a power of two, as .PSECT takes it: a keyword
// if MACRO has one, or the number.
func alignmentName(align int) string {
	switch align {
	case 0:
		return "BYTE"
	case 1:
		return "WORD"
	case 2:
		return "LONG"
	case 3:
		return "QUAD"
	case 9:
		return "PAGE"
	}

	return strconv.Itoa(align)
}

// Options are the choices Generate is given.
type Options struct {
	// Improve, if not nil, is given each routine's code before it is written:
	// /OPTIMIZE's instruction passes (package opt). Without it, the code is
	// written as it was chosen.
	Improve func(*macgen.Code)

	// DebugTable is /DEBUG's table for the debugger (debugtable.go), and its labels
	// on each statement.
	DebugTable bool
}

// Generate writes the MACRO-32 code for a source file's routines to w,
// after the header the caller has written: the definitions the file
// uses, then each routine (its storage map, its storage, its read-only
// data, its code, with the source lines as comments before the
// instructions they became), the source's last lines, and .END, naming
// the main program's entry as the image's transfer address if the file
// has a main program. lines are the source's lines, as the source pass
// read them. It returns the routines' storage maps, which the file has as
// comments, for the listing.
func Generate(w *macgen.Writer, routines []*ir.Routine, lines []*source.Line, opts Options) []StorageMap {
	src := &sourceLines{lines: lines, limit: -1}
	names := &namer{}
	maps := make([]StorageMap, 0, len(routines))

	writeDefinitions(w, routines)
	writeCommons(w, routines, names)

	main := ""
	localAlign := localAlignment(routines)

	// The names this module defines, whichever routine comes first, and the
	// routine each cell belongs to. An internal procedure's name isn't global:
	// a unit of another module may have it.
	defined := map[string]bool{}
	owner := map[*ir.Cell]*ir.Routine{}

	for _, r := range routines {
		for _, c := range r.Cells {
			owner[c] = r
		}

		if !r.Global() {
			continue
		}

		defined[r.Name] = true

		if r.Unit != nil && r.Unit.Stamp != "" {
			defined[r.Unit.Stamp] = true
		}

		for _, e := range r.Entries {
			defined[e.Name] = true
		}
	}

	for _, r := range routines {
		g := newRoutineGen(r, names, src)
		g.defined = defined
		g.owner = owner
		g.localAlign = localAlign
		g.improve = opts.Improve
		g.debugTable = opts.DebugTable
		g.generate()

		storage := StorageMap{Routine: g.path(), Lines: g.storageMap()}
		maps = append(maps, storage)
		g.write(w, storage)

		if r.Kind == ir.Main {
			main = r.Name
		}
	}

	src.rest(w)
	w.Blank()
	w.Statement("", ".END", main, "")

	return maps
}

// writeDefinitions defines the descriptor codes (the OpenVMS Calling
// Standard's DSC$K_ values) the routines' descriptors use, by calling
// STARLET's $DSCDEF, if any routine has a descriptor. The macro defines
// every DSC$ name; the listing's symbol table shows only those used.
func writeDefinitions(w *macgen.Writer, routines []*ir.Routine) {
	if usesDescriptors(routines) {
		w.Statement("", "$DSCDEF", "", "descriptor codes, DSC$K_")
	}
}

// usesDescriptors says whether any routine has a descriptor, in its
// $PDATA or its $LOCAL.
func usesDescriptors(routines []*ir.Routine) bool {
	for _, r := range routines {
		for _, d := range r.Data {
			if d.Kind == ir.DescriptorDatum {
				return true
			}
		}

		for _, c := range r.Cells {
			if c.Kind == ir.DescriptorCell {
				return true
			}
		}
	}

	return false
}

// writeCommons writes the file's common blocks, each once, whichever units
// declare it, as long as the longest of their declarations. A module can't
// have each unit contribute its own part, as separate modules do: within a
// module, MACRO goes on from where a program section was left, overlaid or
// not, so the second unit's part would come after the first's. So the
// section is written here, and each unit's names are symbols assigned from
// its first byte (writeCommonNames).
func writeCommons(w *macgen.Writer, routines []*ir.Routine, names *namer) {
	sizes := map[string]int{}

	var blocks []*sema.CommonBlock

	initials := map[string][]*sema.Initial{}
	descriptors := map[string][]*ir.Cell{}

	for _, r := range routines {
		for _, b := range append(append([]*sema.CommonBlock{}, r.Unit.Commons...), r.Unit.UsedBlocks...) {
			if _, seen := sizes[b.Psect]; !seen {
				blocks = append(blocks, b)
			}

			sizes[b.Psect] = max(sizes[b.Psect], b.Size)
		}

		for _, in := range r.Initials {
			if b := in.Sym.Common; b != nil {
				initials[b.Psect] = append(initials[b.Psect], in)
			}
		}

		// A module's allocatable array or array pointer is its descriptor,
		// in the module's section: the module's own object gives it its
		// unallocated or disassociated form, as $LOCAL gives a unit's own
		// (the standard's 11.3.3.4).
		if r.Kind == ir.Module {
			for _, c := range r.Cells {
				if c.Common != nil && c.Common.Module == r.Unit.Name && c.Kind == ir.DescriptorCell && c.Desc != nil {
					descriptors[c.Common.Psect] = append(descriptors[c.Common.Psect], c)
				}
			}
		}
	}

	for _, b := range blocks {
		w.Blank()
		what := "Common block " + b.String()

		switch {
		case b.Module != "":
			what = "The module " + b.Module + "'s variables"
		case b.Name == "":
			what = "Blank common"
		}

		w.Comment(fmt.Sprintf("%s, %d bytes, the most any unit in this file declares", what, sizes[b.Psect]))
		w.Statement("", ".PSECT", b.Psect+commonAttributes(b.Attrs), "")

		list, cells := initials[b.Psect], descriptors[b.Psect]
		if len(list) == 0 && len(cells) == 0 {
			w.Statement(names.base(b.Psect), ".BLKB", strconv.Itoa(sizes[b.Psect]), "")

			continue
		}

		sort.SliceStable(list, func(i, j int) bool { return list[i].Offset < list[j].Offset })
		sort.SliceStable(cells, func(i, j int) bool { return cells[i].Offset < cells[j].Offset })
		w.Label(names.base(b.Psect))

		// The initial values up to each descriptor, the descriptor, and so on.
		at := 0

		for _, c := range cells {
			n := 0
			for n < len(list) && list[n].Offset < c.Offset {
				n++
			}

			writeInitials(w, list[:n], at, c.Offset)
			list = list[n:]
			note := c.Name + ": not allocated"
			if c.Sym != nil && c.Sym.Pointer {
				note = c.Name + ": disassociated"
			}

			writeDescriptor(w, c.Desc, "0", "0", note)
			at = c.Offset + c.Size
		}

		writeInitials(w, list, at, sizes[b.Psect])
	}
}

// writeInitials writes the storage from offset at to offset end of a section:
// the initial values in it, list being in order of place, and .BLKB for the
// gaps. Items in a row with one value are one statement: .LONG 0[1000]. Each
// value's comment says what it is, and a floating value's bits are written in
// hexadecimal with the source's spelling beside them (Decision 16).
func writeInitials(w *macgen.Writer, list []*sema.Initial, at, end int) {
	for i := 0; i < len(list); {
		in := list[i]

		if in.Offset > at {
			w.Statement("", ".BLKB", strconv.Itoa(in.Offset-at), "")
		}

		n := repeats(list[i:])
		writeInitial(w, in, list[i+n-1], n)

		at = in.Offset + n*len(in.Bytes)
		i += n
	}

	if end > at {
		w.Statement("", ".BLKB", strconv.Itoa(end-at), "")
	}
}

// repeats is how many of the items at the start of list are next to each other
// and can be written as one statement: numbers with one value, whose longwords
// (if they have more than one) are all alike.
func repeats(list []*sema.Initial) int {
	first := list[0]
	size := len(first.Bytes)

	if first.Type.Kind == sema.Character {
		return 1
	}

	for at := 4; at < size; at += 4 {
		if !bytes.Equal(first.Bytes[:4], first.Bytes[at:at+4]) {
			return 1
		}
	}

	n := 1

	for n < len(list) && list[n].Offset == first.Offset+n*size && bytes.Equal(list[n].Bytes, first.Bytes) {
		n++
	}

	return n
}

// writeInitial writes n items in a row with one value, first to last.
func writeInitial(w *macgen.Writer, first, last *sema.Initial, n int) {
	what := first.Item
	if n > 1 {
		what += " to " + last.Item
	}

	if first.Type.Kind == sema.Character {
		pieces := asciiPieces(string(first.Bytes))
		if len(pieces) == 0 { // CHARACTER*0: no bytes, and no .ASCII (asciiPieces)
			w.Comment(what + " (no characters)")

			return
		}

		w.Statement("", ".ASCII", pieces[0], what)

		for _, p := range pieces[1:] {
			w.Statement("", ".ASCII", p, "")
		}

		return
	}

	what += " = " + first.Source
	b := first.Bytes
	repeat := ""

	if n > 1 {
		repeat = "[" + strconv.Itoa(n*len(b)/min(len(b), 4)) + "]"
	}

	switch {
	case first.Type.Kind == sema.Real || first.Type.Kind == sema.Complex:
		if n > 1 {
			b = b[:4]
		}

		longs := make([]string, 0, len(b)/4)
		for at := 0; at < len(b); at += 4 {
			longs = append(longs, fmt.Sprintf("^X%08X", binary.LittleEndian.Uint32(b[at:])))
		}

		w.Statement("", ".LONG", strings.Join(longs, ",")+repeat, what)

	case len(b) == 1:
		w.Statement("", ".BYTE", strconv.Itoa(int(int8(b[0])))+repeat, what)

	case len(b) == 2:
		w.Statement("", ".WORD", strconv.Itoa(int(int16(binary.LittleEndian.Uint16(b))))+repeat, what)

	default:
		w.Statement("", ".LONG", strconv.Itoa(int(int32(binary.LittleEndian.Uint32(b))))+repeat, what)
	}
}

// writeCommonNames defines the symbols of the routine's names in common
// blocks: UNIT.KILO = BLK1.$BASE+4.
func (g *routineGen) writeCommonNames(w *macgen.Writer) {
	for _, c := range g.r.Cells {
		if c.Common != nil {
			w.Assignment(g.names.symbol(c.Name), withOffset(g.bases.base(c.Common.Psect), c.Offset),
				g.cellNote(c)+", in "+c.Common.String())
		}
	}
}

// writeFrameNames defines the symbols of the routine's AUTOMATIC variables, and
// in a reentrant routine its other variables and the compiler's cells there, as
// their displacements from FP: UNIT.T = -16.
func (g *routineGen) writeFrameNames(w *macgen.Writer) {
	for _, c := range append(append([]*ir.Cell{}, g.r.Cells...), g.spills...) {
		if c.Frame && c.Register == 0 {
			w.Assignment(g.names.symbol(c.Name), strconv.Itoa(c.Offset-g.frameSize()), g.cellNote(c)+", in the frame")
		}
	}
}

// write writes the routine: its storage map, the definitions of its
// dummy arguments' offsets and its names in common blocks, its $LOCAL
// storage, its $PDATA data, and its code.
func (g *routineGen) write(w *macgen.Writer, storage StorageMap) {
	r := g.r

	w.Blank()

	for _, line := range storage.Lines {
		w.Comment(line)
	}

	w.Comment("")
	g.writeDebugTable(w)

	// Each dummy argument gets a symbol for its place in the argument list,
	// SUB.A = 4: the first argument's longword is 4 bytes past AP (the
	// longword at 0(AP) is the argument count), the second 8, and so on.
	// So the code can write SUB.A(AP) for the argument's address and
	// @SUB.A(AP) for the argument itself, and a reader sees the name.
	for _, p := range r.Params {
		if p.Through == nil {
			w.Assignment(g.names.symbol(p.Name), strconv.Itoa(4*p.Index),
				g.paramNote(p))
		}
	}

	if p := r.HostFP; p != nil {
		w.Assignment(g.names.symbol(p.Name), strconv.Itoa(4*p.Index),
			fmt.Sprintf("%s's FP is hidden argument %d", r.Host.Name, p.Index))
	}

	g.writeCommonNames(w)
	g.writeFrameNames(w)

	if r.Kind == ir.BlockData {
		// Nothing runs, but a name in another unit's EXTERNAL statement
		// makes LINK look for this module, so the name is a global symbol
		// (section 4.1), which it can be with no code to name.
		w.GlobalAssignment(r.Name, "0", "this block data subprogram's name, for EXTERNAL statements")
	}

	// A routine of this module named in an EXTERNAL statement needs no .EXTRN, and
	// MACRO refuses one: SYMDCLEXTR before the routine, SYMDEFINMO after it (VMS 7.1,
	// testdata/ftn86).
	var externals []string

	for _, name := range r.Externals {
		if !g.defined[name] {
			externals = append(externals, name)
		}
	}

	if len(externals) > 0 {
		w.Statement("", ".EXTRN", strings.Join(externals, ","), "named in an EXTERNAL statement")
	}

	g.writeStamps(w)

	if len(g.cells()) > 0 {
		w.Blank()
		w.Statement("", ".PSECT", localPsect+alignmentName(g.localAlign), "")

		// The section goes on from the module's routine before, so an offset
		// in this one is an address's only from a boundary as strict.
		if r.Unit.LocalAlign > 2 {
			w.Statement("", ".ALIGN", alignmentName(r.Unit.LocalAlign), "the boundary of this routine's aligned records")
		}

		g.writeLocal(w)
	}

	if len(r.Data)+len(g.extra) > 0 {
		w.Blank()
		w.Statement("", ".PSECT", pdataPsect, "")
		g.writeData(w)
	}

	if r.Kind.NoCode() {
		w.Blank()
		w.Append(&g.pre)
		g.code.Write(w)

		return
	}

	// The code. The instructions were all chosen already, by g.generate in
	// Generate, and kept in g.code: only now, with the storage written, are
	// they written out. .ENTRY name,mask makes the routine's entry point, a
	// global symbol where a 16-bit register mask comes first: CALLS reads the
	// mask, saves the registers it names on the stack, and starts at the
	// instruction after it; RET restores them.
	w.Blank()
	w.Statement("", ".PSECT", codePsect, "")
	w.Append(&g.pre)

	if !r.Global() {
		// An internal procedure's entry is a local label with a register mask,
		// which CALLS reads as it does an .ENTRY's: no other module calls it.
		w.Statement(g.names.Prefix(), ".WORD", g.entryMask(), "internal procedure "+r.Local+" of "+r.Host.Name)
	} else {
		w.Statement("", ".ENTRY", r.Name+","+g.entryMask(), "")
	}

	g.writeFrame(w)
	g.writeHostBase(w)

	if len(r.Entries) > 0 {
		g.writeEntryArgs(w, r.Entries[0])
	}

	g.code.Write(w)

	for _, e := range r.Entries[min(1, len(r.Entries)):] {
		g.writeEntry(w, e)
	}

	for _, v := range r.VFEs {
		g.writeVFE(w, v)
	}
}

// writeStamps writes a module's stamp, and the stamps of the modules whose
// objects the unit needs (sema.StampName; docs/planning/PHASE-106 - Fortran 90
// modules.md, finding 9). A module's object defines its stamp, a global symbol
// of no value; a user's refers to each with .EXTRN, so LINK reports an object
// of a module compiled from another text than the user was as the stamp's
// undefined symbol. A stamp this MACRO file defines needs no .EXTRN, which
// MACRO would refuse.
func (g *routineGen) writeStamps(w *macgen.Writer) {
	u := g.r.Unit
	if u == nil {
		return
	}

	if u.Stamp != "" {
		w.GlobalAssignment(u.Stamp, "0", "this module's stamp, which its users' objects refer to")
	}

	var stamps []string

	for _, s := range u.Stamps {
		if !g.defined[s] {
			stamps = append(stamps, s)
		}
	}

	if len(stamps) > 0 {
		w.Statement("", ".EXTRN", strings.Join(stamps, ","), "the stamps of the modules used")
	}
}

// writeVFE writes the start of a FORMAT's routine for its variable format
// expressions, whose code is among the routine's blocks (ir/lowervfe.go). It
// saves the registers the one body uses, as an entry point does. Its label
// isn't global, as .ENTRY's would be: only the FORMAT's block names it. Its
// arguments are the expression's number and the AP and FP of the routine doing the
// I/O, which may be any activation of it.
func (g *routineGen) writeVFE(w *macgen.Writer, v *ir.VFERoutine) {
	w.Blank()
	w.Statement(g.names.symbol(v.Name), ".WORD", g.entryMask(), fmt.Sprintf("FORMAT %d's variable format expressions", v.Label))
	g.writeUnderflow(w)
	w.Statement("", "MOVL", "4(AP),R0", "which expression FTNRTL wants")

	if g.needsFrameBase() {
		w.Statement("", "MOVL", "12(AP),"+register(frameBaseRegister), "the FP of the routine doing the I/O, for its frame")
	}

	w.Statement("", "MOVL", "8(AP),AP", "the AP of the routine doing the I/O, for its dummy arguments")
	g.writeHostBase(w)
	w.Statement("", "CASEL", "R0,#1,#"+strconv.Itoa(len(v.Cases)-1), "")

	table := g.newLabel()
	w.LabelComment(table, "")

	for _, b := range v.Cases {
		w.Statement("", ".WORD", g.blockLabel(b)+"-"+table, "")
	}

	w.Statement("", "RET", "", "")
}

// writeEntry writes an ENTRY statement's entry point, after the routine's
// code: every entry point saves the registers the one body uses, then copies
// its arguments' addresses to where the body looks for them, and goes to the
// first executable statement after its ENTRY statement.
//
//	.ENTRY  SINH,^M<R2>
//	MOVL    4(AP),TANH.$A1          ; X is argument 1
//	BRW     TANH.$2
func (g *routineGen) writeEntry(w *macgen.Writer, e *ir.Entry) {
	w.Blank()
	w.Statement("", ".ENTRY", e.Name+","+g.entryMask(), "")
	g.writeFrame(w)
	g.writeEntryArgs(w, e)
	w.Statement("", "BRW", g.blockLabel(e.First), "")
}

// writeFrame writes the first thing every entry point does in a routine with
// AUTOMATIC variables: it reserves their area on the stack, right below FP, since
// CALLS and CALLG leave SP at FP, and RET gives it back. CALLS and CALLG also leave
// SP on a longword, and the area is a whole number of longwords, so each variable's
// boundary in the area is its boundary in memory.
func (g *routineGen) writeFrame(w *macgen.Writer) {
	g.writeUnderflow(w)

	switch {
	case g.frameSize() == 0:
	case g.r.Reentrant:
		w.Statement("", "SUBL2", "#"+strconv.Itoa(g.frameSize())+",SP", "this activation's own storage")
	default:
		w.Statement("", "SUBL2", "#"+strconv.Itoa(g.frameSize())+",SP", "the frame's AUTOMATIC variables")
	}
}

// writeHostBase loads the host's FP, in an internal procedure that reaches its
// host's frame, from its hidden last argument into hostBaseRegister.
func (g *routineGen) writeHostBase(w *macgen.Writer) {
	if g.r.HostFrame {
		w.Statement("", "MOVL", g.argumentPlace(g.r.HostFP)+","+register(hostBaseRegister),
			"the FP of "+g.r.Host.Name+", for its frame")
	}
}

// writeUnderflow writes what an entry point does under /CHECK=UNDERFLOW: it sets PSL<FU>,
// floating underflow enable, bit 6. No entry mask has a bit for it, and CALLS clears it, so
// each routine that wants it sets it, and RET puts back the caller's. Without it an underflow
// is a quiet zero.
func (g *routineGen) writeUnderflow(w *macgen.Writer) {
	if g.r.Checks.Underflow {
		w.Statement("", "BISPSW", "#^X40", "report floating underflow")
	}
}

// writeEntryArgs writes what starts an entry point's code: its number, if the
// routine's return goes by it, and its arguments' addresses copied to cells.
func (g *routineGen) writeEntryArgs(w *macgen.Writer, e *ir.Entry) {
	if c := g.r.Selector; c != nil {
		w.Statement("", "MOVL", "#"+strconv.Itoa(e.Number)+","+g.cellPlace(c), "this entry point's number")
	}

	for _, a := range e.Args {
		cell := g.cellPlace(a.Param.Through)

		if a.Param.Sym == nil || !a.Param.Sym.Optional {
			w.Statement("", "MOVL", strconv.Itoa(4*a.Index)+"(AP),"+cell, fmt.Sprintf("%s is argument %d", a.Param.Name, a.Index))

			continue
		}

		// An OPTIONAL dummy's longword may be past the end of a shorter list
		// than the dummies, which VMS's convention allows a caller; then it is
		// absent (ir/loweroptional.go).
		skip := g.newLabel()
		w.Statement("", "CLRL", cell, fmt.Sprintf("%s is argument %d, if the caller passed it", a.Param.Name, a.Index))
		w.Statement("", "CMPB", "(AP),#"+strconv.Itoa(a.Index), "")
		w.Statement("", "BLSSU", skip, "")
		w.Statement("", "MOVL", strconv.Itoa(4*a.Index)+"(AP),"+cell, "")
		w.Label(skip)
	}
}

// paramNote says which argument a symbol's offset is the place of, for its
// comment.
func (g *routineGen) paramNote(p *ir.Param) string {
	if p.Sym.Result {
		return fmt.Sprintf("%s's value goes through hidden argument %d", p.Name, p.Index)
	}

	return fmt.Sprintf("%s is argument %d", p.Name, p.Index)
}

// what a routine is, for its storage map's heading: "a subroutine", "an INTEGER
// function", "a RECURSIVE subroutine" for a reentrant one.
func (g *routineGen) what() string {
	recursive := ""
	if g.r.Reentrant {
		recursive = "RECURSIVE "
	}

	switch g.r.Kind {
	case ir.Function:
		article := "a "
		if recursive == "" && strings.ContainsAny(g.r.Unit.Result.Type.String()[:1], "AEIOU") {
			article = "an "
		}

		return article + recursive + g.r.Unit.Result.Type.String() + " function"
	case ir.Subroutine:
		return "a " + recursive + "subroutine"
	case ir.BlockData:
		return "a block data subprogram"
	case ir.Module:
		return "a module"
	}

	return "the main program"
}

// StorageMap is a routine's storage map: where each of its variables, arrays, and
// dummy arguments is, and its symbol in the MACRO file. Lines are its lines of text,
// the first its heading, which the MACRO file has as comments and a listing as they
// are, so the two say the same.
type StorageMap struct {
	Routine string
	Lines   []string
}

// path is the routine's name as the listing shows it, its unit's Path: a module
// procedure's M.P, though its global name, r.Name, may be LongName's hashed form.
func (g *routineGen) path() string {
	return g.r.Unit.Path()
}

// storageMap makes the routine's storage map's lines: its variables; what any
// other register holds; then the numbered forms of names too long for MACRO, and
// the layouts of its structures.
//
// A use-associated variable is where its module's section has it, as a COMMON
// block's variable is, and its row ends with where it came from ("from CONSTS",
// Symbol.UseText); one the unit never mentions isn't shown (Symbol.Unmentioned).
// A routine whose global name isn't its path, a module procedure's hashed name,
// says so, as does each use-associated module procedure whose global name is
// hashed, being the name the MACRO file's calls give (docs/planning/PHASE-106 -
// Fortran 90 modules.md, finding 13).
func (g *routineGen) storageMap() []string {
	type row struct{ name, typ, where, symbol, from string }

	var rows []row

	for _, p := range g.r.Params {
		where := "argument " + strconv.Itoa(p.Index)
		if p.Sym.Result {
			where = "hidden argument " + strconv.Itoa(p.Index)
		}

		if p.Through != nil {
			where = "an argument"
			if p.Sym.Result {
				where = "a hidden argument"
			}
		}

		rows = append(rows, row{p.Name, typeText(p.Sym), where, "@" + g.argumentPlace(p), ""})
	}

	for _, c := range g.r.Cells {
		switch {
		// Cells of the compiler's own aren't the program's names, whatever symbol
		// lowering gave them ($W, a WHERE mask's; $G, a value's).
		case c.Sym == nil || c.Sym.UnusedFromLibrary() || c.Sym.Unmentioned() || strings.HasPrefix(c.Sym.Name, "$"):

		case c.Register != 0:
			rows = append(rows, row{c.Sym.Name, typeText(c.Sym), register(c.Register), register(c.Register), c.Sym.UseText()})

		case c.Frame:
			rows = append(rows, row{c.Sym.Name, typeText(c.Sym),
				"FP" + strconv.Itoa(c.Offset-g.frameSize()), g.names.symbol(c.Name) + "(FP)", ""})

		default:
			section := "$LOCAL"
			if c.Common != nil {
				section = c.Common.Psect
			}

			where := section + "+" + strconv.Itoa(c.Offset)
			if described(c.Sym) {
				where = "descriptor at " + where
			}

			rows = append(rows, row{c.Sym.Name, typeText(c.Sym), where, g.names.symbol(c.Name), c.Sym.UseText()})
		}
	}

	path := g.path()
	lines := []string{"Storage map for " + path + ", " + g.what()}

	if g.r.Name != path {
		lines = append(lines, "  "+g.r.Name+" is "+path+", its global name")
	}

	if len(rows) == 0 {
		lines = append(lines, "  (no variables)")
	}

	widths := [4]int{4, 4, 5, 6}

	for _, r := range rows {
		widths[0] = max(widths[0], len(r.name))
		widths[1] = max(widths[1], len(r.typ))
		widths[2] = max(widths[2], len(r.where))
		widths[3] = max(widths[3], len(r.symbol))
	}

	for _, r := range rows {
		line := fmt.Sprintf("  %-*s  %-*s  %-*s  %s", widths[0], r.name, widths[1], r.typ, widths[2], r.where, r.symbol)
		if r.from != "" {
			line = fmt.Sprintf("%-*s  %s", 2+widths[0]+2+widths[1]+2+widths[2]+2+widths[3], line, r.from)
		}

		lines = append(lines, line)
	}

	for _, c := range g.r.Cells {
		if c.Register != 0 && c.Sym == nil {
			lines = append(lines, "  "+register(c.Register)+" is "+g.registerNote(c))
		}
	}

	for _, name := range g.names.Long() {
		lines = append(lines, "  "+g.names.symbol(name)+" is "+path+"."+name)
	}

	for _, s := range g.r.Unit.Symbols {
		if link, full := s.HashedLinkName(); link != "" && !s.Unmentioned() {
			lines = append(lines, "  "+link+" is "+full+", "+s.Name+" here")
		}
	}

	return append(lines, structureLines(g.r.Unit.Structures)...)
}

// structureLines is the layout of each of a unit's structures in its storage map:
// each field's offset in the structure, name, and type, and for a field in a union
// which map holds it.
func structureLines(list []*sema.Structure) []string {
	var lines []string

	for _, s := range list {
		header := fmt.Sprintf("  Structure %s, %d bytes", s.Display(), s.Size)

		// A derived type: Type POINT, 8 bytes, SEQUENCE. A type without
		// SEQUENCE is naturally aligned unless told otherwise, so its
		// padding shows as gaps between offsets.
		if s.Derived {
			header = fmt.Sprintf("  Type %s, %d bytes", s.Name, s.Size)
			if s.Sequence {
				header += ", SEQUENCE"
			}
		}

		lines = append(lines, header)

		width := 4
		for _, f := range s.Fields {
			width = max(width, len(f.Name))
		}

		for _, f := range s.Fields {
			text := fmt.Sprintf("    +%-5d %-*s  %s", f.Offset, width, f.Name, f.TypeText())
			if f.Union != nil {
				text += fmt.Sprintf(", map %d of the union at +%d", f.Map, f.Union.Offset)
			}

			lines = append(lines, text)
		}
	}

	return lines
}

// described reports whether the name's own storage is a descriptor of where its
// value is, not its value: an allocatable array's, an automatic object's, or an
// array pointer's.
func described(s *sema.Symbol) bool {
	return s.Allocatable || s.AutomaticObject || s.ArrayPointer()
}

// typeText is a variable's type, with an array's bounds: INTEGER,
// REAL (0:9), INTEGER (2,3), INTEGER (*), or for bounds computed when the
// program runs REAL (?,3), REAL (?:?); a pointer's INTEGER, POINTER.
func typeText(s *sema.Symbol) string {
	text := s.TypeText()

	// Its attributes: a pointer's storage is its target's address, or a
	// descriptor of it.
	for _, a := range s.Attributes() {
		text += ", " + a
	}

	if len(s.Dims) == 0 {
		return text
	}

	bounds := make([]string, len(s.Dims))

	for i, d := range s.Dims {
		if d.Deferred {
			bounds[i] = ":"

			continue
		}

		lower, upper := strconv.Itoa(d.Lower), strconv.Itoa(d.Upper)

		if d.LowerExpr != nil {
			lower = "?"
		}

		switch {
		case d.Assumed:
			upper = "*"
		case d.AssumedShape:
			upper = ""
		case d.UpperExpr != nil || d.Runtime:
			upper = "?"
		}

		if d.AssumedShape {
			if lower == "1" {
				lower = ""
			}

			bounds[i] = lower + ":"

			continue
		}

		if lower == "1" {
			bounds[i] = upper
		} else {
			bounds[i] = lower + ":" + upper
		}
	}

	return text + " (" + strings.Join(bounds, ",") + ")"
}

// cells are the routine's $LOCAL cells in order: lowering's (but for those
// in common blocks), then the code generator's own.
func (g *routineGen) cells() []*ir.Cell {
	var cells []*ir.Cell

	for _, c := range g.r.Cells {
		if c.Common == nil && !c.Frame && c.Register == 0 {
			cells = append(cells, c)
		}
	}

	for _, c := range g.spills {
		if !c.Frame {
			cells = append(cells, c)
		}
	}

	sort.SliceStable(cells, func(i, j int) bool { return cells[i].Offset < cells[j].Offset })

	return cells
}

// writeLocal writes the routine's static storage: a block of longwords
// for each variable, array, and cell, and the descriptors whose
// addresses the code stores (their other fields set here). Names that
// EQUIVALENCE overlaps are one block, labeled by the first, and the others
// symbols assigned from that label.
func (g *routineGen) writeLocal(w *macgen.Writer) {
	at := 0
	cells := g.cells()

	for i := 0; i < len(cells); i++ {
		c := cells[i]

		if c.Offset > at {
			w.Statement("", ".BLKB", strconv.Itoa(c.Offset-at), "")
		}

		label := g.names.symbol(c.Name)

		if overlap := overlapping(cells[i:]); len(overlap) > 1 {
			end := c.Offset

			for _, o := range overlap {
				end = max(end, o.Offset+o.Size)
			}

			if list := g.localInitials(c.Offset, end); len(list) > 0 {
				w.Label(label)
				writeInitials(w, list, c.Offset, end)
			} else {
				w.Statement(label, ".BLKB", strconv.Itoa(end-c.Offset), g.cellNote(c))
			}

			for _, o := range overlap[1:] {
				w.Assignment(g.names.symbol(o.Name), withOffset(label, o.Offset-c.Offset), g.cellNote(o))
			}

			i += len(overlap) - 1
			at = end

			continue
		}

		if list := g.localInitials(c.Offset, c.Offset+c.Size); len(list) > 0 {
			w.Label(label)
			writeInitials(w, list, c.Offset, c.Offset+c.Size)
		} else if c.Kind == ir.DescriptorCell {
			w.Label(label)
			note := "set when the descriptor is used"

			switch {
			case c.Dummy != "":
				note = c.Dummy + "'s bounds: set at each entry point"
			case c.Sym != nil && c.Sym.Pointer:
				note = c.Sym.Name + ": disassociated"
			case c.Sym != nil:
				note = c.Sym.Name + ": not allocated"
			}

			writeDescriptor(w, c.Desc, "0", "0", note)
		} else {
			count, unit := c.Size/4, ".BLKL"
			if c.Size%4 != 0 {
				count, unit = c.Size, ".BLKB"
			}

			w.Statement(label, unit, strconv.Itoa(count), g.cellNote(c))
		}

		at = c.Offset + c.Size
	}

	if end := g.localSize(); end > at {
		w.Statement("", ".BLKB", strconv.Itoa(end-at), "")
	}
}

// localInitials are the routine's initial values in $LOCAL from offset start
// up to end, in order of place.
func (g *routineGen) localInitials(start, end int) []*sema.Initial {
	var list []*sema.Initial

	for _, in := range g.r.Initials {
		if in.Sym.Common == nil && in.Offset >= start && in.Offset < end {
			list = append(list, in)
		}
	}

	return list
}

// overlapping is the cells, from the first of cells on, that EQUIVALENCE
// makes share storage with it or with each other; cells are in order of
// offset.
func overlapping(cells []*ir.Cell) []*ir.Cell {
	first := cells[0]
	end := first.Offset + first.Size
	n := 1

	for n < len(cells) && cells[n].Offset < end && cells[n].Sym != nil && cells[n].Sym.Equivalenced {
		end = max(end, cells[n].Offset+cells[n].Size)
		n++
	}

	return cells[:n]
}

// registerNote says what a register cell holds, for the storage map.
func (g *routineGen) registerNote(c *ir.Cell) string {
	if c.Holds != "" {
		return c.Name + ": " + c.Holds
	}

	return c.Name + ": " + g.cellNote(c)
}

// cellNote says what a cell holds, for its comment.
func (g *routineGen) cellNote(c *ir.Cell) string {
	switch c.Kind {
	case ir.VariableCell:
		return c.Sym.Name
	case ir.ArrayCell:
		return c.Sym.Name + ", " + typeText(c.Sym)
	case ir.ResultCell:
		return c.Sym.Name + ", the function's value"
	case ir.CountCell:
		return c.Loop + "'s count"
	case ir.LimitCell:
		return c.Loop + "'s limit"
	case ir.StepCell:
		return c.Loop + "'s step"
	case ir.IndexCell:
		return "an array statement's loop index"
	case ir.ArrayTempCell:
		return fmt.Sprintf("an array temporary of %d bytes, for one statement", c.Size)
	case ir.TextCell:
		return "characters, for one statement"
	case ir.ArgCell:
		return c.Dummy + "'s longword of the argument list, set at each entry point"
	case ir.LengthCell:
		return c.Dummy + "'s CHARACTER length, computed at each entry point"
	case ir.SelectorCell:
		return "the entry point the routine was called by"
	case ir.FormatCell:
		if strings.HasPrefix(c.Name, "$FKC") {
			return "the parsed form of a constant format, FTNRTL's"
		}

		return "the parsed form of FORMAT " + strings.TrimPrefix(c.Name, "$FC") + ", FTNRTL's"
	case ir.KeyListCell:
		return "the keys of an OPEN's KEY=, for FTNRTL"
	case ir.NamelistCell:
		return "NAMELIST " + c.Loop + "'s block, written whole at each use"
	case ir.DescriptorCell:
		if c.Dummy != "" {
			return c.Dummy + "'s descriptor, filled in at each entry point"
		}

		if c.Sym != nil && c.Sym.AutomaticObject && strings.HasPrefix(c.Name, "$R") {
			return "an array temporary, " + typeText(c.Sym) + ", for one statement: its descriptor"
		}

		if c.Sym != nil && c.Sym.AutomaticObject && c.Sym.Result {
			return c.Sym.Name + "'s value, " + typeText(c.Sym) + ", made on the heap at entry: its descriptor"
		}

		if c.Sym != nil && c.Sym.AutomaticObject {
			return c.Sym.Name + ", " + typeText(c.Sym) + ", automatic: its descriptor"
		}

		if c.Sym != nil && c.Sym.Allocatable && c.Sym.Name == "$G" {
			return "a function's value of run-time shape, for one statement: its descriptor"
		}

		// typeText says POINTER or ALLOCATABLE (Phase 110's listings).
		if c.Sym != nil {
			return c.Sym.Name + ", " + typeText(c.Sym) + ": its descriptor"
		}

		return "a descriptor, written whole at each use"
	}

	if strings.HasPrefix(c.Name, "$X") {
		return "a part of an expression, set aside"
	}

	if strings.HasPrefix(c.Name, "$H") {
		return "a value computed before a loop"
	}

	return "temporary"
}

// writeData writes the routine's read-only data: the longword data
// first (constants, descriptors, control blocks), then the texts, whose
// bytes would leave what follows them unaligned.
func (g *routineGen) writeData(w *macgen.Writer) {
	data := append(append([]*ir.Datum(nil), g.r.Data...), g.extra...)

	for _, d := range data {
		if d.Kind != ir.TextDatum {
			g.writeDatum(w, d)
		}
	}

	for _, d := range data {
		if d.Kind == ir.TextDatum {
			g.writeDatum(w, d)
		}
	}
}

// writeDatum writes one datum.
func (g *routineGen) writeDatum(w *macgen.Writer, d *ir.Datum) {
	label := g.names.symbol(d.Name)

	switch d.Kind {
	case ir.ConstantDatum:
		if !d.Value.T.Integer() {
			words := d.Value.Longwords()
			longs := make([]string, len(words))

			for i, l := range words {
				longs[i] = fmt.Sprintf("^X%08X", l)
			}

			w.Statement(label, ".LONG", strings.Join(longs, ","), ir.ExprText(d.Value))
		} else {
			w.Statement(label, ".LONG", strconv.Itoa(int(d.Value.Int())), "")
		}

	case ir.ArrayDatum:
		g.writeArrayDatum(w, label, d)

	case ir.TextDatum:
		pieces := asciiPieces(d.Text)
		if len(pieces) == 0 { // '': the label alone (asciiPieces)
			w.Label(label)

			break
		}

		w.Statement(label, ".ASCII", pieces[0], "")

		for _, p := range pieces[1:] {
			w.Statement("", ".ASCII", p, "")
		}

	case ir.DescriptorDatum:
		w.Label(label)

		if d.Desc.Routine != "" {
			writeDescriptor(w, d.Desc, d.Desc.Routine, "", "")

			return
		}

		if d.Desc.Class == ir.ClassZ {
			shape := "0"
			if d.Desc.Shape != nil {
				shape = g.target(d.Desc.Shape, 0)
			}

			writeDescriptor(w, d.Desc, shape, "", "a NAMELIST object's header: its entities follow")

			return
		}

		if d.Desc.Target == nil {
			// A NAMELIST header's shape: bounds and strides, no address.
			writeDescriptor(w, d.Desc, "0", "0", "a NAMELIST object's shape")

			return
		}

		pointer := g.target(d.Desc.Target, 0)
		a0 := ""

		switch {
		case d.Desc.Class == ir.ClassA:
			a0 = g.target(d.Desc.Target, -firstOffset(d.Desc))
		case d.Desc.Class == ir.ClassNCA && d.Desc.Strides != nil:
			a0 = g.target(d.Desc.Target, -d.Desc.NCAFirst())
		}

		writeDescriptor(w, d.Desc, pointer, a0, "")

	case ir.ControlDatum:
		g.writeControl(w, label, d.Control)

	case ir.FormatDatum:
		g.writeFormat(w, label, d.Format)

	case ir.NamelistDatum:
		g.writeNamelist(w, label, d.Namelist)
	}
}

// writeArrayDatum writes a numeric array constant's elements, a few to a line:
// an integer by its size (.BYTE, .WORD, .LONG), anything else as its
// longwords, as a constant's datum is.
func (g *routineGen) writeArrayDatum(w *macgen.Writer, label string, d *ir.Datum) {
	t := d.Values[0].T
	directive, perLine := ".LONG", 8

	switch {
	case t == ir.Byte:
		directive = ".BYTE"
	case t == ir.Word:
		directive = ".WORD"
	case !t.Integer():
		perLine = max(1, 8/t.Width())
	}

	for start := 0; start < len(d.Values); start += perLine {
		var items []string

		for _, c := range d.Values[start:min(start+perLine, len(d.Values))] {
			if t.Integer() {
				items = append(items, strconv.Itoa(int(c.Int())))

				continue
			}

			for _, l := range c.Longwords() {
				items = append(items, fmt.Sprintf("^X%08X", l))
			}
		}

		w.Statement(label, directive, strings.Join(items, ","), "")
		label = ""
	}

	// What follows starts on a longword again.
	if t == ir.Byte || t == ir.Word {
		w.Statement("", ".ALIGN", "LONG", "")
	}
}

// target is the address expression for the place m, moved by delta
// bytes: SQUARES.I, CALLS.M+4, FILL.$K1.
func (g *routineGen) target(m *ir.Mem, delta int) string {
	if m.Cell != nil {
		return withOffset(g.cellSymbol(m.Cell), m.Offset+delta)
	}

	return withOffset(g.names.symbol(m.Datum.Name), m.Offset+delta)
}

// firstOffset is how far an array's first element is from the element
// whose subscripts are all zero (where A0 points), in bytes.
func firstOffset(d *ir.Descriptor) int {
	first, multiplier := 0, 1

	for _, b := range d.Dims {
		first += b.Lower * multiplier
		multiplier *= b.Upper - b.Lower + 1
	}

	return first * d.Length
}

// writeDescriptor writes a descriptor's fields (the OpenVMS Calling
// Standard, chapter 7): the length, the data type and class, and the
// pointer; for an array (class A) then the scale and digits (0), the
// flags, the dimension count, the array's size in bytes, A0, a
// multiplier for each dimension (its extent, the array being stored by
// columns), and each dimension's bounds. pointer and a0 are the address
// fields' values; note is the pointer's comment.
func writeDescriptor(w *macgen.Writer, d *ir.Descriptor, pointer, a0, note string) {
	what := "DSC$K_DTYPE_" + d.DType.String() + ",DSC$K_CLASS_" + d.Class.String()
	directive := ".ADDRESS"

	if pointer == "0" {
		directive = ".LONG"
	}

	w.Statement("", ".WORD", strconv.Itoa(d.Length), "length")
	w.Statement("", ".BYTE", what, "")
	w.Statement("", directive, pointer, note)

	if d.Class == ir.ClassNCA && d.Strides != nil {
		writeStrided(w, d, directive, a0)

		return
	}

	if d.Class == ir.ClassNCA {
		writeNCA(w, d)

		return
	}

	if d.Class != ir.ClassA {
		return
	}

	w.Statement("", ".BYTE", fmt.Sprintf("0,0,^X%02X,%d", ir.ArrayFlags, len(d.Dims)),
		"scale, digits, flags, dimensions")
	w.Statement("", ".LONG", strconv.Itoa(d.Elements()*d.Length), "the array's size in bytes")
	w.Statement("", directive, a0, "A0, where the element with zero subscripts would be")

	multipliers := make([]string, len(d.Dims))
	bounds := make([]string, 0, 2*len(d.Dims))

	for i, b := range d.Dims {
		multipliers[i] = strconv.Itoa(b.Upper - b.Lower + 1)
		if b.Set {
			multipliers[i] = "0"
		}

		bounds = append(bounds, strconv.Itoa(b.Lower), strconv.Itoa(b.Upper))
	}

	w.Statement("", ".LONG", strings.Join(multipliers, ","), "multipliers")
	w.Statement("", ".LONG", strings.Join(bounds, ","), "bounds")
}

// writeNCA writes the rest of a class NCA descriptor, an allocatable array's
// before ALLOCATE fills it in: no flags, its rank, and zeros (its POINTER, before
// this, is 0 too, which says the array isn't allocated).
func writeNCA(w *macgen.Writer, d *ir.Descriptor) {
	zeros := func(n int) string {
		return strings.TrimSuffix(strings.Repeat("0,", n), ",")
	}

	w.Statement("", ".BYTE", fmt.Sprintf("0,0,0,%d", len(d.Dims)), "scale, digits, flags, dimensions")
	w.Statement("", ".LONG", "0", "the array's size in bytes")
	w.Statement("", ".LONG", "0", "A0, where the element with zero subscripts would be")
	w.Statement("", ".LONG", zeros(len(d.Dims)), "strides, in bytes")
	w.Statement("", ".LONG", zeros(2*len(d.Dims)), "bounds")
}

// writeStrided writes the rest of a class NCA descriptor whose strides the
// compiler knows (a NAMELIST entity's, ir.Descriptor.Strides): no flags, the
// rank, the size, A0, and each dimension's stride and bounds.
func writeStrided(w *macgen.Writer, d *ir.Descriptor, directive, a0 string) {
	strides := make([]string, len(d.Dims))
	bounds := make([]string, 0, 2*len(d.Dims))

	for i, b := range d.Dims {
		strides[i] = strconv.Itoa(d.Strides[i])
		bounds = append(bounds, strconv.Itoa(b.Lower), strconv.Itoa(b.Upper))
	}

	w.Statement("", ".BYTE", fmt.Sprintf("0,0,0,%d", len(d.Dims)), "scale, digits, flags, dimensions")
	w.Statement("", ".LONG", strconv.Itoa(d.Elements()*d.Length), "the elements' size in bytes")
	w.Statement("", directive, a0, "A0, where the element with zero subscripts would be")
	w.Statement("", ".LONG", strings.Join(strides, ","), "strides, in bytes")
	w.Statement("", ".LONG", strings.Join(bounds, ","), "bounds")
}

// The I/O control block's layout (Decision 12 of docs/planning/PHASE-74 -
// FORTRAN plan.md; FTNRTL reads it, mar/ftn_statement.mar): a word of its
// size in bytes, a word of flags saying which of the statement's optional
// parts it has (ir.ControlErr and the others), and a longword not used
// yet, 0.
const controlSize = 8

// writeControl writes an I/O statement's control block.
func (g *routineGen) writeControl(w *macgen.Writer, label string, c *ir.Control) {
	flags := "none"
	if c.Flags != 0 {
		flags = strings.TrimSpace(ir.ControlText(c.Flags))
	}

	w.Statement(label, ".WORD", strconv.Itoa(controlSize), "an I/O statement's control block: its size")
	w.Statement("", ".WORD", fmt.Sprintf("^X%04X", c.Flags), "flags: "+flags)
	w.Statement("", ".LONG", "0", "(not used yet)")
}

// writeFormat writes a FORMAT statement's block (FTNRTL's layout,
// mar/ftn_statement.mar): the address of the cell where FTNRTL keeps the
// parsed form, the text's length and a word of flags, and the text's address;
// and with flag bit 0, the address of the routine for its variable format
// expressions.
func (g *routineGen) writeFormat(w *macgen.Writer, label string, f *ir.FormatBlock) {
	what := fmt.Sprintf("FORMAT %d's block", f.Label)
	if f.Label == 0 {
		what = "a constant format's block"
	}

	w.Statement(label, ".ADDRESS", g.names.symbol(f.Cache.Name), what+": its parsed form's cell")
	w.Statement("", ".WORD", strconv.Itoa(len(f.Text.Text)), "the text's length")

	if f.VFE == nil {
		w.Statement("", ".WORD", "0", "flags")
		w.Statement("", ".ADDRESS", g.names.symbol(f.Text.Name), "the text")

		return
	}

	w.Statement("", ".WORD", "1", "flags: it has variable format expressions")
	w.Statement("", ".ADDRESS", g.names.symbol(f.Text.Name), "the text")
	w.Statement("", ".ADDRESS", g.names.symbol(f.VFE.Name), "their routine")
}

// writeNamelist writes a NAMELIST group's block (FTNRTL's layout,
// mar/ftn_statement.mar, which is VMS's): the address of the group's name,
// a counted string, the number of entities, and for each the address of
// its name and of its descriptor.
func (g *routineGen) writeNamelist(w *macgen.Writer, label string, n *ir.NamelistBlock) {
	w.Statement(label, ".ADDRESS", g.names.symbol(n.Name.Name), "NAMELIST /"+n.Group+"/'s block: its name")
	w.Statement("", ".LONG", strconv.Itoa(len(n.Entities)), "its entities")

	for _, e := range n.Entities {
		w.Statement("", ".ADDRESS", g.names.symbol(e.Name.Name)+","+g.names.symbol(e.Desc.Name), e.Name.Text[1:])
	}
}

// asciiPieces is a text as .ASCII operands, each short enough for a
// line: runs of printing characters between delimiters (a character the
// run doesn't hold), and any other character as its code in angle
// brackets: /IT'S/<9>/DONE/. An empty text is no pieces: MACRO refuses a
// .ASCII with no operand (DIRSYNX, as VMS 7.1's MACRO showed), so a caller
// writes no .ASCII for it.
func asciiPieces(text string) []string {
	const perLine = 64

	var (
		pieces []string
		b      strings.Builder
		run    []byte
	)

	flushRun := func() {
		if len(run) == 0 {
			return
		}

		if d := delimiter(string(run)); d != "" {
			b.WriteString(d + string(run) + d)
		} else {
			for _, c := range run {
				b.WriteString("<" + strconv.Itoa(int(c)) + ">")
			}
		}

		run = run[:0]
	}

	for i := 0; i < len(text); i++ {
		c := text[i]

		if c >= ' ' && c <= '~' {
			run = append(run, c)
		} else {
			flushRun()
			b.WriteString("<" + strconv.Itoa(int(c)) + ">")
		}

		if len(run)+b.Len() >= perLine {
			flushRun()
			pieces = append(pieces, b.String())
			b.Reset()
		}
	}

	flushRun()

	if b.Len() > 0 {
		pieces = append(pieces, b.String())
	}

	return pieces
}

// delimiter is a delimiter for a .ASCII string of the text: the first
// of MACRO's usual ones the text doesn't hold, or "" if it holds them
// all.
func delimiter(text string) string {
	for _, d := range []string{"/", "\"", "|", "!", "#", "%", "&", "*", "+", "?", "@", "^", "~", "`", "{", "}"} {
		if !strings.Contains(text, d) {
			return d
		}
	}

	return ""
}

// withOffset is sym+offset as MACRO writes it: SQUARES.A, SQUARES.A+8,
// SQUARES.A-4.
func withOffset(sym string, offset int) string {
	switch {
	case offset > 0:
		return sym + "+" + strconv.Itoa(offset)
	case offset < 0:
		return sym + "-" + strconv.Itoa(-offset)
	}

	return sym
}
