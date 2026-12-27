package dclshr

import (
	"io/fs"
	"path"
	"strings"
)

//go:generate go run ./mkdclshr

// Name is the shareable image's name, as a program's list of shareable
// images names it.
const Name = "DCLSHR"

// Files holds the sources, the options files, the build procedure, and
// the built images.
//
// Which build embeds them, and how, is embed_files.go's and
// embed_zip.go's (internal/embedzip).
var Files fs.FS = files

// The files' names in Files.
const (
	SourceDir      = "src"
	OptionsFile    = "dclshr.opt"
	TypeOptions    = "type.opt"
	ImageFile      = "dclshr.exe"
	TypeImageFile  = "type.exe"
	ProcedureFile  = "builddclshr.com"
	ReadmeFile     = "readme.txt"
	MyTypeFile     = "mytype.cld"
	TypeSourceName = "TYPE"
)

// image and typeImage are the embedded images' contents.
var (
	image     = mustRead(ImageFile)
	typeImage = mustRead(TypeImageFile)
)

// Image returns the embedded DCLSHR.EXE's contents, and true, if name is
// DCLSHR (in any case). The bytes are shared: the caller must not change
// them.
func Image(name string) ([]byte, bool) {
	if !strings.EqualFold(strings.TrimSpace(name), Name) {
		return nil, false
	}

	return image, true
}

// TypeImage returns TYPE.EXE's contents. The bytes are shared: the caller
// must not change them.
func TypeImage() []byte { return typeImage }

// SourceFile is the name in Files of the source of an object module, by
// its name: src/dclfiles.pli for DCLFILES, src/dclshr_vector.mar for
// DCLSHR_VECTOR. mar says which: a MACRO module or a PL/I one.
func SourceFile(name string, mar bool) string {
	ext := ".pli"
	if mar {
		ext = ".mar"
	}

	return path.Join(SourceDir, strings.ToLower(name)+ext)
}

// IncludeFile is the name in Files of an include file, as a %INCLUDE
// statement names it ('DCLSHR.INC'): src/dclshr.inc.
func IncludeFile(name string) string {
	return path.Join(SourceDir, strings.ToLower(name))
}

// mustRead reads one of the embedded files, which is there by
// construction.
func mustRead(name string) []byte {
	data, err := fs.ReadFile(Files, name)
	if err != nil {
		panic("dclshr: " + err.Error())
	}

	return data
}
