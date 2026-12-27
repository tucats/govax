package pcalc

import (
	"io/fs"
	"path"
	"strings"
)

//go:generate go run ./mkpcalc

// Files holds PCALC's sources, include files, the build procedure, and the
// built image.
//
// Which build embeds them, and how, is embed_files.go's and
// embed_zip.go's (internal/embedzip).
var Files fs.FS = files

// The files' names in Files.
const (
	SourceDir     = "src"
	OrderFile     = "src/compiles.txt"
	ImageFile     = "pcalc.exe"
	ProcedureFile = "buildpcalc.com"
)

// Image returns PCALC.EXE's contents. The bytes are shared: the caller
// must not change them.
func Image() []byte { return mustRead(ImageFile) }

// Sources returns PCALC's sources by name, uppercase, in the order they are
// compiled, read from fsys (laid out as Files is): PCPLATFORM first, PCALC,
// the main program, last.
func Sources(fsys fs.FS) ([]string, error) {
	text, err := fs.ReadFile(fsys, OrderFile)
	if err != nil {
		return nil, err
	}

	return strings.Fields(strings.ToUpper(string(text))), nil
}

// SourceFile is the name in Files of a source: src/pcvalues.pli for
// PCVALUES.
func SourceFile(name string) string {
	return path.Join(SourceDir, strings.ToLower(name)+".pli")
}

// IncludeFile is the name in Files of an include file, as a %INCLUDE
// statement names it ('PCKINDS.INC'): src/pckinds.inc.
func IncludeFile(name string) string {
	return path.Join(SourceDir, strings.ToLower(name))
}

// IncludeFiles returns the names in fsys of PCALC's include files, in name
// order.
func IncludeFiles(fsys fs.FS) ([]string, error) {
	return fs.Glob(fsys, path.Join(SourceDir, "*.inc"))
}

// mustRead reads one of the embedded files, which is there by
// construction.
func mustRead(name string) []byte {
	data, err := fs.ReadFile(Files, name)
	if err != nil {
		panic("pcalc: " + err.Error())
	}

	return data
}
