package plirtl

import (
	"io/fs"
	"strings"
)

//go:generate go run ./mkplirtl

// Name is the image's name, as a program's list of shareable images names
// it.
const Name = "PLIGRTL"

// Files holds the library's sources (mar/*.mar, the message source file
// mar/pligmsg.msg, and plirtl.opt) and the built image (plirtl.exe).
//
// Which build embeds them, and how, is embed_files.go's and
// embed_zip.go's (internal/embedzip).
var Files fs.FS = files

// The files' names in Files. On the system volume (internal/sysvol) the
// options file and the image are named for the image, PLIGRTL.OPT and
// PLIGRTL.EXE.
const (
	OptionsFile = "plirtl.opt"
	ImageFile   = "plirtl.exe"
	SourceDir   = "mar"
)

// image is the embedded image's contents.
var image = mustRead(ImageFile)

// Image returns the embedded PLIGRTL.EXE's contents, and true, if
// name is PLIGRTL (in any case). The bytes are shared: the caller
// must not change them.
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
		panic("plirtl: " + err.Error())
	}

	return data
}
