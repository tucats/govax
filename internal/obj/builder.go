package obj

import (
	"fmt"
	"strings"
	"time"
)

// Builder assembles an object module from its content: the module's name
// and version, its psects and symbols, the TIR commands that store its
// code and data, and its transfer address. Build packs that content into
// records no longer than RecordLimit, never splitting a GSD subrecord or
// TIR command across records.
//
// GSD and TIR content goes into the module in the order it's added, as
// real MACRO writes it: a run of AddPsect and AddSymbol calls fills GSD
// records, and a run of Emit, SetLocation, and Store calls fills TIR
// records. Break ends the current record early, so the next content
// starts a new one. Traceback adds traceback (TBT) records of their own.
type Builder struct {
	Name     string
	Version  string
	Language string    // the LNM record's text
	Created  time.Time // the MHD creation time
	// Source and Title, when not empty, become SRC and TTL header
	// records. Real MACRO puts its command line in the SRC record, and
	// .TITLE's comment in the TTL record.
	Source string
	Title  string
	// RecordLimit is the longest record Build writes, and the MHD maximum
	// record size; 0 means DefaultRecordLimit.
	RecordLimit int
	// Severity is the EOM completion code.
	Severity byte

	chunks []chunk
	psects int

	transfer         bool
	transferPsect    uint16
	transferAddr     uint32
	transferWeak     bool
	pendingImmediate []byte
}

// DefaultRecordLimit is the record size Build uses when RecordLimit is 0:
// 512 bytes, the maximum record size VAX MACRO V5.4-3 writes in its
// objects' main headers (docs/planning/PHASE-27 - MACRO32 objects.md), rather
// than the object language's own 2048-byte limit.
const DefaultRecordLimit = 512

// VAX MACRO V5.4-3 fills a record only so far: it starts a new GSD record
// once one holds gsdFill bytes, and a new TIR record once one holds
// tirFill, cutting a run of immediate data to end a TIR record there (but
// storing at least one byte of it). A subrecord or command that doesn't
// fit in the record limit starts a new record too. Measured from real
// MACRO's objects (docs/planning, Phase 32, subtask 4): of the Phase 27-32
// fixtures' TIR records, most that end in a cut immediate run are exactly
// 461 bytes, and GSD records of 460 bytes are always followed by another.
const (
	gsdFill = 460
	tirFill = 461
)

// chunk is a run of GSD subrecords, or of TIR (or TBT or DBG) commands,
// that Build packs into records of type typ, starting a new record at the
// chunk's start. An empty chunk of type 0 is a Break. A chunk of
// records alone (typ 0) holds records Insert added where no record was
// being filled: they go out as they are.
type chunk struct {
	typ      RecordType
	subs     []Subrecord
	commands []Command
	// inserts are records Insert put among the chunk's content.
	inserts []insertion
	records []Record
}

// insertion is records Insert added while a chunk was being filled: at
// is how many of its commands (or subrecords) came before them.
type insertion struct {
	at      int
	records []Record
}

// current returns the chunk content of type typ goes into, starting a new
// one if the last is of another type or Break ended it.
func (b *Builder) current(typ RecordType) *chunk {
	if n := len(b.chunks); n > 0 && b.chunks[n-1].typ == typ {
		return &b.chunks[n-1]
	}

	b.chunks = append(b.chunks, chunk{typ: typ})

	return &b.chunks[len(b.chunks)-1]
}

// AddPsect adds a psect definition, returning its index: the order it was
// added in, which is how the linker numbers psects.
func (b *Builder) AddPsect(p Psect) uint16 {
	b.flushImmediate()

	c := b.current(RecGSD)
	c.subs = append(c.subs, &p)
	b.psects++

	return uint16(b.psects - 1)
}

// AddSymbol adds a symbol subrecord (a definition, reference, or entry
// point).
func (b *Builder) AddSymbol(s Symbol) {
	b.flushImmediate()

	c := b.current(RecGSD)
	c.subs = append(c.subs, &s)
}

// Emit appends TIR commands.
func (b *Builder) Emit(cmds ...Command) {
	b.flushImmediate()

	c := b.current(RecTIR)
	c.commands = append(c.commands, cmds...)
}

// Break ends the current record: the next content added starts a new one.
func (b *Builder) Break() {
	b.flushImmediate()

	if len(b.chunks) > 0 {
		b.chunks = append(b.chunks, chunk{})
	}
}

// Traceback adds traceback records holding recs: TBT records of their
// own, which the content added next doesn't join. Real MACRO writes its
// module begin record in one, after the headers, and its routine begin
// records, then its psect and module end records, in two more before
// the end of module record.
func (b *Builder) Traceback(recs ...DSTRecord) error {
	cmds, err := EncodeDST(recs)
	if err != nil {
		return err
	}

	b.flushImmediate()
	b.chunks = append(b.chunks, chunk{typ: RecTBT, commands: cmds}, chunk{})

	return nil
}

// Debug adds debugger records holding recs, a module's symbol records:
// DBG records of their own, which the content added next doesn't join,
// packed as TIR records are. Real MACRO writes them after the TBT record
// of routine begin records.
func (b *Builder) Debug(recs ...DSTRecord) error {
	cmds, err := EncodeDST(recs)
	if err != nil {
		return err
	}

	b.flushImmediate()
	b.chunks = append(b.chunks, chunk{typ: RecDBG, commands: cmds}, chunk{})

	return nil
}

// Insert puts finished records (a LineTable's) into the module where the
// content added so far ends, as real MACRO writes a record it has filled
// while it fills another: ahead of the record being filled then (the one
// the content added next goes into), after the records already full.
func (b *Builder) Insert(recs ...Record) {
	if len(recs) == 0 {
		return
	}

	b.flushImmediate()

	if n := len(b.chunks); n > 0 && b.chunks[n-1].typ != 0 {
		c := &b.chunks[n-1]

		at := len(c.commands)
		if c.typ == RecGSD {
			at = len(c.subs)
		}

		c.inserts = append(c.inserts, insertion{at: at, records: recs})

		return
	}

	b.chunks = append(b.chunks, chunk{records: recs})
}

// SetLocation points the linker's location counter at an offset in a
// psect: STA_PL, then CTL_SETRB.
func (b *Builder) SetLocation(psect uint16, offset uint32) {
	b.Emit(Command{Op: OpStackPsectLong, Psect: psect, Value: offset}, Command{Op: OpSetRelocBase})
}

// Store stores bytes as they are at the location counter. Consecutive
// Store calls are merged, then split into STORE IMMEDIATE commands of at
// most MaxImmediate bytes.
func (b *Builder) Store(data []byte) {
	b.pendingImmediate = append(b.pendingImmediate, data...)
}

func (b *Builder) flushImmediate() {
	if len(b.pendingImmediate) == 0 {
		return
	}

	c := b.current(RecTIR)

	for data := b.pendingImmediate; len(data) > 0; {
		n := min(len(data), MaxImmediate)
		c.commands = append(c.commands, Command{Op: OpStoreImmediate, Data: append([]byte(nil), data[:n]...)})
		data = data[n:]
	}

	b.pendingImmediate = nil
}

// SetTransfer names the module's transfer address: an offset in a psect.
func (b *Builder) SetTransfer(psect uint16, offset uint32, weak bool) {
	b.transfer, b.transferPsect, b.transferAddr, b.transferWeak = true, psect, offset, weak
}

// Build returns the module.
func (b *Builder) Build() (*Module, error) {
	b.flushImmediate()

	limit := b.RecordLimit
	if limit == 0 {
		limit = DefaultRecordLimit
	}

	if limit > MaxRecordSize {
		return nil, fmt.Errorf("record limit %d is more than the maximum of %d", limit, MaxRecordSize)
	}

	name := b.Name
	if name == "" {
		name = ".MAIN."
	}

	version := b.Version
	if version == "" {
		version = "0"
	}

	m := &Module{}

	m.Records = append(m.Records,
		&MainHeader{
			StructureLevel: StructureLevel,
			MaxRecordSize:  uint16(limit),
			Name:           name,
			Version:        version,
			Created:        FormatTime(b.Created),
			// The linker ignores the patch time. The manual says to pad
			// it "with 17 zeros", but real MACRO writes 17 spaces.
			Patched: strings.Repeat(" ", 17),
		},
		&TextHeader{Type: HdrLNM, Text: b.Language},
	)

	if b.Source != "" {
		m.Records = append(m.Records, &TextHeader{Type: HdrSRC, Text: b.Source})
	}

	if b.Title != "" {
		m.Records = append(m.Records, &TextHeader{Type: HdrTTL, Text: b.Title})
	}

	hasGSD := false

	for _, c := range b.chunks {
		hasGSD = hasGSD || len(c.subs) > 0

		if len(c.records) > 0 {
			m.Records = append(m.Records, c.records...)

			continue
		}

		records, err := packChunk(c, limit)
		if err != nil {
			return nil, err
		}

		m.Records = append(m.Records, records...)
	}

	if !hasGSD {
		return nil, fmt.Errorf("module %s has no psects or symbols", name)
	}

	eom := &EOM{Severity: b.Severity}
	if b.transfer {
		eom.HasTransfer, eom.Psect, eom.Transfer = true, b.transferPsect, b.transferAddr
		if b.transferWeak {
			eom.HasFlags, eom.Flags = true, EOMWeakTransfer
		}
	}

	m.Records = append(m.Records, eom)

	return m, nil
}

// packChunk packs one chunk's subrecords or commands into records as
// VAX MACRO does: each record is filled to gsdFill or tirFill bytes (see
// their comment), and never past limit. Consecutive STORE IMMEDIATE
// commands are one run of data, cut into pieces of at most MaxImmediate
// bytes where a record or a piece ends. Records Insert put among the
// chunk's content go ahead of the record the content after them goes
// into, or, at the chunk's end, ahead of its last record.
func packChunk(c chunk, limit int) ([]Record, error) {
	var (
		out  []Record
		gsd  *GSD
		tir  *TIR
		size int
	)

	gsdChunk := c.typ == RecGSD

	fill := tirFill
	if gsdChunk {
		fill = gsdFill
	}

	// pending are inserted records waiting for the next content: they go
	// ahead of the record it goes into, out's last once it's placed.
	var pending []Record

	place := func() {
		if len(pending) == 0 {
			return
		}

		at := len(out) - 1
		out = append(out[:at], append(append([]Record(nil), pending...), out[at:]...)...)
		pending = nil
	}

	// inserted moves the insertions at index i of the content to pending.
	nextInsert := 0
	inserted := func(i int) {
		for nextInsert < len(c.inserts) && c.inserts[nextInsert].at <= i {
			pending = append(pending, c.inserts[nextInsert].records...)
			nextInsert++
		}
	}

	start := func() {
		if gsdChunk {
			gsd = &GSD{}
			out = append(out, gsd)
		} else {
			tir = &TIR{Type: c.typ}
			out = append(out, tir)
		}

		size = 1
	}

	add := func(n int, what string) error {
		if 1+n > limit {
			return fmt.Errorf("%s is too long for a %d-byte record", what, limit)
		}

		if len(out) == 0 || size >= fill || size+n > limit {
			start()
		}

		place()

		size += n

		return nil
	}

	for i, s := range c.subs {
		inserted(i)

		enc, err := encodeGSDEntry(nil, s)
		if err != nil {
			return nil, err
		}

		if err := add(len(enc), s.GSDType().String()+" subrecord"); err != nil {
			return nil, err
		}

		gsd.Subrecords = append(gsd.Subrecords, s)
	}

	for i := 0; i < len(c.commands); i++ {
		inserted(i)

		cmd := c.commands[i]

		if cmd.Op == OpStoreImmediate {
			// The whole run of immediate data, cut to fill records.
			// cuts are where in it each later command of the run
			// starts, for an insertion there.
			data := append([]byte(nil), cmd.Data...)

			var cuts []int

			for i+1 < len(c.commands) && c.commands[i+1].Op == OpStoreImmediate {
				i++

				cuts = append(cuts, len(data))
				data = append(data, c.commands[i].Data...)
			}

			first := i - len(cuts)
			done := 0

			for len(data) > 0 {
				if len(out) == 0 || size >= fill {
					start()
				}

				n := min(len(data), MaxImmediate, max(1, fill-size-1))
				if size+1+n > limit {
					start()

					n = min(len(data), MaxImmediate, fill-size-1)
				}

				// An insertion inside the run goes ahead of the
				// record the byte after it is in: this piece's, if
				// the byte is in it. The piece isn't cut there:
				// real MACRO's run of data goes on across it.
				for k, at := range cuts {
					if at >= done && at < done+n {
						inserted(first + k + 1)
					}
				}

				place()

				tir.Commands = append(tir.Commands, Command{Op: OpStoreImmediate, Data: data[:n]})
				size += 1 + n
				data = data[n:]
				done += n
			}

			continue
		}

		enc, err := cmd.encode(nil)
		if err != nil {
			return nil, err
		}

		if err := add(len(enc), cmd.Op.String()+" command"); err != nil {
			return nil, err
		}

		tir.Commands = append(tir.Commands, cmd)
	}

	inserted(len(c.commands) + len(c.subs))

	if len(out) > 0 {
		place()
	} else {
		out = append(out, pending...)
	}

	return out, nil
}

// FormatTime formats a time in the object language's fixed 17-character
// form, "dd-mmm-yyyy hh:mm", with the month in capitals as VMS writes it,
// and a day before the 10th padded with a blank (" 1-OCT-2026"), as real
// MACRO's objects show (testdata/mar/rms/vax/R2_*.OBJ).
func FormatTime(t time.Time) string {
	return strings.ToUpper(t.Format("_2-Jan-2006 15:04"))
}

// Name returns the module's name from its main header, or "" if it has
// none.
func (m *Module) Name() string {
	for _, rec := range m.Records {
		if h, ok := rec.(*MainHeader); ok {
			return h.Name
		}
	}

	return ""
}

// Psects returns the module's psect definitions in index order.
func (m *Module) Psects() []*Psect {
	var out []*Psect

	for _, rec := range m.Records {
		if g, ok := rec.(*GSD); ok {
			for _, s := range g.Subrecords {
				if p, ok := s.(*Psect); ok {
					out = append(out, p)
				}
			}
		}
	}

	return out
}

// Symbols returns the module's symbol subrecords in order.
func (m *Module) Symbols() []*Symbol {
	var out []*Symbol

	for _, rec := range m.Records {
		if g, ok := rec.(*GSD); ok {
			for _, s := range g.Subrecords {
				if sym, ok := s.(*Symbol); ok {
					out = append(out, sym)
				}
			}
		}
	}

	return out
}
