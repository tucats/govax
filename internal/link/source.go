package link

// This file is docs/planning/PHASE-30 - LINK.md's "symbol sources": where LINK
// finds the global symbols the object modules refer to but don't define. A
// source can be govax's own tables (its shims and the P1 vector), a shareable
// image's global symbol table, or an object library; LINK searches its
// sources in order. The image it writes is the same whichever source
// resolved a symbol: a routine in a shareable image is referred to by the
// image's name and the routine's offset in it, which govax's RUN resolves
// against the real image if it's there, and against the shim registered
// for that offset otherwise.

// Definition is a global symbol a source defines.
type Definition struct {
	// Image names the shareable image the symbol is in, and Value is its
	// offset there. With no Image, Value is the symbol's absolute value,
	// as a system service's address in the P1 vector is.
	Image string
	Value uint32
	// Order is the symbol's place in its shareable image's global symbol
	// table, from 1; 0 if unknown. It orders the image's fixup cells
	// (fixup.go's orderCells).
	Order int
	// Module, from an object library, is a module that defines the
	// symbol. The link adds it, as real LINK does, and then the symbols
	// it refers to need defining too. A source returns the same *Input
	// every time for one module.
	Module *Input
}

// Match controls how the image activator checks a shareable image's
// global section ident against the one the image was linked with (the
// Linker manual, GSMATCH=).
type Match uint32

// Match controls, as ISD$K_MATxxx.
const (
	MatchAlways Match = 0 // ISD$K_MATALL: any ident
	MatchEqual  Match = 1 // ISD$K_MATEQU: the same ident
	MatchLEQ    Match = 2 // ISD$K_MATLEQ: the same major ident, and a minor ident at least as high
	MatchNever  Match = 3 // ISD$K_MATNEV: never
)

// SharedImage is what an image records about a shareable image it refers
// to, in the global section ISD real VMS maps it through: its size, and
// the global section ident and match control the image activator checks.
// govax's RUN doesn't use these, but real VMS does.
type SharedImage struct {
	Name    string
	Pages   uint32
	MajorID uint8
	MinorID uint32 // 24 bits
	Match   Match
	// Symbols and Psects are how many symbols and psects the image's
	// global symbol table defines, all of which a link that uses the image
	// takes in, and Sections how many image sections of its own it has
	// (global ones and its stack aside), which the link counts as its own:
	// a map reports these counts. They're 0 if unknown.
	Symbols, Psects, Sections int
	// Layout is the image's own image sections, in its header's order
	// (its global ones and its stack aside), which a link that places the
	// image at link time maps one by one, each through a global section
	// ISD of its own (testdata/link68's EXE1). nil if unknown.
	Layout []SharedSection
	// Based says the image was linked at a base address of its own
	// (BASE=): its sections' offsets are addresses, and its symbols are
	// absolute.
	Based bool
	// Ident is the image's global symbol table's module version (its
	// image ident: SHR1's "V1.0"), which real LINK read as a module's: an
	// image linked without a transfer address takes it when the image
	// comes first (testdata/link68's SHR2). "" if unknown.
	Ident string
	// Uses names the shareable images the image itself uses, from its
	// shareable image list, in order. An image linked against it uses
	// them too (SHR2, which uses SHR1, lists LIBRTL, which SHR1 uses).
	Uses []string
	// File is the file the image was read from, and Created and Creator
	// its global symbol table's creation time ("dd-MMM-yyyy hh:mm") and
	// language processor (the linker that made it), which a full map's
	// object module synopsis lists as the image's. "" if unknown.
	File, Created, Creator string
}

// SharedSection is one image section of a shareable image: where it is
// (its offset from the image's start, a page multiple), its size, and its
// ISD flags (copy on reference, demand zero, writable, and the section
// type in the top byte).
type SharedSection struct {
	Offset uint32
	Pages  uint32
	Flags  uint32
	// Fixups says it is the image's fixup section (ISD$V_FIXUPVEC).
	Fixups bool
	// Protected says it is a protected section (ISD$V_PROTECT), as a
	// section of vectors or of messages is. The map of an image linked
	// with the shareable image shows it "P-" (testdata/msg214b's
	// MB2.MAP), though no descriptor of that image repeats the flag.
	Protected bool
}

// size is the bytes from the image's start to the end of its last
// section: what it takes in an address space.
func (i SharedImage) size() uint32 {
	var end uint32

	for _, s := range i.Layout {
		end = max(end, s.Offset+s.Pages*blockSize)
	}

	return end
}

// SymbolSource finds global symbols the object modules don't define.
type SymbolSource interface {
	// Lookup returns the definition of the global symbol name. An error
	// means the source knows where name is but can't read it, and ends
	// the link rather than letting a later source define it.
	Lookup(name string) (Definition, bool, error)
	// Image returns what the source knows about the shareable image
	// name.
	Image(name string) (SharedImage, bool)
}

// FileCounter is a SymbolSource that reads files: Files counts those it
// has read, for a map's count of the link's files.
type FileCounter interface {
	Files() int
}

// TableSource is a SymbolSource made from tables.
type TableSource struct {
	Symbols map[string]Definition
	Images  map[string]SharedImage
	// File names the file the tables were read from, if any.
	File string
}

// Files implements FileCounter.
func (t *TableSource) Files() int {
	if t.File == "" {
		return 0
	}

	return 1
}

// Lookup implements SymbolSource.
func (t *TableSource) Lookup(name string) (Definition, bool, error) {
	d, ok := t.Symbols[name]

	return d, ok, nil
}

// Image implements SymbolSource.
func (t *TableSource) Image(name string) (SharedImage, bool) {
	i, ok := t.Images[name]
	if ok && i.File == "" {
		i.File = t.File
	}

	return i, ok
}
