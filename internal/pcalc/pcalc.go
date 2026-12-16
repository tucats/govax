// Package pcalc is PCALC.EXE, fcalc's scientific calculator (internal/fcalc)
// rewritten in VAX-11 PL/I: the PL/I program's milestone
// (docs/planning/PHASE-133 - PLI milestone.md), which govax ships on its
// system volume beside fcalc, as a tool and as an example of a whole PL/I
// program (docs/PLI-MANUAL.md, section 18).
//
// Its sources are here, a pair of files for each of fcalc's modules but the
// last, the main program:
//
//	src/*.pli           the external procedures, commented for a reader
//	                    learning PL/I
//	src/*.inc           what other files need from each: its constants,
//	                    structures' templates, ENTRY declarations, and
//	                    EXTERNAL state, read by %INCLUDE (PL/I has no
//	                    modules)
//	src/compiles.txt    the order they are compiled in, fcalc's
//	buildpcalc.com      the DCL procedure that builds PCALC.EXE on govax
//	pcalc.exe           the image, generated from the sources and committed
//
// "go generate ./internal/pcalc" rebuilds pcalc.exe with govax's own
// compiler, assembler, and linker (internal/pcalc/build, the code the PLI and
// LINK commands use), and a test checks that the committed image is what the
// sources build. The image is committed rather than built as govax starts
// because compiling PCALC's 15,000 lines takes seconds; on the system volume
// it is SYS$SYSTEM:PCALC.EXE from the first start (internal/sysvol), and the
// sources, in SYS$SYSROOT:[SYSHLP.EXAMPLES.PCALC], build it again with
// BUILDPCALC.COM.
//
// internal/console's TestPcalcMilestone runs PCALC on fcalc's scripts
// (testdata/fcalc) in every mode the compiler has; testdata/pcalc holds the
// twin drivers that held each file to fcalc's module as the port went.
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
