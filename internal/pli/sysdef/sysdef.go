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
