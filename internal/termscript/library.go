package termscript

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// The built-in library (docs/planning/PHASE-176 - script language.md,
// Decisions 5 and 10): files of procedures that ship with govax, for the
// steps nearly every script takes. dcl.inc types DCL's commands and waits
// for its prompt, edt.inc drives EDT in each of its modes, and
// utility.inc waits at a utility's prompt. Their sources are
// library/*.inc, embedded in govax; each procedure's comment says what it
// is for, what it waits for and why, and gives an example.
//
// An INCLUDE looks for its file where the script's Includer looks (for
// HostIncluder, beside the file that includes it) and then, if it isn't
// there, in the library. So a script may copy a library file next to
// itself and change it, and its own copy is the one read. A file read
// from the library is named "library:dcl.inc" in messages and labels'
// chains, and an INCLUDE inside one looks only in the library.

// Library holds the library's files, each named "library/NAME.inc".
var Library fs.FS = files

// libraryPrefix begins the name of a file read from the library.
const libraryPrefix = "library:"

// LibraryFiles returns the names of the library's files, sorted: dcl.inc,
// edt.inc, utility.inc.
func LibraryFiles() []string {
	matches, _ := fs.Glob(Library, "library/*.inc")

	names := make([]string, 0, len(matches))
	for _, m := range matches {
		names = append(names, path.Base(m))
	}

	slices.Sort(names)

	return names
}

// LibraryConnections returns the names of the library's connections,
// sorted: govax, manual, simh, ssh-govax, telnet, web-govax (Decision 3;
// web-govax Phase 184's).
func LibraryConnections() []string {
	matches, _ := fs.Glob(Library, "library/*"+ConnectionSuffix)

	names := make([]string, 0, len(matches))
	for _, m := range matches {
		names = append(names, strings.TrimSuffix(path.Base(m), ConnectionSuffix))
	}

	slices.Sort(names)

	return names
}

// LibraryConnection returns the library's connection name ("simh", or
// "simh.connection") as a ConnectionFile, named
// "library:simh.connection", so that its INCLUDEs look in the library.
func LibraryConnection(name string) (*ConnectionFile, bool) {
	file := strings.ToLower(name)
	if !strings.HasSuffix(file, ConnectionSuffix) {
		file += ConnectionSuffix
	}

	src, ok := LibraryFile(file)
	if !ok {
		return nil, false
	}

	return &ConnectionFile{Name: libraryPrefix + file, Src: src}, true
}

// LibraryFile returns a library file's text. The name is matched without
// regard to case ("DCL.INC" is dcl.inc), as a VMS user may write it; a
// name with a directory in it is never a library file.
func LibraryFile(name string) (string, bool) {
	if name == "" || strings.ContainsAny(name, `/\:`) {
		return "", false
	}

	src, err := fs.ReadFile(Library, "library/"+strings.ToLower(name))
	if err != nil {
		return "", false
	}

	return string(src), true
}

// readInclude reads the file an INCLUDE names, from is the file the
// INCLUDE is in. A file in the library includes from the library only;
// any other looks with the Includer first and the library after it.
func (x *expander) readInclude(name, from string) (string, string, error) {
	if strings.HasPrefix(from, libraryPrefix) {
		if src, ok := LibraryFile(name); ok {
			return libraryPrefix + strings.ToLower(name), src, nil
		}

		return "", "", fmt.Errorf("the included file %s isn't in govax's library", name)
	}

	file, src, err := x.opts.Include(name, from)
	if err == nil {
		return file, src, nil
	}

	if src, ok := LibraryFile(name); ok {
		return libraryPrefix + strings.ToLower(name), src, nil
	}

	return "", "", err
}
