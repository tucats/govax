package asm

import (
	"fmt"
	"sort"
	"time"

	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/vmserrors"
)

// ObjectOptions are the parts of an object module that don't come from
// the source.
type ObjectOptions struct {
	// Created is the module's creation time; the zero time means now.
	Created time.Time
	// Language is the LNM header's text, naming the language processor;
	// "" means "GOVAX MACRO".
	Language string
	// Source, when not "", is the SRC header's text. Real MACRO puts its
	// command line there.
	Source string
	// SourceFile is what the debugger records' source correlation says
	// of the source file (its specification, date, size, and format);
	// nil leaves them empty.
	SourceFile *obj.SourceFile
	// SourceFiles, for MACRO A+B (SetFileLines), are each joined file's,
	// in place of SourceFile: each is declared where its code starts.
	SourceFiles []obj.SourceFile
}

// noTitleText is the title header record's text for a module with no
// .TITLE.
const noTitleText = "\x01 "

// defaultLanguage names the language processor when ObjectOptions doesn't.
const defaultLanguage = "GOVAX MACRO"

// Object returns the object module for a finished MACRO-dialect assembly
// (see Assemble). It writes the records real MACRO writes, in the same
// order (docs/planning/PHASE-27 - MACRO32 objects.md, subtask 3's log): the
// headers, then a GSD of every global symbol but the entry points, then each
// psect's definition and contents in source order, with each entry point's EPM
// where its mask is stored, then the end of module record. With traceback (the
// default, .ENABLE TRACEBACK), traceback records go after the headers and
// before the end of module record (see traceback). With debugger records
// (.ENABLE DEBUG, debug.go), the line-number table's DBG records go out
// among the TIR records as the code they describe does, and, with
// traceback too, the symbol records after the routine begin records.
func (a *Assembler) Object(opts ObjectOptions) (*obj.Module, error) {
	if a.dialect != DialectMACRO {
		return nil, vmserrors.New(vmserrors.GOVAX_INTERNAL, "Object needs the MACRO dialect")
	}

	pass := StartPhase()
	defer func() { a.phases[phasePass2] = a.phases[phasePass2].add(pass.Elapsed()) }()

	name, title := a.Title()

	b := &obj.Builder{
		Name:     name,
		Version:  a.Ident(),
		Language: opts.Language,
		Created:  opts.Created,
		Source:   opts.Source,
		Title:    title,
	}

	if b.Language == "" {
		b.Language = defaultLanguage
	}

	// With no .TITLE at all, or one with no text after the module's name,
	// real MACRO still writes a title header record, of "\x01 ", whether or
	// not a .SBTTL came first (testdata/mar/round: NOTITLE, NOTITLE2, and
	// NOTITLE3; testdata/dbg85: DBG85M).
	if b.Title == "" {
		b.Title = noTitleText
	}

	if b.Created.IsZero() {
		b.Created = time.Now()
	}

	// An assembly with errors still has its object, as VMS's MACRO writes
	// one, its end record saying so (testdata/tir111's TIRR and TIRX), which
	// LINK then refuses, LINK-E-ERRORS (Phase 113, subtask 5).
	switch {
	case len(a.errs) > 0:
		b.Severity = obj.SeverityError
	case len(a.warnings) > 0:
		b.Severity = obj.SeverityWarning
	default:
		b.Severity = obj.SeveritySuccess
	}

	traceback := a.enabled&enableTraceback != 0
	if traceback {
		if err := b.Traceback(obj.DSTModuleBeginRecord(name)); err != nil {
			return nil, err
		}
	}

	a.globalSymbols(b)
	b.Break()

	e := emitter{a: a, b: b, relocs: map[relocKey]relocation{}, defined: map[*section]bool{}}

	if a.debugSeen {
		e.rows = a.lineRows()
		if len(e.rows) > 0 {
			src := obj.SourceFile{Format: obj.RecordFormatStreamLF}
			if opts.SourceFile != nil {
				src = *opts.SourceFile
			}

			if len(a.fileCounts) > 1 && len(opts.SourceFiles) == len(a.fileCounts) {
				e.files = opts.SourceFiles
				src = e.files[0]
			}

			e.lines = obj.NewLineTable(obj.DSTSourceFileRecord(src))
		}
	}

	for _, r := range a.relocs {
		e.relocs[relocKey{r.sect, r.offset, r.sect.storedBy(r.offset, r.stmt)}] = r
	}

	for i, ev := range a.events {
		e.index = i

		if err := e.event(ev); err != nil {
			return nil, err
		}
	}

	e.flushAbsStart(false)
	e.finishLines()

	if len(e.relocs) > 0 {
		return nil, vmserrors.New(vmserrors.GOVAX_INTERNAL, fmt.Sprintf("%d relocations outside any stored data", len(e.relocs)))
	}

	if a.entrySeen {
		psect := uint16(0)
		if a.entrySect != nil {
			psect = uint16(a.entrySect.index)
		}

		b.SetTransfer(psect, a.entryAddr, false)
	}

	// Real MACRO writes nothing for an absolute psect but symbol values,
	// and that holds for the end of the module too: when assembly ends
	// in a named absolute psect, the object has no closing traceback
	// record, neither the psects' records nor the module end
	// (testdata/mar211's fixture F).
	if traceback && !e.endsInAbsolutePsect() {
		if err := a.traceback(b); err != nil {
			return nil, err
		}
	}

	// Real MACRO's count leaves one record out: in every listing and
	// object pair in testdata (75 of them), it is one less than the
	// records the object holds, each with a SRC header. Taken to be that
	// header, which an object without Source lacks (unconfirmed).
	m, err := b.Build()
	if m != nil {
		a.objectRecords = len(m.Records)
		if opts.Source != "" {
			a.objectRecords--
		}
	}

	return m, err
}

// endsInAbsolutePsect reports whether the last .PSECT directive of the
// module named an absolute psect other than .  ABS  ., so that assembly
// ended there.
func (e *emitter) endsInAbsolutePsect() bool {
	return e.sect != nil && !e.sect.relocatable && e.sect.index != 0
}

// traceback adds the traceback records real MACRO writes at the end of a
// module (docs/planning/PHASE-29 - MACRO 32 listings.md, subtask 10): a TBT
// record of routine begin records, one for each .ENTRY or label on a register mask in name order,
// then one of psect records, one for each relocatable psect in psect number
// order (none for an absolute psect, named or not: psects.obj's OFFSETS), and
// the module end record. (The module begin record is written after the
// headers.)
func (a *Assembler) traceback(b *obj.Builder) error {
	var entries []*symbol

	for _, s := range a.symbols.byName {
		if s.flags&(SymEntry|SymMaskRoutine) != 0 && s.defined() && s.sect != nil {
			entries = append(entries, s)
		}
	}

	sort.Slice(entries, func(i, j int) bool { return entries[i].name < entries[j].name })

	// With debugger records, each psect whose code begins with no
	// .ENTRY has a routine with no name, which sorts first (debug.go).
	routines := make([]obj.DSTRecord, 0, len(a.noCallRoutines()))

	for _, s := range a.noCallRoutines() {
		routines = append(routines, obj.DSTNoCallRoutineRecord("", uint16(s.index), 0))
	}

	for _, s := range entries {
		routines = append(routines, obj.DSTRoutineBeginRecord(a.routineName(s.name), uint16(s.sect.index), s.value))
	}

	// A PL/I program's code expanded in line (compilerline.go).
	routines = append(routines, a.inlineRecords()...)

	if len(routines) > 0 {
		if err := b.Traceback(routines...); err != nil {
			return err
		}
	}

	// The debugger's symbol records, which real MACRO writes only with
	// traceback (the probe's TRDBGSYM, /DEBUG=SYMBOLS, has none).
	if a.debugSeen {
		if syms := a.debugSymbols(); len(syms) > 0 {
			if err := b.Debug(syms...); err != nil {
				return err
			}
		}
	}

	// A compiled program's line-number table (compilerline.go).
	if lines := a.compilerLineRecords(); len(lines) > 0 {
		if err := b.Traceback(lines...); err != nil {
			return err
		}
	}

	var psects []obj.DSTRecord

	for _, s := range a.sections {
		if s.relocatable {
			psects = append(psects, obj.DSTPsectRecord(s.name, uint16(s.index), s.hi))
		}
	}

	return b.Traceback(append(psects, obj.DSTModuleEndRecord())...)
}

// globalSymbols adds a GSD of the module's global symbols, sorted by
// name, as real MACRO writes it before anything else: each external
// reference, and each global definition but an entry point's, whose EPM
// goes where its mask is stored. Real MACRO flags every reference REL.
func (a *Assembler) globalSymbols(b *obj.Builder) {
	names := make([]string, 0, len(a.symbols.byName))
	for name := range a.symbols.byName {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		s := a.symbols.byName[name]

		var flags uint16
		if s.flags&SymWeak != 0 {
			flags |= obj.SymWEAK
		}

		switch {
		// A local label never defined has no symbol record: only the
		// commands that use it name it (lostLocalName).
		case s.flags&SymLostLocal != 0:

		case s.flags&SymExternal != 0:
			b.AddSymbol(obj.Symbol{Type: obj.GSDSymbol, Flags: flags | obj.SymREL, Name: name})

		case s.flags&SymGlobal != 0 && s.flags&SymEntry == 0 && s.defined():
			sym := obj.Symbol{Type: obj.GSDSymbol, Flags: flags | obj.SymDEF, Value: s.value, Name: name}

			switch {
			case s.sect != nil:
				sym.Flags |= obj.SymREL
				sym.Psect = uint16(s.sect.index)
			case s.absSect != nil:
				sym.Psect = uint16(s.absSect.index)
			}

			b.AddSymbol(sym)
		}
	}
}

// relocKey locates a relocation: its psect, its field's offset, and the
// output event that stored the field (see overwrite.go).
type relocKey struct {
	sect   *section
	offset uint32
	event  int
}

// emitter replays a MACRO-dialect assembly's output events into an
// object module builder.
type emitter struct {
	a      *Assembler
	b      *obj.Builder
	relocs map[relocKey]relocation
	// index is the event being written, an index in Assembler.events.
	index int
	// defined holds the psects the object has defined so far.
	defined map[*section]bool
	// sect and loc are the linker's location as the TIR commands so far
	// leave it.
	sect *section
	loc  uint32
	// absStart is set while the location in .  ABS  ., where assembly
	// starts, is still to be set (see flushAbsStart).
	absStart bool
	// started is set once the location has been set for the first
	// time, at the start of assembly or after it.
	started bool
	// rows are the line-number table's rows (debug.go), nextRow the
	// first whose code isn't written yet, and lines packs the table, or
	// is nil for none.
	rows    []lineRow
	nextRow int
	lines   *obj.LineTable
	// files are MACRO A+B's source files (ObjectOptions.SourceFiles), or
	// nil for one, and file the one the table is in.
	files []obj.SourceFile
	file  int
}

// lineAt adds the line-number table's commands for each row whose code
// starts at p in s, as that code is about to be written: real MACRO
// fills its DBG records with the table as it writes the code, and a DBG
// record it fills goes out ahead of the TIR record it's filling.
func (e *emitter) lineAt(s *section, p uint32) {
	for e.lines != nil && e.nextRow < len(e.rows) && e.rows[e.nextRow].sect == s && e.rows[e.nextRow].loc == p {
		e.addLineCommands()
	}
}

// addLineCommands adds the next row's commands.
func (e *emitter) addLineCommands() {
	if e.files != nil {
		file, _ := e.a.fileOf(e.rows[e.nextRow].line)
		e.toFile(file)
	}

	for _, cmd := range lineCommands(e.rows, e.nextRow) {
		for _, rec := range e.lines.Add(cmd) {
			e.b.Insert(rec)
		}
	}

	e.nextRow++
}

// toFile moves the source correlation on to file, one of MACRO A+B's files,
// through each file before it: each one's record gives the last's lines and
// declares the next.
func (e *emitter) toFile(file int) {
	for e.file < file {
		rec := obj.DSTNextSourceFileRecord(e.a.fileCounts[e.file], e.files[e.file+1], e.file+2)

		for _, r := range e.lines.Source(rec) {
			e.b.Insert(r)
		}

		e.file++
	}
}

// finishLines ends the line-number table once the code is written: any
// rows whose code wasn't (none should be left), then the line count
// and the last segment's end.
func (e *emitter) finishLines() {
	if e.lines == nil {
		return
	}

	for e.nextRow < len(e.rows) {
		e.addLineCommands()
	}

	last := e.rows[len(e.rows)-1]
	lines := e.a.fileLines

	if e.files != nil {
		e.toFile(len(e.files) - 1)
		lines = e.a.fileCounts[e.file]
	}

	for _, rec := range e.lines.Finish(lines, obj.LineEnd(last.size)) {
		e.b.Insert(rec)
	}
}

// flushAbsStart sets the location in .  ABS  . for the start of assembly,
// or a return there, if that's still to do, unless skip. Real MACRO sets it except when code
// or data before any .PSECT moves assembly into . BLANK . first
// (docs/planning/PHASE-27 - MACRO32 objects.md, subtask 11's log).
func (e *emitter) flushAbsStart(skip bool) {
	if !e.absStart {
		return
	}

	e.absStart = false
	e.started = true

	if !skip {
		e.b.Emit(stackPsect(0, 0, false), obj.Command{Op: opSetRelocBase})
	}
}

// blankStart handles a .PSECT directive with no name that comes before
// anything else has set the location. Real MACRO defines . BLANK . and
// then sets the location in it twice, where a named .PSECT first has the
// location set in .  ABS  . and then in the named psect
// (testdata/mar211's fixture E). It is as if the start of assembly set
// the location in the psect where code would go, which has no number
// until it is defined: psect 0 before that, and . BLANK .'s own after.
// It reports whether ev was such a directive; the switch itself then
// sets the location a second time.
func (e *emitter) blankStart(ev outEvent) (bool, error) {
	if ev.kind != evSwitch || ev.implicit || !e.absStart || e.started || ev.sect.name != blankPsect {
		return false, nil
	}

	if !e.defined[ev.sect] {
		if err := e.definePsect(ev.sect); err != nil {
			return false, err
		}
	}

	e.absStart = false
	e.started = true
	e.b.Emit(stackPsect(ev.sect.index, 0, false), obj.Command{Op: opSetRelocBase})

	return true, nil
}

// Real MACRO writes no TIR commands for an absolute psect, other than
// setting the location in .  ABS  . at the start, and on a return there:
// its offsets are only symbol values (docs/planning/PHASE-27 - MACRO32
// objects.md, subtask 11's log).
func (e *emitter) event(ev outEvent) error {
	if _, err := e.blankStart(ev); err != nil {
		return err
	}

	if ev.kind != evSwitch || e.sect != nil {
		e.flushAbsStart(ev.kind == evSwitch && ev.implicit)
	}

	switch ev.kind {
	case evSwitch:
		if !e.defined[ev.sect] {
			if err := e.definePsect(ev.sect); err != nil {
				return err
			}
		}

		switch {
		case ev.sect.index == 0:
			// The start of assembly, or a return to .  ABS . (a
			// .RESTORE at the end of $RMSDEF, say): real MACRO
			// sets the location there as at the start
			// (testdata/mar/macros/vax/rmscopy.obj, after $RMSDEF).
			// See flushAbsStart.
			e.absStart = true
			e.sect, e.loc = ev.sect, ev.offset

		case ev.sect.relocatable:
			e.setLocation(ev.sect, ev.offset)

		default:
			e.sect, e.loc = ev.sect, ev.offset
		}

	case evSet:
		// ". =" moves the location by the difference, as real MACRO
		// writes it (CTL_AUGRB).
		if ev.sect.relocatable {
			e.b.Emit(obj.Command{Op: opAugmentRelocBase, Value: ev.offset - e.loc})
		}

		e.loc = ev.offset

	case evGap:
		if ev.sect.relocatable {
			e.b.Emit(obj.Command{Op: opAugmentRelocBase, Value: ev.size})
		}

		e.loc += ev.size

	case evData:
		return e.data(ev.sect, ev.offset, ev.size)

	case evConst:
		e.lineAt(ev.sect, ev.offset)

		store := storeCommand(ev.size)
		if ev.signed {
			store = obj.Command{Op: tirOp("STO_SB")}
		}

		e.b.Emit(stackConstant(ev.value), store)
		e.loc += ev.size

	case evRepeat:
		e.lineAt(ev.sect, ev.offset)

		// A value written with symbols defined later is stacked with their
		// values in place, unfolded, as real MACRO hands any forward
		// reference to the linker (completeFixup); one known when it was read
		// keeps the shape it was written in (-1 is STA_UB 1, OPR_NEG).
		tree := ev.tree
		if tree.hasSymbols() {
			tree = tree.substituted()
		}

		if err := e.stackProgram(tree); err != nil {
			return err
		}

		repeat := map[uint32]string{1: "STO_RB", 2: "STO_RW", 4: "STO_RL"}[ev.size]
		e.b.Emit(stackConstant(ev.count), obj.Command{Op: tirOp(repeat)})
		e.loc += ev.size * ev.count

	case evEntry:
		e.lineAt(ev.sect, ev.offset)
		e.b.Emit(stackConstant(ev.value))
		e.entryPoint(ev)
		e.b.Emit(storeCommand(2))
		e.b.Break()

		e.loc += ev.size

	case evTransfer:
		// The linker redefines the symbol at its own location, which
		// the commands so far have left at offset.
		e.b.Emit(obj.Command{Op: opRedefine, Name: ev.sym.name})

	case evPatch:
		e.b.Emit(obj.Command{Op: opAugmentRelocBase, Value: ev.offset - e.loc})

		if ev.immediate {
			e.b.Store(littleEndian(ev.value, ev.size))
		} else {
			e.b.Emit(stackConstant(ev.value), storeCommand(ev.size))
		}

		e.b.Emit(obj.Command{Op: opAugmentRelocBase, Value: e.loc - ev.offset - ev.size})
	}

	return nil
}

// definePsect adds s's PSC subrecord. Its index must be the one the
// assembler numbered it with, which it is when psects are defined in the
// order they were created. An absolute psect allocates nothing (the MACRO
// manual, .PSECT).
func (e *emitter) definePsect(s *section) error {
	alloc := s.hi
	if !s.relocatable {
		alloc = 0
	}

	// Each psect definition is a GSD record of its own, as real MACRO
	// writes them (psects.obj, in docs/planning/PHASE-27 - MACRO32 objects.md
	// subtask 11's log).
	e.b.Break()
	index := e.b.AddPsect(obj.Psect{Align: byte(s.align), Flags: uint16(s.flags), Alloc: alloc, Name: s.name})
	e.b.Break()

	if int(index) != s.index {
		return vmserrors.New(vmserrors.GOVAX_INTERNAL, fmt.Sprintf("psect %s is index %d in the object, %d in the assembly", s.name, index, s.index))
	}

	e.defined[s] = true

	return nil
}

// setLocation points the linker at an offset in a psect.
func (e *emitter) setLocation(s *section, offset uint32) {
	e.b.Emit(stackPsect(s.index, offset, false), obj.Command{Op: opSetRelocBase})
	e.sect, e.loc = s, offset
}

// entryPoint adds the EPM subrecord for an .ENTRY.
func (e *emitter) entryPoint(ev outEvent) {
	s := ev.sym

	flags := obj.SymDEF
	if s.flags&SymWeak != 0 {
		flags |= obj.SymWEAK
	}

	sym := obj.Symbol{Type: obj.GSDEntry, Flags: flags, Value: ev.offset, Mask: s.mask, Name: s.name}
	if ev.sect.relocatable {
		sym.Flags |= obj.SymREL
		sym.Psect = uint16(ev.sect.index)
	}

	e.b.AddSymbol(sym)
}

// data writes the size bytes at offset in s: STORE IMMEDIATE runs for the
// bytes the assembler finished, and each relocation's stack program and
// store command in place of its field. Each relocation is written by the
// event that stored its field, even one a later event stores over (see
// overwrite.go).
func (e *emitter) data(s *section, offset, size uint32) error {
	for p := offset; p < offset+size; {
		e.lineAt(s, p)

		// An operand's index and mode bytes, then the field they
		// introduce: real MACRO stacks the value first, then stores
		// those bytes, then the value.
		next, prefix := e.prefixedAt(s, p, offset+size)

		r, ok := e.relocAt(s, p)

		switch {
		case prefix > 0:
			r = next

			if err := e.stackProgram(r.expr); err != nil {
				return err
			}

			for range prefix {
				e.b.Store([]byte{e.byteAt(s, p)})

				p++
			}

		case !ok:
			e.b.Store([]byte{e.byteAt(s, p)})

			p++

			continue

		default:
			if err := e.stackProgram(r.expr); err != nil {
				return err
			}
		}

		delete(e.relocs, relocKey{s, p, e.index})

		store, ok := relocStores[r.kind]
		if !ok {
			return vmserrors.New(vmserrors.GOVAX_INTERNAL, fmt.Sprintf("no store command for a %s relocation", fixupKindNames[r.kind]))
		}

		e.b.Emit(obj.Command{Op: store})

		p += uint32(fixupSize(r.kind))
	}

	e.loc = offset + size

	return nil
}

// prefixedAt returns the relocation whose operand specifier starts at p,
// before end, when bytes of it (an index byte, a mode byte) come before
// its field, and how many.
func (e *emitter) prefixedAt(s *section, p, end uint32) (relocation, int) {
	for n := uint32(1); n <= 2 && p+n < end; n++ {
		if r, ok := e.relocAt(s, p+n); ok && r.prefix == int(n) {
			return r, int(n)
		}
	}

	return relocation{}, 0
}

// byteAt returns the byte at offset p in s as the event being written
// stored it (see overwrite.go).
func (e *emitter) byteAt(s *section, p uint32) byte {
	history := s.owners[p]

	for i := len(history) - 1; i >= 0; i-- {
		if history[i].event == e.index {
			if i == len(history)-1 {
				break
			}

			return history[i].value
		}
	}

	return s.img.loadByte(p)
}

// relocAt returns the relocation whose field starts at p in s, if the
// event being written is the one that stored it.
func (e *emitter) relocAt(s *section, p uint32) (relocation, bool) {
	r, ok := e.relocs[relocKey{s, p, e.index}]

	return r, ok
}

// stackProgram emits the TIR commands that leave t's value on the
// linker's stack: t's tree in postfix order.
func (e *emitter) stackProgram(t *rexpr) error {
	switch t.op {
	case rConst:
		e.b.Emit(stackConstant(t.v))

	case rBase:
		e.b.Emit(stackPsect(t.sect.index, t.v, t.dot))

	case rSym:
		name := t.key
		if s, found := e.a.symbols.find(t.key); found && s.flags&SymLostLocal != 0 {
			name = lostLocalName(s)
		}

		e.b.Emit(obj.Command{Op: opStackGlobal, Name: name})

	case rMask:
		e.b.Emit(obj.Command{Op: opStackEntryMask, Name: t.key})

	case rNeg, rCom:
		if err := e.stackProgram(t.l); err != nil {
			return err
		}

		op := opNegate
		if t.op == rCom {
			op = opComplement
		}

		e.b.Emit(obj.Command{Op: op})

	case rBinary:
		if err := e.stackProgram(t.l); err != nil {
			return err
		}

		if err := e.stackProgram(t.r); err != nil {
			return err
		}

		op, ok := binaryOps[t.bin]
		if !ok {
			return vmserrors.New(vmserrors.GOVAX_INTERNAL, fmt.Sprintf("no TIR operator for %q", t.bin))
		}

		e.b.Emit(obj.Command{Op: op})
	}

	return nil
}

// tirOp returns the TIR command named name (without its TIR$C_ prefix).
func tirOp(name string) obj.Op {
	op, ok := obj.OpByName(name)
	if !ok {
		panic("no TIR command " + name)
	}

	return op
}

var (
	opStackGlobal      = tirOp("STA_GBL")
	opStackEntryMask   = tirOp("STA_EPM")
	opSetRelocBase     = tirOp("CTL_SETRB")
	opAugmentRelocBase = tirOp("CTL_AUGRB")
	opNegate           = tirOp("OPR_NEG")
	opComplement       = tirOp("OPR_COM")
	opRedefine         = tirOp("OPR_REDEF")

	// binaryOps are the TIR operators for MACRO-32's binary operators.
	binaryOps = map[byte]obj.Op{
		'+': tirOp("OPR_ADD"), '-': tirOp("OPR_SUB"), '*': tirOp("OPR_MUL"), '/': tirOp("OPR_DIV"),
		'&': tirOp("OPR_AND"), '!': tirOp("OPR_IOR"), '\\': tirOp("OPR_EOR"), '@': tirOp("OPR_ASH"),
	}

	// relocStores are the store commands for each kind of relocation.
	relocStores = map[fixupKind]obj.Op{
		fixAddrB: tirOp("STO_B"), fixAddrW: tirOp("STO_W"), fixAddrL: tirOp("STO_L"),
		fixDispB: tirOp("STO_BD"), fixDispW: tirOp("STO_WD"), fixDispL: tirOp("STO_LD"),
		fixBranchB: tirOp("STO_BD"), fixBranchW: tirOp("STO_WD"), fixBranchL: tirOp("STO_LD"),
		fixAddress: tirOp("STO_PIDR"), fixPICR: tirOp("STO_PICR"),
		fixSignedB: tirOp("STO_SB"), fixSignedW: tirOp("STO_SW"),
	}
)

// storeCommand returns the command that stores a size-byte value from the
// stack.
func storeCommand(size uint32) obj.Command {
	switch size {
	case 1:
		return obj.Command{Op: tirOp("STO_B")}
	case 2:
		return obj.Command{Op: tirOp("STO_W")}
	}

	return obj.Command{Op: tirOp("STO_L")}
}

// stackConstant returns the shortest command that stacks v, as real MACRO
// chooses it: STA_UB 4, STA_UB ^XFF, STA_LW ^X010E0000. The signed forms
// for a negative value aren't confirmed by a real object.
func stackConstant(v uint32) obj.Command {
	s := int32(v)

	switch {
	case v <= 0xFF:
		return obj.Command{Op: tirOp("STA_UB"), Value: v}
	case s >= -128 && s < 0:
		return obj.Command{Op: tirOp("STA_SB"), Value: v & 0xFF}
	case v <= 0xFFFF:
		return obj.Command{Op: tirOp("STA_UW"), Value: v}
	case s >= -32768 && s < 0:
		return obj.Command{Op: tirOp("STA_SW"), Value: v & 0xFFFF}
	}

	return obj.Command{Op: tirOp("STA_LW"), Value: v}
}

// stackPsect returns the command that stacks a psect's base plus offset:
// the shortest form, whose byte or word offset is signed, or always the
// longword form for ".", as real MACRO writes them.
func stackPsect(index int, offset uint32, long bool) obj.Command {
	s := int32(offset)

	switch {
	case !long && s >= -128 && s <= 127:
		return obj.Command{Op: tirOp("STA_PB"), Psect: uint16(index), Value: offset & 0xFF}
	case !long && s >= -32768 && s <= 32767:
		return obj.Command{Op: tirOp("STA_PW"), Psect: uint16(index), Value: offset & 0xFFFF}
	}

	return obj.Command{Op: tirOp("STA_PL"), Psect: uint16(index), Value: offset}
}
