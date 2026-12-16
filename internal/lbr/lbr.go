// Package lbr reads and writes VMS librarian files: object libraries
// (.OLB), shareable image symbol table libraries (IMAGELIB.OLB), macro
// libraries (.MLB), help libraries (.HLB), and text libraries (.TLB) all
// share one format (docs/planning/PHASE-30.md, subtask 3; the writer is
// docs/planning/PHASE-28.md's subtask 6, write.go and input.go, and update.go's
// Updater changes a library in place for the LBR$ routines, docs/planning/PHASE-90
// - VMS help.md's subtask 11). It reads a library
// from its bytes and writes one as bytes; callers find, read, and write
// the file. It imports only internal/obj, to read object modules' names
// and symbols, internal/vmsimage, to read a shareable image's global
// symbol table (shareable.go), and internal/vmsdef, for times.
//
// The format comes from VMS 7.3's librarian sources
// (vmssrc_archive/v73/lbr/lis/lbr.sdl, getput.lis, openclose.lis, subs.lis,
// and vest_lbr/lis/lbrusr.sdl):
//
//   - Block 1 is the library header ($LHDDEF), which ends with one index
//     descriptor ($IDDDEF) for each of the library's indexes. An object
//     library has two: module names, and the global symbols the modules
//     define.
//   - Each index is a B-tree of 512-byte index blocks ($INDEXDEF). An entry
//     is an RFA (a VBN and a byte offset) and a key. In an upper-level
//     block, the RFA's offset is ^XFFFF and its VBN is the child block,
//     whose highest key the entry's key is. In a leaf block, the RFA is
//     where the key's module starts.
//   - Modules are stored as records in a chain of data blocks ($DATADEF):
//     a record is a length word and its bytes, word-aligned, and may run
//     on into the next block of the chain. A module starts with the
//     librarian's module header ($MHDDEF), then its own records, and ends
//     with a three-byte end-of-text record.
//   - A data-reduced library (LHD$L_DCXMAPVBN nonzero) keeps every record
//     after the module header compressed with the DCX facility (dcx.go).
//
// The old (VMS V1) library format isn't supported.
package lbr

import (
	"encoding/binary"
	"fmt"
	"sort"
)

// Type is a library's type (LBR$C_TYP_xxx).
type Type byte

// Library types.
const (
	TypeUnknown   Type = 0 // LBR$C_TYP_UNK
	TypeObject    Type = 1 // LBR$C_TYP_OBJ: object modules
	TypeMacro     Type = 2 // LBR$C_TYP_MLB
	TypeHelp      Type = 3 // LBR$C_TYP_HLP
	TypeText      Type = 4 // LBR$C_TYP_TXT
	TypeShareable Type = 5 // LBR$C_TYP_SHSTB: shareable image symbol tables
	TypeNCS       Type = 6 // LBR$C_TYP_NCS
)

// String names the type as LIBRARIAN/LIST does.
func (t Type) String() string {
	switch t {
	case TypeObject:
		return "OBJECT"
	case TypeMacro:
		return "MACRO"
	case TypeHelp:
		return "HELP"
	case TypeText:
		return "TEXT"
	case TypeShareable:
		return "SHAREABLE IMAGE"
	case TypeNCS:
		return "NCS"
	}

	return fmt.Sprintf("type %d", byte(t))
}

// Header layout ($LHDDEF).
const (
	blockSize = 512

	lhdType      = 0x00
	lhdNIndex    = 0x01
	lhdSanity    = 0x04
	lhdMajorID   = 0x08
	lhdMinorID   = 0x0A
	lhdLbrVer    = 0x0C // counted, in 32 bytes
	lhdCreDat    = 0x2C
	lhdUpdTim    = 0x34
	lhdMhdUsz    = 0x3C
	lhdFreeBlk   = 0x48
	lhdNextRFA   = 0x4C
	lhdNextVBN   = 0x52
	lhdFreIdxBlk = 0x56
	lhdFreeIdx   = 0x5A
	lhdHiPreAl   = 0x5E
	lhdHiPrUsd   = 0x62
	lhdIdxBlks   = 0x66
	lhdIdxCnt    = 0x6A
	lhdModCnt    = 0x6E
	lhdModHdrs   = 0x74
	lhdIdxOvh    = 0x78
	lhdMaxLUHRec = 0x7C
	lhdNumLUHRec = 0x7E
	lhdDcxMapVBN = 0x8C
	lhdIdxDesc   = 0xC4

	iddLength = 8 // $IDDDEF: flags word, key length word, VBN longword

	// Sanity longwords: a V3 library, a V3 library whose data is DCX
	// data-reduced, and a library in the VMS V2 format (LHD$C_SANEID, which
	// VMS 7.1's LBR$OPEN wrote for CRE$C_VMSV2: round 3's W14).
	saneID3 = 233579905
	saneIDC = 319232342
	saneID2 = 123454321

	indexEntries = 12     // INDEX$C_ENTRIES: after the used word, parent VBN, and 6 reserved bytes
	indexParent  = 2      // INDEX$L_PARENT
	rfaIndex     = 0xFFFF // RFA$C_INDEX: an upper-level entry's offset

	dataLink = 2 // DATA$L_LINK
	dataData = 6 // DATA$C_DATA: the first record's offset in a data block

	maxRecSize    = 2048           // LBR$C_MAXRECSIZ
	maxDCXRecSize = 2 * maxRecSize // LBR_DCX$C_MAXRECSIZ

	mhdID  = 173 // MHD$C_MHDID
	mhdLen = 16  // MHD$C_MHDLEN: the fixed part of a module header
)

// Index flags (IDD$V_xxx).
const (
	IndexASCII     = 0x01 // keys are ASCII
	IndexLocked    = 0x02
	IndexVarLength = 0x04 // entries are only as long as their keys
	IndexNoCaseCmp = 0x08
	IndexNoCaseEnt = 0x10
	IndexUpcase    = 0x20
)

// eot is the end-of-text record that ends every module.
var eot = []byte{0x77, 0x00, 0x77}

// RFA is a record's address in a library: a virtual block number and a
// byte offset in the block.
type RFA struct {
	VBN    uint32
	Offset uint16
}

// Key is one index entry: a key, and where its module starts.
type Key struct {
	Name string
	RFA  RFA
}

// Index is one of a library's indexes.
type Index struct {
	Flags  uint16
	KeyLen uint16 // the longest key
	// Keys are the index's entries, in the index's (sorted) order.
	Keys  []Key
	byKey map[string]RFA
	byRFA map[RFA]string // built when first needed (ModuleName)
}

// Lookup returns where key's module starts.
func (x *Index) Lookup(key string) (RFA, bool) {
	r, ok := x.byKey[key]

	return r, ok
}

// Library is a librarian file, read into memory.
type Library struct {
	Type    Type
	MajorID uint16
	MinorID uint16
	// Librarian is the version of the librarian that created the library
	// ("Librarian T09-20").
	Librarian string
	// Created and Updated are VMS times (100 ns units since 17-Nov-1858).
	Created uint64
	Updated uint64
	// Modules is how many modules the library's first index holds.
	Modules uint32
	// History is how many update history records the library keeps
	// (LHD$W_MAXLUHREC), and HistoryRecords how many it has
	// (LHD$W_NUMLUHREC).
	History        uint16
	HistoryRecords uint16
	// IndexEntries is how many keys the indexes hold in all
	// (LHD$L_IDXCNT), IndexBlocks how many index blocks they use
	// (LHD$L_IDXBLKS), Preallocated how many index blocks were
	// preallocated (LHD$L_HIPREAL less the header), and DeletedBlocks how
	// many deleted blocks can be reused (LHD$L_FREEBLK): the counts
	// LIBRARY/LIST reports.
	IndexEntries  uint32
	IndexBlocks   uint32
	Preallocated  uint32
	DeletedBlocks uint32
	// Indexes are the library's indexes. Index 1 (Indexes[0]) names the
	// modules; an object library's index 2 holds its global symbols.
	Indexes []*Index

	// V2 says the library is in the VMS V2 format (its index entries are
	// of a fixed length).
	V2 bool

	data        []byte
	mhdUserSize int
	dcx         *dcxMap // nil unless the library is data-reduced
}

// Module is one library module.
type Module struct {
	Header ModuleHeader
	// Records are the module's own records, expanded if the library is
	// data-reduced: for an object library, its object records.
	Records [][]byte
}

// ModuleHeader is the librarian's header on a module ($MHDDEF).
type ModuleHeader struct {
	Flags    byte   // MHD$B_LBRFLAG
	RefCount uint32 // how many index entries refer to the module
	Inserted uint64 // a VMS time
	// UserData is the library type's own header data (LHD$B_MHDUSZ bytes).
	// An object library's holds the module's status and ident.
	UserData []byte
}

// SelectiveSearch reports whether an object library module is searched
// selectively (MHD$V_SELSRC, from LIBRARY/INSERT/SELECTIVE_SEARCH): the
// linker takes from it only the definitions of symbols already referred
// to.
func (h ModuleHeader) SelectiveSearch() bool {
	return len(h.UserData) > 0 && h.UserData[0]&mhdSelectiveSearch != 0
}

// An object library module header's MHD$B_OBJSTAT (its user data's first
// byte).
const (
	mhdSelectiveSearch = 1 // MHD$M_SELSRC
	mhdObjectTIR       = 2 // MHD$M_OBJTIR: the module has TIR records
)

// ObjectIdent is an object or shareable image library module's ident
// (MHD$B_OBJIDLNG and MHD$T_OBJIDENT), from its header's user data.
func (h ModuleHeader) ObjectIdent() string {
	if len(h.UserData) < 2 {
		return ""
	}

	n := int(h.UserData[1])

	return string(h.UserData[2:min(2+n, len(h.UserData))])
}

// Open reads a library from its bytes: the file's blocks, in order.
func Open(data []byte) (*Library, error) {
	if len(data) < blockSize {
		return nil, fmt.Errorf("lbr: file is too short to be a library")
	}

	h := data[:blockSize]

	switch sanity := le32(h, lhdSanity); sanity {
	case saneID3, saneIDC, saneID2:
	default:
		return nil, fmt.Errorf("lbr: not a library, or an unsupported library format (sanity %08X)", sanity)
	}

	l := &Library{
		Type:      Type(h[lhdType]),
		MajorID:   le16(h, lhdMajorID),
		MinorID:   le16(h, lhdMinorID),
		Librarian: counted(h[lhdLbrVer : lhdLbrVer+32]),
		Created:   binary.LittleEndian.Uint64(h[lhdCreDat:]),
		Updated:   binary.LittleEndian.Uint64(h[lhdUpdTim:]),
		Modules:   le32(h, lhdModCnt),
		History:   le16(h, lhdMaxLUHRec),

		HistoryRecords: le16(h, lhdNumLUHRec),
		IndexEntries:   le32(h, lhdIdxCnt),
		IndexBlocks:    le32(h, lhdIdxBlks),
		Preallocated:   max(le32(h, lhdHiPreAl), 1) - 1,
		DeletedBlocks:  le32(h, lhdFreeBlk),
		data:           data,
		mhdUserSize:    int(h[lhdMhdUsz]),
		V2:             le32(h, lhdSanity) == saneID2,
	}

	n := int(h[lhdNIndex])
	if lhdIdxDesc+n*iddLength > blockSize {
		return nil, fmt.Errorf("lbr: header claims %d indexes", n)
	}

	for i := range n {
		d := h[lhdIdxDesc+i*iddLength:]

		x, err := l.readIndex(le16(d, 0), le16(d, 2), le32(d, 4))
		if err != nil {
			return nil, fmt.Errorf("lbr: index %d: %w", i+1, err)
		}

		l.Indexes = append(l.Indexes, x)
	}

	if vbn := le32(h, lhdDcxMapVBN); vbn != 0 {
		m, err := l.readDCXMap(vbn)
		if err != nil {
			return nil, err
		}

		l.dcx = m
	}

	return l, nil
}

// block returns block vbn.
func (l *Library) block(vbn uint32) ([]byte, error) {
	if vbn == 0 || int64(vbn)*blockSize > int64(len(l.data)) {
		return nil, fmt.Errorf("block %d is outside the file", vbn)
	}

	return l.data[(vbn-1)*blockSize : vbn*blockSize], nil
}

// readIndex reads an index's B-tree, from its root block. An index with
// no keys has no blocks (root 0).
func (l *Library) readIndex(flags, keyLen uint16, root uint32) (*Index, error) {
	x := &Index{Flags: flags, KeyLen: keyLen, byKey: map[string]RFA{}}
	if root == 0 {
		return x, nil
	}
	seen := map[uint32]bool{}

	var walk func(vbn uint32) error

	walk = func(vbn uint32) error {
		if seen[vbn] {
			return fmt.Errorf("index block %d is reached twice", vbn)
		}

		seen[vbn] = true

		b, err := l.block(vbn)
		if err != nil {
			return err
		}

		end := indexEntries + int(le16(b, 0))
		if end > blockSize {
			return fmt.Errorf("index block %d claims %d bytes in use", vbn, end-indexEntries)
		}

		for pos := indexEntries; pos < end; {
			r, key, size, err := readEntry(b[:end], pos, flags, keyLen)
			if err != nil {
				return fmt.Errorf("index block %d: %w", vbn, err)
			}

			if r.Offset == rfaIndex {
				if err := walk(r.VBN); err != nil {
					return err
				}
			} else {
				k := Key{Name: string(key), RFA: r}
				x.Keys = append(x.Keys, k)
				x.byKey[k.Name] = r
			}

			pos += size
		}

		return nil
	}

	if err := walk(root); err != nil {
		return nil, err
	}

	if !sort.SliceIsSorted(x.Keys, func(i, j int) bool { return compare(flags, []byte(x.Keys[i].Name), []byte(x.Keys[j].Name)) < 0 }) &&
		flags&(IndexNoCaseCmp|IndexUpcase) == 0 {
		return nil, fmt.Errorf("keys are out of order")
	}

	return x, nil
}

// readEntry reads the index entry at pos in a block's used bytes b: its
// RFA, its key, and its size. An ASCII key is counted, its entry only as
// long as the key (IDD$V_VARLENGTH) or of the index's key length (the VMS
// V2 format's); a binary key (no IDD$V_ASCII) is the index's key length's
// bytes, a little-endian unsigned number, with no count.
func readEntry(b []byte, pos int, flags, keyLen uint16) (RFA, []byte, int, error) {
	if pos+rfaLength > len(b) {
		return RFA{}, nil, 0, fmt.Errorf("entry at %d is cut short", pos)
	}

	r := RFA{VBN: le32(b, pos), Offset: le16(b, pos+4)}

	if flags&IndexASCII == 0 {
		size := rfaLength + int(keyLen)
		if pos+size > len(b) {
			return RFA{}, nil, 0, fmt.Errorf("binary key at %d is cut short", pos)
		}

		return r, b[pos+rfaLength : pos+size], size, nil
	}

	if pos+keyOverhead > len(b) {
		return RFA{}, nil, 0, fmt.Errorf("entry at %d is cut short", pos)
	}

	n := int(b[pos+rfaLength])

	size := keyOverhead + n
	if flags&IndexVarLength == 0 {
		size = rfaLength + int(keyLen)
	}

	if pos+keyOverhead+n > len(b) || size < keyOverhead+n {
		return RFA{}, nil, 0, fmt.Errorf("key at %d is cut short", pos)
	}

	return r, b[pos+keyOverhead : pos+keyOverhead+n], size, nil
}

// Binary reports whether the index's keys are binary: unsigned numbers of
// KeyLen bytes, little-endian, where an ASCII index's are counted text.
// (CRE$L_KEYLEN 0 makes a library with binary keys.)
func (x *Index) Binary() bool { return x.Flags&IndexASCII == 0 }

// Slot returns index n (0 the first), read from its descriptor in the
// header even past the header's count of indexes: VMS 7.1's LBR$INSERT_KEY
// and LBR$LOOKUP_KEY used index 1 of a library created with no indexes
// (round 3's W15), where LBR$GET_INDEX said LBR$_ILLIDXNUM. It returns nil
// for a descriptor past the header block, or one that can't be read.
func (l *Library) Slot(n int) *Index {
	if n >= 0 && n < len(l.Indexes) {
		return l.Indexes[n]
	}

	if n < 0 || lhdIdxDesc+(n+1)*iddLength > blockSize {
		return nil
	}

	d := l.data[lhdIdxDesc+n*iddLength:]

	x, err := l.readIndex(le16(d, 0), le16(d, 2), le32(d, 4))
	if err != nil {
		return nil
	}

	return x
}

// KeySize is the longest key the library allows.
func (l *Library) KeySize() int {
	if len(l.Indexes) == 0 {
		return 0
	}

	return int(l.Indexes[0].KeyLen) - 1
}

// Bytes returns a copy of the library's file.
func (l *Library) Bytes() []byte { return append([]byte(nil), l.data...) }

// DataReduced reports whether the library's records are DCX data-reduced.
func (l *Library) DataReduced() bool { return l.dcx != nil }

// Lookup finds a module by name, through index 1.
func (l *Library) Lookup(name string) (RFA, bool) {
	if len(l.Indexes) == 0 {
		return RFA{}, false
	}

	return l.Indexes[0].Lookup(name)
}

// ModuleName returns the name of the module that starts at rfa: the key
// index 1 has for it. Another index's entry for a symbol a module defines
// has the module's RFA.
func (l *Library) ModuleName(rfa RFA) (string, bool) {
	if len(l.Indexes) == 0 {
		return "", false
	}

	x := l.Indexes[0]
	if x.byRFA == nil {
		x.byRFA = make(map[RFA]string, len(x.Keys))
		for _, k := range x.Keys {
			x.byRFA[k.RFA] = k.Name
		}
	}

	name, ok := x.byRFA[rfa]

	return name, ok
}

// Header reads the header of the module that starts at rfa.
func (l *Library) Header(rfa RFA) (ModuleHeader, error) {
	h, _, err := l.header(rfa)

	return h, err
}

// header reads a module header, and returns where the module's own
// records start.
func (l *Library) header(rfa RFA) (ModuleHeader, RFA, error) {
	b, next, err := l.readRecord(rfa)
	if err != nil {
		return ModuleHeader{}, next, fmt.Errorf("lbr: module at %d.%d: %w", rfa.VBN, rfa.Offset, err)
	}

	if len(b) != mhdLen+l.mhdUserSize || b[1] != mhdID {
		return ModuleHeader{}, next, fmt.Errorf("lbr: no module header at %d.%d", rfa.VBN, rfa.Offset)
	}

	return ModuleHeader{
		Flags:    b[0],
		RefCount: le32(b, 4),
		Inserted: binary.LittleEndian.Uint64(b[8:]),
		UserData: append([]byte(nil), b[mhdLen:]...),
	}, next, nil
}

// Module reads the module that starts at rfa.
func (l *Library) Module(rfa RFA) (*Module, error) {
	h, next, err := l.header(rfa)
	if err != nil {
		return nil, err
	}

	m := &Module{Header: h}

	// A module's records follow a chain of blocks, each naming the next. A
	// chain that doesn't loop can't carry more bytes than the library holds,
	// so the bytes read are counted against its size: a damaged or forged
	// library whose chain loops back without an end-of-module record would
	// otherwise be read forever, its records piling up until the host's
	// memory ran out (SECURITY.md, S2-2). Each record costs its bytes and
	// its count word.
	budget := len(l.data)

	for {
		rec, after, err := l.readRecord(next)
		if err != nil {
			return nil, fmt.Errorf("lbr: module at %d.%d, record %d: %w", rfa.VBN, rfa.Offset, len(m.Records)+1, err)
		}

		if budget -= len(rec) + 2; budget < 0 {
			return nil, fmt.Errorf("lbr: module at %d.%d: %w", rfa.VBN, rfa.Offset, ErrChainLoop)
		}

		if string(rec) == string(eot) {
			return m, nil
		}

		if l.dcx != nil {
			if rec, err = l.dcx.expand(rec); err != nil {
				return nil, fmt.Errorf("lbr: module at %d.%d, record %d: %w", rfa.VBN, rfa.Offset, len(m.Records)+1, err)
			}
		} else {
			rec = append([]byte(nil), rec...)
		}

		m.Records = append(m.Records, rec)
		next = after
	}
}

// readRecord reads the record at rfa, and returns it and where the next
// record starts (getput.lis, read_record). A record that runs on past its
// block continues at the next block of the chain, after its link.
func (l *Library) readRecord(rfa RFA) ([]byte, RFA, error) {
	b, err := l.block(rfa.VBN)
	if err != nil {
		return nil, rfa, err
	}

	if rfa.Offset == 0 {
		rfa.Offset = dataData
	}

	if int(rfa.Offset) > blockSize-2 {
		return nil, rfa, fmt.Errorf("bad record offset %d", rfa.Offset)
	}

	count := int(le16(b, int(rfa.Offset)))

	limit := maxRecSize
	if l.dcx != nil {
		limit = maxDCXRecSize
	}

	if count > limit {
		return nil, rfa, fmt.Errorf("record at %d.%d claims %d bytes", rfa.VBN, rfa.Offset, count)
	}

	// advance moves past n bytes, word-aligned (subs.lis, incr_rfa), and
	// follows the chain at the end of a block.
	advance := func(n int) error {
		off := (int(rfa.Offset) + n + 1) &^ 1
		if off < blockSize {
			rfa.Offset = uint16(off)

			return nil
		}

		rfa = RFA{VBN: le32(b, dataLink), Offset: dataData}

		b, err = l.block(rfa.VBN)

		return err
	}

	start := int(rfa.Offset) + 2
	if start+count <= blockSize {
		rec := b[start : start+count]

		if err := advance(count + 2); err != nil && !isLast(rec) {
			return nil, rfa, err
		}

		return rec, rfa, nil
	}

	if err := advance(2); err != nil {
		return nil, rfa, err
	}

	rec := make([]byte, 0, count)

	for left := count; left > 0; {
		n := min(left, blockSize-int(rfa.Offset))
		rec = append(rec, b[rfa.Offset:int(rfa.Offset)+n]...)
		left -= n

		if err := advance(n); err != nil && left > 0 {
			return nil, rfa, err
		}
	}

	return rec, rfa, nil
}

// isLast reports whether rec ends a module, so that nothing follows it:
// the chain may end at the block it fills.
func isLast(rec []byte) bool { return string(rec) == string(eot) }

func le16(b []byte, off int) uint16 { return binary.LittleEndian.Uint16(b[off:]) }

func le32(b []byte, off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }

// counted reads a counted string from a fixed-length field.
func counted(b []byte) string {
	n := min(int(b[0]), len(b)-1)

	return string(b[1 : 1+n])
}

// HeaderBytes returns the bytes of the module header at rfa, as
// LBR$SET_MODULE gives them: ErrPastEOF for an RFA past the file's end,
// ErrNoRecord for one where no module header is.
func (l *Library) HeaderBytes(rfa RFA) ([]byte, error) {
	if int64(rfa.VBN)*blockSize > int64(len(l.data)) {
		return nil, ErrPastEOF
	}

	if rfa.VBN <= 1 {
		return nil, ErrNoRecord
	}

	b, _, err := l.readRecord(rfa)
	if err != nil || len(b) != mhdLen+l.mhdUserSize || b[1] != mhdID {
		return nil, ErrNoRecord
	}

	return append([]byte(nil), b...), nil
}
