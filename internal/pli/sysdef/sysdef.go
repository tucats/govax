// Package sysdef holds govax's own PL/I definition modules, which a
// %INCLUDE module; statement finds last, after the compilation's
// libraries, PLI$LIBRARY's, and SYS$LIBRARY:PLISYSDEF.TLB (the 1983
// manual's 3.3; internal/dclcmd's includelib.go). VMS's PLISYSDEF is
// DIGITAL's text, which govax doesn't copy: each module here is made from
// govax's tables or written from the manuals
// (docs/planning/PHASE-130 - PLI and VMS.md, A.2 to A.4).
//
// There are three kinds of module:
//
//   - Constants. Each family of VMS's values ($SSDEF, $IODEF, $JPIDEF,
//     ...; vmsdef's DefinitionFamilies, which FORTRAN's modules share) is
//     a module of %REPLACE statements, one per name, as the User's
//     Guide's 19.3 says VAX-11 PL/I's were:
//
//     %REPLACE SS$_NORMAL BY 1;
//
//     A %REPLACEd name is a constant, not a variable, so it may be used
//     where only constants may, a STATIC variable's INITIAL among them
//     (the 1983 manual's 11.1.5). A value with bit 31 set is written as a
//     negative number, so that it converts to FIXED BINARY(31) unchanged.
//     $PLIDEF, PL/I's own condition values (PLI$_), is made the same way.
//   - Structures, written by hand in modules/: $STSDEF (the status value
//     and its fields, as the User's Guide's 16.1 prints it), $CHFDEF's
//     structures (a condition handler's arguments), PLI_FILE_DISPLAY
//     (what DISPLAY returns, Phase 129). A module that is both, $STSDEF
//     and $CHFDEF, has its constants first and its structures after; a
//     constant whose name the structures use for a member is left out,
//     since the %REPLACE would replace the member's name.
//   - Entry declarations: a module per system service, SYS$ASSIGN
//     declaring $ASSIGN an external entry with a parameter descriptor per
//     argument (services.go), as the 1983 manual's B.1 says VAX-11
//     PL/I's were; and, govax's own, a module per LIB$ routine
//     (routines.go), LIB$GET_INPUT declaring LIB$GET_INPUT.
//
// A program pays nothing for the names it doesn't use: a %REPLACE makes
// no code or storage, and a BASED structure no storage.
package sysdef

import (
	"embed"
	"fmt"
	"maps"
	"sort"
	"strings"
	"sync"
	"unicode"

	"github.com/tucats/govax/internal/vmsdef"
)

// files are the modules written by hand, each modules/<name>.pli, the
// module's name in lowercase ($stsdef.pli is $STSDEF).
//
//go:embed modules/*.pli
var files embed.FS

// pliModule is PL/I's own module of constants, and pliPrefix the names
// it holds: the PLI facility's condition values.
const (
	pliModule = "$PLIDEF"
	pliPrefix = "PLI$"
)

// built is every module's text, made the first time one is asked for:
// most compilations ask for none.
var built = sync.OnceValue(func() map[string][]string {
	modules := maps.Clone(vmsdef.DefinitionConstants())

	modules[pliModule] = pliConstants()

	written := handWritten()
	text := map[string][]string{}

	for name, list := range modules {
		text[name] = replaceLines(name, list, identifiers(written[name]))
	}

	for name, lines := range written {
		text[name] = append(text[name], lines...)
	}

	for _, s := range Services() {
		text[s.Name] = serviceLines(s)
	}

	for _, r := range Routines() {
		text[r.Name] = routineLines(r)
	}

	return text
})

// Module returns the module of a name (any case) as lines of PL/I, and
// whether there is one. The lines are shared, so a caller mustn't change
// them.
func Module(name string) ([]string, bool) {
	lines, ok := built()[strings.ToUpper(name)]

	return lines, ok
}

// Names returns every module's name, in capitals, sorted.
func Names() []string {
	names := make([]string, 0, len(built()))
	for name := range built() {
		names = append(names, name)
	}

	sort.Strings(names)

	return names
}

// handWritten is modules/'s modules, by name in capitals.
func handWritten() map[string][]string {
	entries, _ := files.ReadDir("modules")
	modules := make(map[string][]string, len(entries))

	for _, e := range entries {
		data, _ := files.ReadFile("modules/" + e.Name())
		name := strings.ToUpper(strings.TrimSuffix(e.Name(), ".pli"))
		modules[name] = strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	}

	return modules
}

// pliConstants is $PLIDEF's names: every value whose name begins PLI$, in
// order of name. No family of DefinitionFamilies has them, so FORTRAN's
// modules don't.
func pliConstants() []vmsdef.DefinitionConstant {
	var list []vmsdef.DefinitionConstant

	for name, value := range vmsdef.DefinitionValues() {
		if strings.HasPrefix(name, pliPrefix) && len(name) <= 31 && name == strings.ToUpper(name) {
			list = append(list, vmsdef.DefinitionConstant{Name: name, Value: value})
		}
	}

	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })

	return list
}

// replaceLines is a module of constants as %REPLACE statements, leaving
// out the names in skip (those its hand-written structures use).
func replaceLines(module string, list []vmsdef.DefinitionConstant, skip map[string]bool) []string {
	lines := make([]string, 0, len(list)+1)
	lines = append(lines, "/* "+module+": govax's definitions, from its tables of VMS's values */")

	for _, c := range list {
		if !skip[c.Name] {
			lines = append(lines, fmt.Sprintf("%%REPLACE %s BY %d;", c.Name, int32(c.Value)))
		}
	}

	return lines
}

// identifiers is every word of PL/I text that could be a name (letters,
// digits, $ and _), in capitals, comments and strings included: enough to
// know which constants a structure's members would collide with.
func identifiers(lines []string) map[string]bool {
	words := map[string]bool{}

	for _, line := range lines {
		for _, word := range strings.FieldsFunc(line, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '$' && r != '_'
		}) {
			words[strings.ToUpper(word)] = true
		}
	}

	return words
}
