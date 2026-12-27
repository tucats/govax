package machine

import (
	"github.com/tucats/govax/internal/dbgsym"
	"strings"

	"github.com/tucats/govax/internal/rms"
)

// Source lines for the debugger (docs/planning/PHASE-42 - debugger package.md,
// subtask 8).
//
// A program linked /DEBUG carries, in its debug symbol table, the name of
// each module's source file and a map from the module's *listing lines* to
// the file's *records* (internal/dbgsym, source.go). After a breakpoint or
// a step the VMS debugger shows the source line at the PC. This file finds
// that line: it works out which line the PC is in, which file and record
// that line is, locates the file, and returns the record's text.
//
// The file name the DST records is the one the program was assembled from,
// on the machine that assembled it ("DUA1:[SRC]PROG.MAR;1"). The file may
// have moved since, or never have existed on this machine, so the debugger
// looks for it in several places, in order:
//
//  1. the name as recorded, which works when the file is still there (a
//     host path, or a name on a mounted volume);
//  2. each directory of the SET SOURCE list, with the recorded file's name
//     and type (in capitals as recorded, then in lower case);
//  3. the current default directory, again with the file's name and type.
//
// A file that can't be found, or a line it doesn't have, means there is no
// source to show, which isn't an error: the location is shown alone.

// SetSourceDirs makes dirs the SET SOURCE search list. Each is a host
// directory ("testdata/dbg") or a VMS directory specification
// ("DUA0:[SRC]"). The files read so far are forgotten, since a different
// list may now find different files.
func (m *Machine) SetSourceDirs(dirs []string) {
	m.sourceDirs = dirs
	m.sourceCache = nil
	m.numberAllFortranLines()
}

// SourceDirs returns the SET SOURCE search list.
func (m *Machine) SourceDirs() []string { return m.sourceDirs }

// SetModuleSourceDirs makes dirs SET SOURCE/MODULE's search list for one
// module, searched in place of the list for all modules; nil cancels it.
func (m *Machine) SetModuleSourceDirs(module string, dirs []string) {
	module = strings.ToUpper(module)

	if dirs == nil {
		delete(m.moduleSourceDirs, module)
	} else {
		if m.moduleSourceDirs == nil {
			m.moduleSourceDirs = map[string][]string{}
		}

		m.moduleSourceDirs[module] = dirs
	}

	m.sourceCache = nil
	m.numberAllFortranLines()
}

// ModuleSourceDirs returns the modules SET SOURCE/MODULE named, by name,
// and their lists.
func (m *Machine) ModuleSourceDirs() map[string][]string { return m.moduleSourceDirs }

// dirsFor is the search list for a module's source: its own, else the
// list for all modules.
func (m *Machine) dirsFor(module string) []string {
	if dirs, ok := m.moduleSourceDirs[strings.ToUpper(module)]; ok {
		return dirs
	}

	return m.sourceDirs
}

// SourceLine returns the source line that holds the instruction at pc: its
// number in the listing and its text, with the tabs still in it. ok is
// false when pc isn't in code the debug symbol table has lines for, or the
// source file can't be found or doesn't have the record.
func (m *Machine) SourceLine(pc uint32) (n int, text string, ok bool) {
	prog := m.debugImageAt(pc)
	if prog == nil {
		return 0, "", false
	}

	line, mod, found := prog.ListingAt(pc)
	if !found {
		return 0, "", false
	}

	file, record, found := mod.SourceOf(line.Line)
	if !found {
		return 0, "", false
	}

	records := m.sourceRecordsOf(mod.Name, file.Spec)
	if record < 1 || record > len(records) {
		return 0, "", false
	}

	// The number shown is the listing's, which is the line table's: the
	// record's own position in the file would differ only for a module
	// built from several files, and VMS shows the listing's.
	return line.Line, records[record-1], true
}

// ForgetSources drops the source files read so far, so that an image started next sees
// its source as it is now: on the host, a file rewritten since has the same name.
func (m *Machine) ForgetSources() {
	m.sourceCache = nil
	m.numberAllFortranLines()
}

// SourceAt returns the lines of the source file pc's line is in, and which of them,
// counted from 0, is that line. ok is as SourceLine's.
func (m *Machine) SourceAt(pc uint32) (records []string, index int, ok bool) {
	prog := m.debugImageAt(pc)
	if prog == nil {
		return nil, 0, false
	}

	line, mod, found := prog.ListingAt(pc)
	if !found {
		return nil, 0, false
	}

	file, record, found := mod.SourceOf(line.Line)
	if !found {
		return nil, 0, false
	}

	records = m.sourceRecordsOf(mod.Name, file.Spec)
	if record < 1 || record > len(records) {
		return nil, 0, false
	}

	return records, record - 1, true
}

// ModuleSource returns the lines of a module's source file, or nil if it can't be
// found. A module from several files has the first's, which for a FORTRAN program's
// MACRO file is all there is.
func (m *Machine) ModuleSource(mod *dbgsym.Module) []string {
	if len(mod.Files) == 0 {
		return nil
	}

	return m.sourceRecordsOf(mod.Name, mod.Files[0].Spec)
}

// sourceRecords returns the lines of the source file whose recorded name
// is spec, finding it as the file's comment describes, or nil if it can't
// be found. The answer, including a failure, is remembered until the
// search list changes.
func (m *Machine) sourceRecords(spec string) []string {
	return m.sourceRecordsOf("", spec)
}

// sourceRecordsOf is sourceRecords for a module's file, searched for in
// the module's own list if SET SOURCE/MODULE gave it one.
func (m *Machine) sourceRecordsOf(module, spec string) []string {
	dirs := m.dirsFor(module)
	key := strings.Join(dirs, "\x00") + "\x01" + spec

	if records, seen := m.sourceCache[key]; seen {
		return records
	}

	records := m.findSource(spec, dirs)

	if m.sourceCache == nil {
		m.sourceCache = map[string][]string{}
	}

	m.sourceCache[key] = records

	return records
}

// findSource looks for the file in each place, in order, and returns the
// lines of the first one that can be read.
func (m *Machine) findSource(spec string, dirs []string) []string {
	s := m.Hooks.Session()
	if s == nil {
		return nil
	}

	candidates := []string{spec}

	// VMS file names have no case, but a host file system's may: the
	// program's source is probably "prog.mar" where the debug symbols say
	// "PROG.MAR", so each place is tried both ways.
	names := []string{baseFileName(spec)}
	if lower := strings.ToLower(names[0]); lower != names[0] {
		names = append(names, lower)
	}

	for _, dir := range dirs {
		for _, name := range names {
			candidates = append(candidates, joinDirectory(dir, name))
		}
	}

	candidates = append(candidates, names...)

	for _, name := range candidates {
		loc, err := s.Locate(name, false)
		if err != nil {
			continue
		}

		lines, _, err := s.ReadRecordFile(loc, rms.TextRecords)
		if err != nil {
			continue
		}

		records := make([]string, len(lines))
		for i, l := range lines {
			records[i] = string(l)
		}

		return records
	}

	return nil
}

// baseFileName is a file specification's name and type without its device,
// directory, or version: "DUA1:[SRC]PROG.MAR;1" is "PROG.MAR", and
// "/home/me/prog.mar" is "prog.mar".
func baseFileName(spec string) string {
	if i := strings.LastIndexAny(spec, ":]>/\\"); i >= 0 {
		spec = spec[i+1:]
	}

	if i := strings.IndexByte(spec, ';'); i >= 0 {
		spec = spec[:i]
	}

	return spec
}

// joinDirectory puts a file name in a directory given either way: a VMS
// directory specification ends in ":", "]", or ">" and takes the name as
// it is, and a host directory needs a separator between them.
func joinDirectory(dir, name string) string {
	if dir == "" {
		return name
	}

	switch dir[len(dir)-1] {
	case ':', ']', '>', '/', '\\':
		return dir + name
	}

	return dir + "/" + name
}
