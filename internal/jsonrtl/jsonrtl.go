package jsonrtl

import (
	"io/fs"
	"strings"
)

//go:generate go run ./mkjsonrtl

// Name is the name of the image, as the list of shareable images in a
// program names it.
const Name = "JSONRTL"

// Prefix starts the name of every routine in the library. LINK asks the
// image about a name only if the name starts with it.
const Prefix = "JSON$"

// Files holds the sources of the library (src/*.mar and jsonrtl.opt), the
// procedure that builds it on govax (buildjsonrtl.com), and the built
// image (jsonrtl.exe).
//
// embed_files.go and embed_zip.go decide which build embeds them, and how
// (internal/embedzip).
var Files fs.FS = files

// The names of the files in Files.
const (
	OptionsFile   = "jsonrtl.opt"
	ImageFile     = "jsonrtl.exe"
	SourceDir     = "src"
	MacroFile     = "jsonmac.mar"
	ProcedureFile = "buildjsonrtl.com"
)

// image is the contents of the embedded image.
var image = mustRead(ImageFile)

// Image returns the contents of the embedded JSONRTL.EXE, and true, if
// name is JSONRTL (in any case). It is the last place that a shareable
// image locator looks (rms.ImageLocator.Builtin). The bytes are shared:
// the caller must not change them.
func Image(name string) ([]byte, bool) {
	if !strings.EqualFold(strings.TrimSpace(name), Name) {
		return nil, false
	}

	return image, true
}

// mustRead reads one of the embedded files, which is there by
// construction.
func mustRead(name string) []byte {
	data, err := fs.ReadFile(Files, name)
	if err != nil {
		panic("jsonrtl: " + err.Error())
	}

	return data
}
