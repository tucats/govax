package ir

import (
	"fmt"

	"github.com/tucats/govax/internal/pli/sema"
)

// Conditions (docs/planning/PHASE-127 - PLI conditions.md, Part A's A.5).
//
// A block whose statements include ON has PLIGRTL's condition handler
// at 0(FP), where VMS looks for a frame's handler, and an ON-unit table at
// the top of its frame, which the handler reads:
//
//	-4(FP)                   the number of cells, n
//	-4-16n(FP) + 16k         cell k: the condition's number (0, empty),
//	                         the file's cell or VAXCONDITION's value, the
//	                         ON-unit routine's address, a longword reserved
//
// Each ON statement of the block has its own cell. The entry code puts the
// handler and the count in and empties every cell; an ON statement calls
// PLIG$ON, which empties any other cell of the block for the same
// condition and fills its own; REVERT calls PLIG$REVERT, which empties the
// cell for the condition. When the block's activation ends, its frame and
// its ON-units go with it. A SIGNAL statement calls LIB$SIGNAL with the
// condition's value.

// PLIGRTL's condition routines (PLIRTL_CONDITION.MAR).
const (
	Handler     = "PLIG$HANDLER"
	MainHandler = "PLIG$MAIN_HANDLER"
	FinishRtn   = "PLIG$FINISH"
	OnRtn       = "PLIG$ON"
	RevertRtn   = "PLIG$REVERT"
	SignalRtn   = "LIB$SIGNAL"

	ResignalRtn = "PLIG$RESIGNAL"
	OncodeRtn   = "PLIG$ONCODE"
	OnfileRtn   = "PLIG$ONFILE"
	OnkeyRtn    = "PLIG$ONKEY"

	// IBM's, govax extensions: PLIG$ONSOURCE and PLIG$ONCHAR(argument
	// list, string, length), and PLIG$SET_ONSOURCE and
	// PLIG$SET_ONCHAR(argument list, value).
	OnsourceRtn    = "PLIG$ONSOURCE"
	OncharRtn      = "PLIG$ONCHAR"
	SetOnsourceRtn = "PLIG$SET_ONSOURCE"
	SetOncharRtn   = "PLIG$SET_ONCHAR"

	// DatafieldRtn is DATAFIELD()'s (PHASE-134), the bad assignment's
	// text that raised NAME.
	DatafieldRtn = "PLIG$DATAFIELD"
)

// signalFromStatement is the flags longword of a file condition's signal
// that a SIGNAL statement made, not the run-time library: ONFILE is then
// the null string (19.2).
const signalFromStatement = 1

// establish makes a block's ON-unit table and puts its condition handler
// at 0(FP): at the routine's start, and at each entry point's.
func (l *lowerer) establish(b *sema.Block) {
	if b.OnTableSize() == 0 {
		return
	}

	if l.r.OnTable == nil {
		size := b.OnTableSize()
		l.r.OnTable = &Slot{Name: "$ONTABLE", Kind: Control, Offset: -size, Size: size, Note: "the ON-unit table: its cells, then their count", Routine: l.r}
		l.r.Slots = append(l.r.Slots, l.r.OnTable)
	}

	table := l.r.OnTable

	handler := Handler
	if b.Main {
		handler = MainHandler
	}

	l.add(&SetHandler{Routine: handler})
	l.add(&Assign{To: Mem{Slot: table, Offset: table.Size - 4}, Value: &Const{Value: int64(b.OnCells), W: Long}})

	for k := range b.OnCells {
		l.add(&Assign{To: Mem{Slot: table, Offset: k * sema.OnCellSize}, Value: &Const{Value: 0, W: Long}})
	}
}

// on lowers an ON statement: its ON-unit's routine, made here (a nested
// block, its static link the establishing block's frame, which the handler
// passes it), and PLIG$ON(cell, condition, qualifier, ON-unit).
func (l *lowerer) on(s *sema.On) {
	r := lowerBlock(l.ctx, s.Unit, l.r, nestedName(l.r.Name, s.Unit))

	l.add(&Call{Routine: OnRtn, Args: []Value{
		&Const{Value: int64(s.Cell), W: Long},
		&Const{Value: int64(s.Cond.Code), W: Long},
		l.qualifier(s.Cond),
		&GlobalAddr{Name: r.Name},
	}})
}

// revert lowers a REVERT statement: PLIG$REVERT(condition, qualifier).
func (l *lowerer) revert(s *sema.Revert) {
	l.add(&Call{Routine: RevertRtn, Args: []Value{
		&Const{Value: int64(s.Cond.Code), W: Long},
		l.qualifier(s.Cond),
	}})
}

// signal lowers a SIGNAL statement: LIB$SIGNAL of VAXCONDITION's value, or
// of the condition's own (sema's SignalValue). A file's condition has four
// arguments after its value, as PLIGRTL's own signals of it will
// (Phase 128's PLIG$SIGNAL_FILE): the file's name, a class S descriptor
// for the message's !AS and ONFILE; the file's cell, which the handler
// matches with an ON-unit's; the flags, 1 for a SIGNAL statement (ONFILE
// and ONKEY are then the null string, 19.2); and the key's descriptor,
// for ONKEY, 0 for none.
// fileSignalArgs is how many arguments a file's condition's signal has
// after its $FAO count, which is this: the file's name's length and
// address (the !AD of VMS's PLIMSG texts, which $PUTMSG formats), its
// descriptor, the file's cell, flags, and the key (PLIGRTL's
// PLIRTL_CONDITION's S_ fields).
const fileSignalArgs = 6

func (l *lowerer) signal(s *sema.Signal) {
	c := s.Cond

	var args []Value

	switch {
	case c.Code == sema.CondVax:
		args = []Value{l.long(c.Value)}
	case c.FileVar != nil:
		// A FILE VARIABLE's file: its block, read now, and its name, the
		// counted string 12 bytes in (fileCell's layout), described.
		block := l.temporary(Temporary, 4, "a condition's file, its block")
		l.add(&Assign{To: Mem{Slot: block}, Value: l.long(c.FileVar)})

		d := Descriptor{Class: ClassS, Dtype: DtypeT}
		proto := l.descriptor(d)
		name := l.temporary(DescriptorSlot, d.Size(), "a condition's file's name, described")
		l.add(&Move{To: Text{At: Mem{Slot: name}, Length: d.Size()}, From: Text{At: Mem{Datum: proto}, Length: d.Size()}})
		l.add(&Assign{To: Mem{Slot: name, Offset: 4}, Value: &Op{Kind: Add,
			Left: &Load{From: Mem{Slot: block}, W: Long}, Right: &Const{Value: fileName + 1, W: Long}}})
		l.add(&Assign{To: Mem{Slot: name}, Value: &Convert{To: Word,
			From: &Field{At: Mem{Slot: block, Deferred: true, Offset: fileName}, Size: &Const{Value: 8, W: Long}}}})

		args = []Value{
			&Symbolic{Name: c.Code.SignalValue(), W: Long},
			&Const{Value: fileSignalArgs, W: Long},
			&Convert{To: Long, From: &Load{From: Mem{Slot: name}, W: Word}},
			&Load{From: Mem{Slot: name, Offset: 4}, W: Long},
			&Addr{Of: Mem{Slot: name}},
			&Load{From: Mem{Slot: block}, W: Long},
			&Const{Value: signalFromStatement, W: Long},
			&Const{Value: 0, W: Long},
		}
	case c.File != nil:
		text := l.text(c.File.Name)
		name := l.descriptor(Descriptor{Class: ClassS, Dtype: DtypeT, Length: len(c.File.Name), Points: text})
		args = []Value{
			&Symbolic{Name: c.Code.SignalValue(), W: Long},
			&Const{Value: fileSignalArgs, W: Long},
			&Const{Value: int64(len(c.File.Name)), W: Long},
			&Addr{Of: Mem{Datum: text}},
			&Addr{Of: Mem{Datum: name}},
			&Addr{Of: Mem{Static: l.statics.fileCell(c.File)}},
			&Const{Value: signalFromStatement, W: Long},
			&Const{Value: 0, W: Long},
		}
	default:
		args = []Value{&Symbolic{Name: c.Code.SignalValue(), W: Long}}
	}

	l.add(&Call{Routine: SignalRtn, Args: args})
}

// qualifier is what an ON-unit cell's second longword holds for a
// condition: its file's cell's address, VAXCONDITION's value, or 0.
func (l *lowerer) qualifier(c *sema.Condition) Value {
	switch {
	case c.File != nil:
		return &Addr{Of: Mem{Static: l.statics.fileCell(c.File)}}
	case c.FileVar != nil:
		return l.long(c.FileVar)
	case c.Value != nil:
		return l.long(c.Value)
	}

	return &Const{Value: 0, W: Long}
}

// fileCell is a file constant's block (PHASE-119's Decision 12, made
// concrete by PHASE-128's A.2): an EXTERNAL one's is its own program
// section, named for the file, overlaid by every module that names it, as
// an EXTERNAL variable's is; an INTERNAL one's is in $DATA. Its first
// longword, the cell, holds the address of PLIGRTL's file control
// block once the file is first opened; its address is the file's identity,
// which a FILE value holds and a file condition's ON-unit is matched by.
// The rest is the file's description, which PLIGRTL opens it by
// (PLIRTL_FILE.MAR's FB_ fields): its declared attributes, its ENVIRONMENT
// flags, its name as a counted string of at most 31 characters, and
// DEFAULT_FILE_NAME's text as another, if it has one.
func (s *statics) fileCell(file *sema.Symbol) *Static {
	// An EXTERNAL file's block is one for every declaration of its name;
	// an INTERNAL one's is its declaration's own, even where an EXTERNAL
	// file has the name (another procedure's).
	key := "file " + file.Name
	if !file.External && !file.Contextual {
		key = fmt.Sprintf("file %s %p", file.Name, file)
	}

	if st := s.byName[key]; st != nil {
		return st
	}

	d := file.Description()
	name := file.Name

	if len(name) > sema.MaxFileName {
		name = name[:sema.MaxFileName]
	}

	pieces := []Piece{
		{Offset: fileAttrs, Kind: IntPiece, Size: 4, Value: int64(d.Attrs)},
		{Offset: fileEnv, Kind: IntPiece, Size: 4, Value: int64(d.Env)},
		{Offset: fileName, Kind: IntPiece, Size: 1, Value: int64(len(name))},
		{Offset: fileName + 1, Kind: TextPiece, Size: len(name), Text: name},
	}
	size := fileDefaultName

	if d.Env&sema.EnvDefaultName != 0 {
		text := d.DefaultName
		if len(text) > 255 {
			text = text[:255]
		}

		pieces = append(pieces,
			Piece{Offset: fileDefaultName, Kind: IntPiece, Size: 1, Value: int64(len(text))},
			Piece{Offset: fileDefaultName + 1, Kind: TextPiece, Size: len(text), Text: text})
		size += 1 + len(text)
	}

	if len(file.FileEnv) > 0 {
		// The declaration's ENVIRONMENT list (PHASE-129's A.8), after the
		// name and DEFAULT_FILE_NAME, on a longword: each option a
		// longword of its number and its value's; a protection constant
		// its number plus envInline, then its length and characters; a
		// variable its address; then a longword 0.
		pieces[1].Value |= sema.EnvList
		size = (size + 3) &^ 3

		long := func(v int64) {
			pieces = append(pieces, Piece{Offset: size, Kind: IntPiece, Size: 4, Value: v})
			size += 4
		}

		for _, v := range file.FileEnv {
			switch {
			case v.Kind == sema.EnvProt:
				long(int64(v.Code) | envInline)
				long(int64(len(v.Text)))
				pieces = append(pieces, Piece{Offset: size, Kind: TextPiece, Size: len(v.Text), Text: v.Text})
				size += (len(v.Text) + 3) &^ 3
			case v.Var != nil:
				long(int64(v.Code))
				ref, _ := v.Var.(*sema.Ref)
				pieces = append(pieces, Piece{Offset: size, Kind: AddrPiece, Size: 4, Ref: s.bySym[ref.Sym]})
				size += 4
			default:
				long(int64(v.Code))
				long(v.Int)
			}
		}

		long(0)
	}

	st := &Static{
		Name:   file.Name,
		Home:   sema.ExternalHome,
		Psect:  file.Name,
		Size:   (size + 3) &^ 3,
		Align:  4,
		Sym:    file,
		Note:   "the file " + file.Name + "'s block: its control block's address, then its description",
		Pieces: pieces,
	}

	if !file.External && !file.Contextual {
		st.Prefix, st.Home, st.Psect = FilePrefix, sema.StaticHome, "$DATA"
	}

	s.byName[key] = st
	s.prog.Statics = append(s.prog.Statics, st)

	return st
}

// A file's block's fields (fileCell), which PLIRTL_FILE.MAR's FB_ fields
// match.
const (
	// envInline, added to an ENVIRONMENT option's number in a declaration's
	// list, says its value follows as a counted string.
	envInline = 0x100

	fileAttrs       = 4  // the declared attributes (sema's File bits)
	fileEnv         = 8  // the ENVIRONMENT flags (sema's Env bits)
	fileName        = 12 // the name, a counted string of up to 31
	fileDefaultName = 44 // DEFAULT_FILE_NAME's text, a counted string
)

// onArgs is the argument list of the ON-unit the block being lowered is
// in (itself, or a begin block in it): the handler's, whose second and
// third longwords are the signal and mechanism arrays' addresses, saved
// in the ON-unit's frame at its entry and reached through the static
// links. Sema makes the condition built-ins only inside an ON-unit.
func (l *lowerer) onArgs() Value {
	r := l.r
	for !r.OnUnit {
		r = r.Parent
	}

	return &Load{From: Mem{Slot: r.ArgList, Frame: l.frameOf(r)}, W: Long}
}

// conditionCell is a programmer-named condition's datum (sema.CondConst):
// a quadword in a psect of its own, overlaid by name in every module, so
// its address, the condition's value, is the program's one for the name.
// The psect is named CND$ and the name, cut to 31 characters, apart from a
// variable's or a file's of the name.
func (s *statics) conditionCell(cond *sema.Symbol) *Static {
	key := "condition " + cond.Name
	if st := s.byName[key]; st != nil {
		return st
	}

	psect := "CND$" + cond.Name
	if len(psect) > 31 {
		psect = psect[:31]
	}

	st := &Static{
		Name:  psect,
		Home:  sema.ExternalHome,
		Psect: psect,
		Size:  8,
		Align: 8,
		Sym:   cond,
		Note:  "the condition " + cond.Name + ": its value is this quadword's address",
	}

	s.byName[key] = st
	s.prog.Statics = append(s.prog.Statics, st)

	return st
}
