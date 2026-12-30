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

	// Messages, if not empty, names the library's message source file
	// without its type (hfsmsg for src/hfsmsg.msg): the conditions that
	// are the library's own and the text of each. The Message utility
	// compiles it, and the module is linked into the image, so that a
	// program that uses the library finds the text
	// (docs/planning/PHASE-214 - message utility.md, Decision 15). The
	// same module linked alone is the library's message file
	// (MessageFile), SYS$MESSAGE:HFSMSG.EXE on the system volume, which
	// SET MESSAGE takes.
	Messages string
}

// MessageSource is the name in Files of lib's message source file
// (src/hfsmsg.msg), or "" for a library with no messages of its own.
func (lib Library) MessageSource() string {
	if lib.Messages == "" {
		return ""
	}

	return SourceDir + "/" + lib.Messages + ".msg"
}

// MessageFile is the name in Files of lib's message file (hfsmsg.exe),
// or "" for a library with no messages of its own.
func (lib Library) MessageFile() string {
	if lib.Messages == "" {
		return ""
	}

	return lib.Messages + ".exe"
}

// MessageName is the image name of lib's message file (HFSMSG), or "".
func (lib Library) MessageName() string { return strings.ToUpper(lib.Messages) }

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
	{Name: "HFSRTL", Prefix: "hfs", Messages: "hfsmsg"},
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
// Prefix's), sorted, and then of its message source file, if it has
// one.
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

	if source := lib.MessageSource(); source != "" {
		names = append(names, source)
	}

	return names
}
