package machine

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/link"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// LIB$FIND_IMAGE_SYMBOL's image activation (docs/planning/PHASE-158 -
// rounding out LIB.md, subtask 3; decisions D.3, D.6, and D.14). The routine
// (internal/librtl's fis.go) reads its arguments and reports what happened;
// this is the part that needs the activator: a shareable image activated
// while a program runs, and a symbol looked up in it.
//
// A program names a shareable image by a file name, which may be a logical
// name, and the image goes into its process's P0 space as RUN's activator
// puts a shareable image there (loadImage, then imageFixup and
// setImageProtection), at the high-water mark, with the images it needs
// that aren't active yet. Each joins the process's image list, so SHOW
// IMAGES and the debugger see it, and its initialization routines
// (LIB$INITIALIZE's, ICB.InitShare) are the caller's to run.
//
// What VMS 7.1 showed (testdata/lib158, the phase doc's V.2 to V.10 and
// V.20 to V.22):
//
//   - Each file name is activated once. The database is keyed by the name
//     uppercased (l158s finds L158S's copy), so only another name, a
//     logical name for the same file, activates a second copy. An image
//     RUN activated (LIBRTL, or an image the program was linked against)
//     isn't activated again.
//   - The images an image needs are activated with it, and shared: a later
//     call for one of them finds the copy already there.
//   - A relocatable symbol's value is its offset plus the image's base; a
//     constant's is its value.
//   - An image govax's shims stand for (LIBRTL, MTHRTL, HFSRTL, ...) has no
//     file: a routine's value is the address a G^ reference to it resolves
//     to (B01: G^LIB$GET_VM's), its shim, or the stub of a routine govax
//     lacks. Such an image has no transfer vector in memory, so the
//     distances between its symbols aren't VMS's (the census's
//     offsets). Its universal constants (LIBRTL's LIB$_ condition values,
//     say) aren't found: govax's table of its symbols doesn't say which
//     image defines a constant (unconfirmed what VMS gives).

// foundImage is an entry of LIB$FIND_IMAGE_SYMBOL's database
// (ImageProcess.found): an image activated from its file (icb), or one
// govax's shims stand for (emulated, its name, and icb the pages its link
// placed it on, if it did).
type foundImage struct {
	icb      *ICB
	emulated string

	// symbols is icb's global symbol table, read the first time a symbol
	// is looked up in it.
	symbols map[string]link.Definition
}

// FindImageSymbol is corevms.System.FindImageSymbol for p's process: the
// image file (a file name, its punctuation already refused), found with the
// default file specification defaultSpec ("" for SYS$SHARE:.EXE), and the
// value of symbol (its case as the caller wants it) there. The image is
// activated if this is the first time its name is asked for; then the
// result lists its initialization routines and those of the images
// activated with it. A symbol the image hasn't is corevms.ErrSymbolNotFound,
// with the initialization routines all the same; an image that can't be
// activated is a *corevms.ImageActivationError.
func (p *ImageProcess) FindImageSymbol(file, defaultSpec, symbol string) (corevms.ImageSymbol, error) {
	key := strings.ToUpper(strings.TrimSpace(file))

	var result corevms.ImageSymbol

	f, ok := p.found[key]
	if !ok {
		var err error

		if f, result.Inits, err = p.activateShareable(key, defaultSpec); err != nil {
			return result, err
		}

		if p.found == nil {
			p.found = map[string]*foundImage{}
		}

		p.found[key] = f
	}

	value, err := p.imageSymbol(f, symbol)
	result.Value = value

	return result, err
}

// activateShareable activates the shareable image name for FindImageSymbol,
// unless it is active already, and returns its database entry and the
// initialization routines of the images it activated, in the order they
// were activated (as RUN's driver calls them). An image that fails takes
// the images activated with it off the list; their pages stay until the
// next image's activation deletes P0.
func (p *ImageProcess) activateShareable(name, defaultSpec string) (*foundImage, []uint32, error) {
	if icb := p.findLoadedICB(name); icb != nil {
		f := &foundImage{icb: icb}
		if icb.File == "" { // pages a link placed for an image the shims stand for
			f.emulated = name
		}

		return f, nil, nil
	}

	if defaultSpec != "" {
		p.defaults = map[string]string{name: defaultSpec}
		defer func() { p.defaults = nil }()
	}

	before := len(p.ICBList)

	icb, err := p.loadImage(name, icbSecondary, nil)
	if errors.Is(err, errEmulated) {
		return &foundImage{emulated: name}, nil, nil
	}

	if err != nil {
		p.ICBList = p.ICBList[:before]
		p.noteMessages()

		return nil, nil, &corevms.ImageActivationError{Spec: activationSpec(name, err), Err: err}
	}

	added := p.ICBList[before:]

	for _, dep := range added {
		if err := p.imageFixup(dep); err != nil {
			p.ICBList = p.ICBList[:before]
			p.noteMessages()

			return nil, nil, &corevms.ImageActivationError{Spec: dep.Spec.Name, Err: err}
		}
	}

	var inits []uint32

	for _, dep := range added {
		p.setImageProtection(dep, true)

		if dep.InitShare != 0 {
			inits = append(inits, dep.InitShare)
		}
	}

	return &foundImage{icb: icb}, inits, nil
}

// activationSpec is the file specification LIB$_ACTIMAGE names for the
// image name, which failed with err: the last one RMS tried, as VMS 7.1
// showed it (`SIMVAX$DUA0:[L158B]L158NONE.EXE;`, V.20), for an image that
// isn't there; the name itself otherwise (unconfirmed).
func activationSpec(name string, err error) string {
	var nf *rms.ImageNotFoundError
	if errors.As(err, &nf) {
		return nf.Spec
	}

	return name
}

// imageSymbol is the value of symbol in the image f.
func (p *ImageProcess) imageSymbol(f *foundImage, symbol string) (uint32, error) {
	if f.emulated != "" {
		return p.emulatedSymbol(f.emulated, f.icb, symbol)
	}

	if f.symbols == nil {
		data, _, err := p.readShareable(f.icb.source)
		if err != nil {
			return 0, err
		}

		table, _, err := link.ReadShareableImage(data)
		if err != nil {
			return 0, err
		}

		f.symbols = table.Symbols
	}

	d, ok := f.symbols[symbol]
	if !ok {
		return 0, corevms.ErrSymbolNotFound
	}

	// A relocatable symbol (and any of a based image, whose values are
	// its addresses, its base 0) is in the image.
	if d.Image != "" {
		return f.icb.Base + d.Value, nil
	}

	return d.Value, nil
}

// emulatedSymbol is the value of symbol in library, an image govax's shims
// stand for: where a G^ reference to its transfer-vector entry resolves, or
// for an image its link placed (placed, its pages; nil if none), the entry
// in the vector there.
func (p *ImageProcess) emulatedSymbol(library string, placed *ICB, symbol string) (uint32, error) {
	offset, ok := uint32(0), false

	for _, e := range ShimTable {
		if e.Library == library && e.Name == symbol {
			offset, ok = e.Offset, true

			break
		}
	}

	if !ok {
		s, known := vmsdef.ImageSymbols[symbol]
		if !known || s.Image != library {
			return 0, corevms.ErrSymbolNotFound
		}

		offset = s.Value
	}

	if placed != nil {
		return placed.Base + offset, nil
	}

	return p.resolveFixupTarget(&SHR{Name: library}, offset)
}
