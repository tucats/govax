package jsonrtl

import (
	"io/fs"
	"path"
	"sort"
	"strings"
)

//go:generate go run ./mkjsonrtl

// Name is the name of the image, as the list of shareable images in a
// program names it.
const Name = "JSONRTL"

// Prefix starts the name of every routine in the library. LINK asks the
// image about a name only if the name starts with it.
const Prefix = "JSON$"

// Files holds the sources of the library (src/*.mar, src/jsonmsg.msg, and
// jsonrtl.opt), the procedure that builds it on govax (buildjsonrtl.com),
// the built image (jsonrtl.exe), the library's message file
// (jsonmsg.exe), and the examples (examples/*): a sample program in
// MACRO-32, Fortran, and PL/I, the JSON file that they read, the
// procedure that builds and runs them, and README.TXT.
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
	ExampleDir    = "examples"
)

// The library's messages
// (docs/planning/PHASE-214 - message utility.md, Decision 15).
//
// MessageSource, in SourceDir, is the message source file: the
// library's conditions and the text of each. The Message utility
// compiles it, and the module is linked into JSONRTL.EXE, so that a
// program that uses the library finds the text of a JSON condition.
//
// MessageFile is the same module linked alone, a message file: the
// image that SET MESSAGE takes, for the text of a JSON status after the
// program has ended. It is SYS$MESSAGE:JSONMSG.EXE on the system
// volume, and MessageName is its image name.
const (
	MessageSource = "jsonmsg.msg"
	MessageFile   = "jsonmsg.exe"
	MessageName   = "JSONMSG"
)

// MessageImage returns the contents of the embedded JSONMSG.EXE. The
// bytes are shared: the caller must not change them.
func MessageImage() []byte { return messageImage }

// messageImage is the contents of the embedded message file.
var messageImage = mustRead(MessageFile)

// ExampleFiles returns the names, in Files, of the files of the
// library's directory on the system volume,
// SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]: the library's sources, the options
// and the procedure that build it, and the examples. VolumeName gives
// each one's name there.
func ExampleFiles() []string {
	var names []string

	for _, dir := range []string{SourceDir, ExampleDir} {
		entries, err := fs.ReadDir(Files, dir)
		if err != nil {
			panic("jsonrtl: " + err.Error()) // embedded, so there by construction
		}

		for _, e := range entries {
			if !e.IsDir() {
				names = append(names, path.Join(dir, e.Name()))
			}
		}
	}

	sort.Strings(names)

	return append(names, OptionsFile, ProcedureFile)
}

// VolumeName is the name on the system volume of the file that Files
// calls name: its last part, in upper case.
func VolumeName(name string) string {
	return strings.ToUpper(path.Base(name))
}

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
