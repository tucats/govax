package ftnrtl

import (
	"io/fs"
	"strings"
)

//go:generate go run ./mkftnrtl

// Name is the image's name, as a program's list of shareable images
// names it.
const Name = "FTNRTL"

// Files holds the library's sources (mar/*.mar, the message source file
// mar/ftnmsg.msg, and ftnrtl.opt) and the built image (ftnrtl.exe).
//
// Which build embeds them, and how, is embed_files.go's and
// embed_zip.go's (internal/embedzip).
var Files fs.FS = files

// The files' names in Files.
const (
	OptionsFile = "ftnrtl.opt"
	ImageFile   = "ftnrtl.exe"
	SourceDir   = "mar"
)

// image is the embedded image's contents.
var image = mustRead(ImageFile)

// Image returns the embedded FTNRTL.EXE's contents, and true, if name
// is FTNRTL (in any case); it is a shareable image locator's last place
// to look (rms.ImageLocator.Builtin). The bytes are shared: the caller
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
		panic("ftnrtl: " + err.Error())
	}

	return data
}
