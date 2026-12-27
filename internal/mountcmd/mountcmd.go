package mountcmd

import (
	"io/fs"
	"path"
	"strings"
)

//go:generate go run ./mkmount

// Files holds the sources, the build procedure, and the built images.
//
// Which build embeds them, and how, is embed_files.go's and
// embed_zip.go's (internal/embedzip).
var Files fs.FS = files

// ProcedureFile is the build procedure's name in Files.
const ProcedureFile = "src/buildmount.com"

// Program is one of the two programs: its name, as its image header has
// it and as its files are named on a VMS volume, and its files' names in
// Files.
type Program struct {
	Name, Source, Image string
}

// The two programs.
var (
	Mount    = Program{Name: "VMOUNT", Source: "src/vmount.pli", Image: "vmount.exe"}
	Dismount = Program{Name: "DISMOUNT", Source: "src/dismount.pli", Image: "dismount.exe"}
)

// Programs are both programs, MOUNT's first.
var Programs = []Program{Mount, Dismount}

// ImageName is the program's image's name on the system volume, in
// SYS$SYSTEM: VMOUNT.EXE.
func (p Program) ImageName() string { return p.Name + ".EXE" }

// Bytes returns the program's committed image. The bytes are shared:
// the caller must not change them.
func (p Program) Bytes() []byte { return mustRead(p.Image) }

// ExampleFiles are the names in Files of the files that go in
// SYS$EXAMPLES:[MOUNT], in the order the system volume lists them.
func ExampleFiles() []string {
	return []string{Mount.Source, Dismount.Source, ProcedureFile}
}

// VolumeName is the name a source file has on the system volume:
// VMOUNT.PLI for src/vmount.pli.
func VolumeName(file string) string {
	return strings.ToUpper(path.Base(file))
}

// mustRead reads one of the embedded files, which is there by
// construction.
func mustRead(name string) []byte {
	data, err := fs.ReadFile(Files, name)
	if err != nil {
		panic("mountcmd: " + err.Error())
	}

	return data
}
