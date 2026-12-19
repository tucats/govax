// Package rtlimage is govax's run-time library images: LIBRTL.EXE,
// MTHRTL.EXE, LBRSHR.EXE, and the others VMS keeps in SYS$SHARE, as
// shareable images govax links from MACRO-32 sources
// (docs/planning/PHASE-175 - RTL images.md). Each has VMS's transfer
// vector, every routine at the offset VMS's image has it, so a program
// linked against VMS's library runs against govax's. Behind most entries
// is a stub whose XFC hands the call to the routine's Go version
// (internal/librtl, internal/mthrtl, ...), by a key naming the library
// and the offset (corevms/rtlkey.go). A routine moved to VAX code is
// simply that routine in the sources.
//
// The images run only on govax: the XFC means nothing on a real VAX.
//
// The package holds, for every library:
//
//	src/rtlshim.mar       the macros the sources are made of: the
//	                      vector's entries and the stubs
//	src/<prefix>_*.mar    the library's modules (lib_vector.mar,
//	                      lib_shims.mar, ...)
//	<name>.opt            the LINK options that make the image
//	build<name>.com       the DCL procedure that builds it on govax
//	<name>.exe            the image, built from them and committed
//
// "go generate ./internal/rtlimage" rebuilds every image with govax's own
// assembler and linker (internal/rtlimage/build, over internal/rtlbuild),
// and a test checks that each committed image is what its sources build
// and that its vector matches VMS's and govax's Go routines.
//
// The package is a leaf: it only embeds the files and finds an image by
// name, so the image locator (internal/builtinimage) and the system
// volume (internal/sysvol) can read them without importing the libraries'
// Go routines.
package rtlimage

import (
	"io/fs"
	"strings"
	"sync"
)

//go:generate go run ./mkrtl

// Library describes one of the images.
type Library struct {
	// Name is the image's name, as a program's list of shareable images
	// names it (LIBRTL).
	Name string

	// Prefix starts the names of the library's source modules (lib for
	// lib_vector.mar).
	Prefix string

	// Signals says the library raises its routines' own conditions in its
	// VAX code, as MTHRTL does: each stub has an error path that calls
	// the library's error routine (RTLSHIM.MAR's $RTL_SHIM_SIGNAL).
	Signals bool
}

// OptionsFile is lib's LINK options file in Files (librtl.opt).
func (lib Library) OptionsFile() string { return strings.ToLower(lib.Name) + ".opt" }

// ImageFile is lib's image in Files (librtl.exe).
func (lib Library) ImageFile() string { return strings.ToLower(lib.Name) + ".exe" }

// BuildProcedure is the DCL procedure in Files that builds lib on govax
// (buildlibrtl.com), BUILDLIBRTL.COM in SYS$SOURCES.
func (lib Library) BuildProcedure() string { return "build" + strings.ToLower(lib.Name) + ".com" }

// Libraries are the images, in the order they're built. A library joins
// the list when its sources and image are committed.
var Libraries = []Library{
	{Name: "LIBRTL", Prefix: "lib"},
	{Name: "LIBRTL2", Prefix: "lib2"},
	{Name: "MTHRTL", Prefix: "mth", Signals: true},
	{Name: "LBRSHR", Prefix: "lbr"},
	{Name: "SECURESHRP", Prefix: "secp"},
	{Name: "SECURESHR", Prefix: "sec"},
	{Name: "HFSRTL", Prefix: "hfs"},
	{Name: "DECC$SHR", Prefix: "dec"},
	{Name: "CMA$TIS_SHR", Prefix: "cma"},
	{Name: "MOUNTSHR", Prefix: "mnt"},
	{Name: "DISMNTSHR", Prefix: "dmt"},
}

// SourceDir is the directory of the MACRO sources in Files, and
// MacroSource the source of the macros they use (RTLSHIM.MAR on the
// system volume).
const (
	SourceDir   = "src"
	MacroSource = "rtlshim.mar"
)

// Files holds the sources, options files, and images. Which build
// embeds them, and how, is embed_files.go's and embed_zip.go's
// (internal/embedzip).
var Files fs.FS = files

// Find returns the library named name (in any case), and true, or false
// if there is no such library.
func Find(name string) (Library, bool) {
	name = strings.TrimSpace(name)

	for _, lib := range Libraries {
		if strings.EqualFold(name, lib.Name) {
			return lib, true
		}
	}

	return Library{}, false
}

// Image returns the committed image of the library named name, and
// true, or false if there is no such library. The bytes are read once
// and shared: the caller must not change them.
func Image(name string) ([]byte, bool) {
	lib, ok := Find(name)
	if !ok {
		return nil, false
	}

	images.Lock()
	defer images.Unlock()

	if data, ok := images.read[lib.Name]; ok {
		return data, true
	}

	data, err := fs.ReadFile(Files, lib.ImageFile())
	if err != nil {
		panic("rtlimage: " + err.Error()) // embedded, so there by construction
	}

	if images.read == nil {
		images.read = map[string][]byte{}
	}

	images.read[lib.Name] = data

	return data, true
}

// images are the images Image has read, by library name: each is read
// from Files once, however many programs map it.
var images struct {
	sync.Mutex
	read map[string][]byte
}

// Sources returns the names in Files of lib's MACRO modules (its
// Prefix's), sorted.
func Sources(lib Library) []string {
	entries, err := fs.ReadDir(Files, SourceDir)
	if err != nil {
		panic("rtlimage: " + err.Error())
	}

	var names []string

	for _, e := range entries {
		if strings.HasPrefix(e.Name(), lib.Prefix+"_") && strings.HasSuffix(e.Name(), ".mar") {
			names = append(names, SourceDir+"/"+e.Name())
		}
	}

	return names
}
