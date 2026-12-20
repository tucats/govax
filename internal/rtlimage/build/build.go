// Package build makes govax's run-time library images from their
// sources (internal/rtlimage) and checks them. Build assembles each MACRO
// module with the RTLSHIM macros and links them into a shareable image,
// as a library's build procedure does:
//
//	$ LIBRARY/CREATE/MACRO RTLSHIM RTLSHIM
//	$ MACRO LIB_VECTOR+RTLSHIM/LIBRARY
//	  ... each module LIBRTL.OPT names ...
//	$ LINK/SHAREABLE=LIBRTL/NOSYSLIB/NOTRACEBACK LIBRTL/OPTIONS
//
// The work is internal/rtlbuild's, which FTNRTL's and PLIGRTL's builds
// share. Check holds an image to what it must be: VMS's symbols at VMS's
// offsets, and behind each entry a stub for a routine govax has in Go, or
// a routine in VAX code for one it doesn't
// (docs/planning/PHASE-175 - RTL images.md, B.7).
package build

import (
	"encoding/binary"
	"fmt"
	"io/fs"
	"slices"
	"time"

	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/rtlbuild"
	"github.com/tucats/govax/internal/rtlimage"
	"github.com/tucats/govax/internal/vmsimage"
)

// buildTime is each module's creation time and the link time, fixed so
// the same sources always make the same image.
var buildTime = time.Date(2026, time.December, 13, 0, 0, 0, 0, time.UTC)

// Build builds lib's image from the sources in fsys (laid out as
// rtlimage.Files are) and returns it, naming the assembler and linker
// with govax's version ("" for none).
func Build(fsys fs.FS, lib rtlimage.Library, version string) ([]byte, error) {
	return rtlbuild.Build(fsys, rtlbuild.Library{
		Name:         lib.Name,
		OptionsFile:  lib.OptionsFile(),
		SourceDir:    rtlimage.SourceDir,
		Time:         buildTime,
		MacroLibrary: rtlimage.MacroSource,
		NoTraceback:  true,
	}, version)
}

// Entry is one entry an image must have: a routine or table at Offset in
// its transfer vector.
type Entry struct {
	Name   string
	Offset uint32

	// Code says what is behind a routine's entry: a stub for its Go
	// version (Shim), or a routine in VAX code (Native).
	Code Code

	// JSB marks a routine reached by JSB, KeepR0 one whose stub keeps its
	// caller's R0 (LIB$SIGNAL), and Data a table, whose bytes are these.
	JSB    bool
	KeepR0 bool
	Data   []byte
}

// Code is what is behind a routine's vector entry.
type Code int

const (
	// Shim is a stub that hands the call to the routine's Go version.
	Shim Code = iota

	// Native is a routine in VAX code.
	Native
)

// Expect is what an image must hold, for Check.
type Expect struct {
	// Number is the library's number, the high word of its stubs' keys
	// (corevms.RTLImages).
	Number uint32

	// Symbols are the universal symbols VMS's image defines, each at its
	// offset there (vmsdef.ImageSymbols); the image must define each at
	// the same offset.
	Symbols map[string]uint32

	// Entries are govax's routines and tables in the library.
	Entries []Entry

	// Signals says the library raises its routines' conditions in its own
	// code (MTHRTL), so every stub must have an error path; otherwise
	// none may.
	Signals bool
}

// Check checks image against want and returns what's wrong, nothing if
// all is well:
//
//   - every symbol of VMS's is a universal symbol at VMS's offset;
//   - each of govax's Go routines has a stub of its kind (CALL, JSB, or
//     keeping R0) behind its entry, whose key names that library and
//     offset; each native routine has VAX code there, not a stub; each
//     table has its bytes;
//   - no stub behind any entry has another entry's key, so a copied line
//     that forgot to change its offset is caught.
func Check(image []byte, want Expect) []error {
	img, err := vmsimage.ReadImage(image)
	if err != nil {
		return []error{err}
	}

	gst, err := universalSymbols(img)
	if err != nil {
		return []error{err}
	}

	var errs []error

	for _, name := range sortedKeys(want.Symbols) {
		s, ok := gst[name]
		if !ok {
			errs = append(errs, fmt.Errorf("%s: not a universal symbol of the image", name))
		} else if s.Value != want.Symbols[name] {
			errs = append(errs, fmt.Errorf("%s: at ^X%X, VMS's is at ^X%X", name, s.Value, want.Symbols[name]))
		}
	}

	r := reader{img: img, data: image}

	for _, e := range want.Entries {
		errs = append(errs, r.checkEntry(e, want.Number, want.Signals)...)
	}

	// Every entry the GST names: a stub's key must be its own.
	for _, name := range sortedKeys(gst) {
		s := gst[name]
		if !s.HasEntryMask() {
			continue
		}

		if st, ok := r.stubAt(s.Value); ok && st.key != want.Number<<16|s.Value {
			errs = append(errs, fmt.Errorf("%s (^X%X): its stub's key is ^X%X, want ^X%X", name, s.Value, st.key, want.Number<<16|s.Value))
		}
	}

	return errs
}

// universalSymbols decodes img's global symbol table: its defined
// symbols by name.
func universalSymbols(img *vmsimage.Image) (map[string]*obj.Symbol, error) {
	if len(img.GST) == 0 {
		return nil, fmt.Errorf("the image has no global symbol table")
	}

	m, err := obj.Decode(img.GST)
	if err != nil {
		return nil, fmt.Errorf("the global symbol table: %w", err)
	}

	out := map[string]*obj.Symbol{}

	for _, s := range m.Symbols() {
		if s.Defined() {
			out[s.Name] = s
		}
	}

	return out, nil
}

// reader reads an image's bytes by their offset in the image.
type reader struct {
	img  *vmsimage.Image
	data []byte
}

// stub is what a stub holds: its key, and its kind.
type stub struct {
	key    uint32
	jsb    bool
	keepR0 bool

	// signals marks a stub with an error path, which raises the
	// condition its routine reports ($RTL_SHIM_SIGNAL's).
	signals bool
}

// The stubs' bytes, from RTLSHIM.MAR: a CALL routine's after its entry
// mask, MOVL I^#key,R0 (D0 8F key 50), XFC #6, RET; one keeping R0
// first pushes it (DD 50); a JSB routine's PUSHL I^#key (DD 8F key),
// XFC #7, RSB.
//
// A stub with an error path ($RTL_SHIM_SIGNAL, $RTL_JSB_SHIM_SIGNAL) has
// BVS .+1 (1D 01) between the XFC and its RET or RSB, then its CALLS of
// the error routine.
var (
	callStub    = []byte{0xD0, 0x8F, 0, 0, 0, 0, 0x50, 0xFC, 0x06, 0x04}
	r0Stub      = append([]byte{0xDD, 0x50}, callStub...)
	jsbStub     = []byte{0xDD, 0x8F, 0, 0, 0, 0, 0xFC, 0x07, 0x05}
	callSigStub = []byte{0xD0, 0x8F, 0, 0, 0, 0, 0x50, 0xFC, 0x06, 0x1D, 0x01, 0x04, 0xFB, 0x03}
	jsbSigStub  = []byte{0xDD, 0x8F, 0, 0, 0, 0, 0xFC, 0x07, 0x1D, 0x01, 0x05, 0xFB, 0x04}
)

// matches reports whether b starts with pattern, the key's four bytes
// (at keyAt) aside, and returns the key.
func matches(b, pattern []byte, keyAt int) (uint32, bool) {
	if len(b) < len(pattern) {
		return 0, false
	}

	for i, p := range pattern {
		if i >= keyAt && i < keyAt+4 {
			continue
		}

		if b[i] != p {
			return 0, false
		}
	}

	return binary.LittleEndian.Uint32(b[keyAt:]), true
}

// target follows the vector entry at offset to its routine: the
// routine's first instruction (past its mask, for a CALL routine) and
// whether the entry was a JSB one. The forms are RTLSHIM.MAR's: mask and
// JMP L^ (a longword displacement, mode EF), JMP L^ alone, and mask and
// BRW.
func (r reader) target(offset uint32) (uint32, bool, bool) {
	b := r.img.At(r.data, offset, 8)
	if b == nil {
		b = r.img.At(r.data, offset, 5)
	}

	switch {
	case len(b) >= 8 && b[2] == 0x17 && b[3] == 0xEF: // mask, JMP L^
		return offset + 8 + binary.LittleEndian.Uint32(b[4:]), false, true
	case len(b) >= 6 && b[0] == 0x17 && b[1] == 0xEF: // JMP L^
		return offset + 6 + binary.LittleEndian.Uint32(b[2:]), true, true
	case len(b) >= 5 && b[2] == 0x31: // mask, BRW
		return offset + 5 + uint32(int32(int16(binary.LittleEndian.Uint16(b[3:])))), false, true
	}

	return 0, false, false
}

// dataAt returns the n bytes at offset: the file's, or zeros where a
// demand-zero section holds them (LBRSHR's two longwords, all zeros,
// whose page the linker leaves out of the file), or nil if no section
// does.
func (r reader) dataAt(offset uint32, n int) []byte {
	if b := r.img.At(r.data, offset, n); b != nil {
		return b
	}

	for _, d := range r.img.ISDs {
		start, end := d.Address(), d.Address()+uint32(d.Pages)*vmsimage.BlockSize
		if d.Flags&vmsimage.ISDFlagDZRO != 0 && offset >= start && uint64(offset)+uint64(n) <= uint64(end) {
			return make([]byte, n)
		}
	}

	return nil
}

// stubAt returns the stub behind the vector entry at offset, and true,
// or false if the entry leads to something else (a native routine).
func (r reader) stubAt(offset uint32) (stub, bool) {
	at, jsb, ok := r.target(offset)
	if !ok {
		return stub{}, false
	}

	b := r.img.At(r.data, at, len(callSigStub))
	if b == nil {
		return stub{}, false
	}

	if jsb {
		if key, ok := matches(b, jsbSigStub, 2); ok {
			return stub{key: key, jsb: true, signals: true}, true
		}

		key, ok := matches(b, jsbStub, 2)

		return stub{key: key, jsb: true}, ok
	}

	if key, ok := matches(b, callSigStub, 2); ok {
		return stub{key: key, signals: true}, true
	}

	if key, ok := matches(b, callStub, 2); ok {
		return stub{key: key}, true
	}

	key, ok := matches(b, r0Stub, 4)

	return stub{key: key, keepR0: true}, ok
}

// checkEntry checks the entry e of library number in the image; signals
// is whether its stub must have an error path (Expect.Signals).
func (r reader) checkEntry(e Entry, number uint32, signals bool) []error {
	where := fmt.Sprintf("%s (^X%X)", e.Name, e.Offset)

	if e.Data != nil {
		got := r.dataAt(e.Offset, len(e.Data))
		if !slices.Equal(got, e.Data) {
			return []error{fmt.Errorf("%s: the table's bytes aren't govax's", where)}
		}

		return nil
	}

	if _, _, ok := r.target(e.Offset); !ok {
		return []error{fmt.Errorf("%s: no vector entry there", where)}
	}

	st, isStub := r.stubAt(e.Offset)

	switch {
	case e.Code == Native && isStub:
		return []error{fmt.Errorf("%s: a stub, but the routine is in VAX code", where)}
	case e.Code == Native:
		return nil
	case !isStub:
		return []error{fmt.Errorf("%s: not a stub, but govax has the routine in Go", where)}
	case st.key != number<<16|e.Offset:
		return []error{fmt.Errorf("%s: the stub's key is ^X%X, want ^X%X", where, st.key, number<<16|e.Offset)}
	case st.jsb != e.JSB:
		return []error{fmt.Errorf("%s: JSB entry %v, want %v", where, st.jsb, e.JSB)}
	case st.keepR0 != e.KeepR0:
		return []error{fmt.Errorf("%s: keeps R0 %v, want %v", where, st.keepR0, e.KeepR0)}
	case st.signals != signals:
		return []error{fmt.Errorf("%s: an error path %v, want %v", where, st.signals, signals)}
	}

	return nil
}

// sortedKeys returns m's keys in order, so the errors come in an order
// that doesn't change from run to run.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	return keys
}
