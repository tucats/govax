package build

import (
	"io/fs"
	"strings"
	"time"

	"github.com/tucats/govax/internal/jsonrtl"
	"github.com/tucats/govax/internal/rtlbuild"
)

// library describes the sources of JSONRTL, laid out as the Files of
// package jsonrtl are. The time is the creation time of each module and
// the link time. It is fixed, so that the same sources always produce the
// same image.
var library = rtlbuild.Library{
	Name:         jsonrtl.Name,
	OptionsFile:  jsonrtl.OptionsFile,
	SourceDir:    jsonrtl.SourceDir,
	MacroLibrary: jsonrtl.MacroFile,
	Time:         time.Date(2026, time.December, 30, 0, 0, 0, 0, time.UTC),
}

// Build builds JSONRTL.EXE from the sources in fsys (laid out as the
// Files of package jsonrtl are) and returns the image. version is the
// version of govax that the assembler and the linker name themselves
// with, or "" for none.
func Build(fsys fs.FS, version string) ([]byte, error) {
	return rtlbuild.Build(fsys, library, version)
}

// BuildMessageFile builds JSONMSG.EXE, the library's message file, from
// the message source in fsys and returns the image: what
// LINK/SHAREABLE makes of the message module alone. version is as
// Build's.
func BuildMessageFile(fsys fs.FS, version string) ([]byte, error) {
	name := strings.TrimSuffix(jsonrtl.MessageSource, ".msg")

	return rtlbuild.MessageFile(fsys, library, name, jsonrtl.MessageName, version)
}
