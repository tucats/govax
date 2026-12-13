package machine

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/builtinimage"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/rtlimage"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// Finding a program's shareable images (docs/planning/PHASE-68 - link shareable
// images.md, subtask 10): rms.ImageLocator's rules, with govax's shims
// standing for the images they emulate. Both loaders use it, the copying
// one (imageLoad) and the mapping one (imageMap); LINK uses the same
// locator without the shims.

// errEmulated is a shareable image's load when govax's shims stand for
// it: there is no file to load, and its references resolve to the shims
// (resolveFixupTarget).
var errEmulated = errors.New("emulated by govax's shims")

// ImageLocator is the locator of shareable images for a process whose
// volumes and logical names are session's: the host library directory, the shims of ShimTable, and last the
// images built into govax (FTNRTL, PLIGRTL: internal/builtinimage).
func (m *Machine) ImageLocator(session *rms.Session) rms.ImageLocator {
	return rms.ImageLocator{
		Session: session, Library: m.libraryDir(),
		Emulated: Emulated, Builtin: builtinimage.Find,
	}
}

// FindShareableImage finds the shareable image name for process 1, as RUN
// does.
func (m *Machine) FindShareableImage(name string) (rms.FoundImage, error) {
	return m.ImageLocator(m.Hooks.Session()).Find(name)
}

// Emulated reports whether govax stands for the shareable image name:
// some entry of ShimTable is in it, or it is one of VMS's run-time
// libraries (runtimeLibraries). A library govax has an image of
// (internal/rtlimage) isn't: the locator finds its file, in SYS$SHARE or
// built into govax, as it finds any other.
func Emulated(name string) bool {
	name = strings.ToUpper(strings.TrimSpace(name))

	if _, ok := rtlimage.Find(name); ok {
		return false
	}

	if runtimeLibraries[name] {
		return true
	}

	for _, e := range ShimTable {
		if e.Library == name {
			return true
		}
	}

	return false
}

// runtimeLibraries are VMS's run-time libraries, the shareable images in
// SYS$SHARE that DIGITAL's compilers' programs use, that govax has no
// image of: govax stands for each, its routines that no shim stands for resolving
// to a stub that signals NOTIMPL (resolveFixupTarget). A DEC C program names MTHRTL
// and CMA$TIS_SHR whether or not it calls them (testdata/exe's
// simple.exe), so a missing file of one of these can't stop activation
// as a missing image of the user's does. The list is of VMS 7's
// libraries, unconfirmed beyond the images testdata names.
var runtimeLibraries = map[string]bool{
	"BASRTL": true, "BASRTL2": true, "CMA$RTL": true, "CMA$OPEN_RTL": true,
	"CMA$TIS_SHR": true, "COBRTL": true, "DECC$SHR": true, "DPML$SHR": true,
	"FORRTL": true, "FORRTL2": true, "LIBRTL2": true,
	"MTHRTL": true, "PASRTL": true, "PLIRTL": true, "UVMTHRTL": true,
	"VAXCRTL": true, "VAXCRTLG": true, "VMTHRTL": true,
	// SECURESHR's protected image, which a program VMS 7.1's LINK linked
	// against SECURESHR names too (testdata/prot93/vax/round3's map);
	// securertl stands for both.
	"SECURESHRP": true,
	// govax's own host file system library (internal/hfsrtl): a program
	// linked against a later govax's HFSRTL, calling an entry this one
	// lacks, gets the unresolved stub's NOTIMPL at that call.
	"HFSRTL": true,
}

// librarySetting is the setting naming the host library directory
// (dclcmd's LibrarySetting).
const librarySetting = "vax.library"

// libraryDir is the host directory of VMS's library files: the hook's,
// or else the vax.library setting's.
func (m *Machine) libraryDir() string {
	if m.Hooks.LibraryDir != nil {
		return m.Hooks.LibraryDir()
	}

	return settings.Get(librarySetting)
}

// session is the session p's process finds files through: its own, or
// else DCL's.
func (p *ImageProcess) session() *rms.Session {
	if env := p.process(); env != nil && env.Session != nil {
		return env.Session
	}

	return p.m.Hooks.Session()
}

// findShareable finds p's process's shareable image fn: errEmulated when
// the shims stand for it, an *rms.ImageNotFoundError when nothing has it.
//
// The volumes are searched with the default file specification
// SYS$SHARE:.EXE, or the one LIB$FIND_IMAGE_SYMBOL gave for fn
// (ImageProcess.defaults).
//
// For a main image installed with privileges (privilegedMain), only
// executive- and kernel-mode logical names lead to the file, never the
// host, and the file must be a known image, else *PrivInstallError, as
// VMS 7.1's activator did (docs/planning/PHASE-159 - WHAT utility.md,
// V.9). The images govax carries, emulated or built in, count as known:
// they are part of the system, as VMS's installed RTLs are.
func (p *ImageProcess) findShareable(fn string) (rms.FoundImage, error) {
	privileged := p.privilegedMain()

	session := p.session()
	if privileged {
		session = session.InnerModes(lnm.Executive)
	}

	locator := p.m.ImageLocator(session)
	locator.Default = p.defaults[fn]
	locator.VolumesOnly = privileged

	found, err := locator.Find(fn)

	switch {
	case err != nil:
		return rms.FoundImage{}, err
	case found.Emulated:
		return rms.FoundImage{}, errEmulated
	case privileged && found.Builtin == nil && !p.process().KnownImage(found.Location.Physical):
		return rms.FoundImage{}, &PrivInstallError{Image: strings.ToUpper(strings.TrimSpace(fn)), File: found.Location.Physical}
	}

	return found, nil
}

// privilegedMain reports whether p's main image, loaded first, is
// installed with privileges (corevms.Environment.PrivilegedImage).
func (p *ImageProcess) privilegedMain() bool {
	main := p.FindMainICB()
	env := p.process()

	return main != nil && env != nil && env.PrivilegedImage(main.Spec.Name)
}

// PrivInstallError is a shareable image, found, that a main image
// installed with privileges can't use, as it isn't a known image: DCL
// shows the image (ACTIMAGE), its file (IMGNAME), and SS$_PRIVINSTALL
// (docs/planning/PHASE-159 - WHAT utility.md, V.9).
type PrivInstallError struct {
	Image, File string
}

func (e *PrivInstallError) Error() string {
	return fmt.Sprintf("shareable image %s (%s) must be installed to run privileged image", e.Image, e.File)
}

// Unwrap gives the system's status, SS$_PRIVINSTALL.
func (e *PrivInstallError) Unwrap() error {
	return vmserrors.New(vmsdef.Symbols["SS$_PRIVINSTALL"])
}

// readShareable reads the shareable image found, returning where it is.
func (p *ImageProcess) readShareable(found rms.FoundImage) ([]byte, imageSpec, error) {
	loc := found.Location

	switch {
	case found.Builtin != nil:
		return found.Builtin, imageSpec{Name: loc.Name}, nil

	case loc.Host:
		data, err := p.m.Paths.ReadFile(loc.Name)

		return data, hostImageSpec(loc.Name), err
	}

	data, located, err := p.session().ReadImageFile(loc)

	return data, imageSpec{Name: located.Physical}, err
}
