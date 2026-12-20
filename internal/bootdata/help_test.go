package bootdata

import (
	"bytes"
	"io/fs"
	"path"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/help"
	"github.com/tucats/govax/internal/lbr"
)

// TestHelpLibrariesMatchSources: each committed help library is what its
// help files build, so the two can't drift apart. If this fails, run
// "go generate ./internal/bootdata".
func TestHelpLibrariesMatchSources(t *testing.T) {
	for name, dir := range HelpLibraries {
		want, err := fs.ReadFile(FS, name)
		if err != nil {
			t.Fatal(err)
		}

		// The library built again with the version the committed one
		// names (buildver.Committed), so a new govax build breaks nothing.
		got, err := buildver.Committed(want, func(version string) ([]byte, error) {
			return BuildHelp(FS, dir, version)
		})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if !bytes.Equal(got, want) {
			t.Errorf("%s doesn't match its sources in %s: run go generate ./internal/bootdata", name, dir)
		}
	}
}

// TestHelpModulesWellFormed is Decision 10's last check on govax's help
// files: every module parses, each key line is at most one level below
// the one before it (LIBRARY's ILLKEYLVL), no two subtopics of a topic have
// the same key, nor two qualifier lines of one topic, no line of text
// would be read as a key line by accident (a digit in column 1), and each
// library reads back as a help library holding every module. A "/" in
// column 1 is a qualifier line, as VMS's modules write a command's
// qualifiers under its Qualifiers topic (Phase 90's subtask 8), and its
// key is the qualifier's bare name (bareQualifier).
func TestHelpModulesWellFormed(t *testing.T) {
	for name, dir := range HelpLibraries {
		entries, err := HelpModules(FS, dir)
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}

		if len(entries) == 0 {
			t.Fatalf("%s: no modules", dir)
		}

		for _, e := range entries {
			last := 0

			for i, rec := range e.Records {
				level, key, ok := lbr.HelpKeyLine(rec)
				if !ok {
					if len(rec) > 0 && rec[0] >= '0' && rec[0] <= '9' {
						t.Errorf("%s module %s, record %d: %q starts like a key line", dir, e.Name, i+1, rec)
					}

					continue
				}

				if level > last+1 {
					t.Errorf("%s module %s: key %s at level %d after level %d", dir, e.Name, key, level, last)
				}

				last = level
			}

			top := help.ParseModule(e.Records)
			if top == nil {
				t.Errorf("%s module %s doesn't parse", dir, e.Name)

				continue
			}

			checkSiblings(t, dir+" "+e.Name, top)
		}

		data, err := fs.ReadFile(FS, name)
		if err != nil {
			t.Fatal(err)
		}

		l, err := lbr.Open(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if l.Type != lbr.TypeHelp {
			t.Fatalf("%s is a %s library", name, l.Type)
		}

		if got := len(l.Indexes[0].Keys); got != len(entries) {
			t.Errorf("%s has %d modules, its sources %d", name, got, len(entries))
		}
	}
}

// checkSiblings reports subtopics of t, and of each topic below it, that
// share a key, and qualifier lines of one topic that do.
func checkSiblings(t *testing.T, where string, top *help.Topic) {
	t.Helper()

	seen := map[string]bool{}

	for _, s := range top.Subtopics {
		k := strings.ToUpper(s.Key)
		if seen[k] {
			t.Errorf("%s %s: two subtopics %s", where, top.Key, s.Key)
		}

		seen[k] = true

		checkSiblings(t, where, s)
	}

	seen = map[string]bool{}

	for _, s := range top.Slashes {
		k := strings.ToUpper(s.Key)
		if seen[k] {
			t.Errorf("%s %s: two qualifier lines %s", where, top.Key, s.Key)
		}

		seen[k] = true

		if !bareQualifier(s.Key) {
			t.Errorf("%s %s: qualifier line %s isn't a bare /NAME", where, top.Key, s.Key)
		}
	}
}

// bareQualifier reports whether key, a qualifier line's, is the
// qualifier's name alone ("/RECURSIVE"), so that HELP finds it by the
// name and its abbreviations. The full syntax ("/[NO]RECURSIVE",
// "/LIST[=filespec]") is the first line of the qualifier's text, as
// VMS's modules restate it.
func bareQualifier(key string) bool {
	name, ok := strings.CutPrefix(key, "/")
	if !ok || name == "" {
		return false
	}

	for _, r := range name {
		if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '$') {
			return false
		}
	}

	return true
}

// TestDebugHelpLibraryShape: the debugger's library has VMS's DEBUG
// module, the VMS debugger's commands, and SYSDEBUG beside it, the
// machine debugger's (dbghelp.go).
func TestDebugHelpLibraryShape(t *testing.T) {
	entries, err := HelpModules(FS, DebugHelpSourceDir)
	if err != nil {
		t.Fatal(err)
	}

	var names []string
	for _, e := range entries {
		names = append(names, e.Name)
	}

	if strings.Join(names, " ") != "DEBUG SYSDEBUG" {
		t.Fatalf("modules %v, want DEBUG and SYSDEBUG", names)
	}

	if got := HelpLibraryName(DebugHelpLibrary); got != "DBG$HELP.HLB" {
		t.Errorf("name %s", got)
	}
}

// TestDebugHelpFile: the committed debug.hlp is what "go generate" makes
// of sysdebug.hlp (DebugHelpFromSysDebug).
func TestDebugHelpFile(t *testing.T) {
	read := func(name string) string {
		data, err := fs.ReadFile(FS, path.Join(DebugHelpSourceDir, name))
		if err != nil {
			t.Fatal(err)
		}

		return string(data)
	}

	lines := strings.Split(strings.TrimSuffix(read(SysDebugHelpFile), "\n"), "\n")
	want := strings.Join(DebugHelpFromSysDebug(lines), "\n") + "\n"

	if read(DebugHelpFile) != want {
		t.Error(`debug.hlp isn't what sysdebug.hlp makes: run "go generate ./internal/bootdata"`)
	}
}

// TestDebugHelpFromSysDebug: a topic taken out goes with everything below
// it, up to the next topic at its level or above; a qualifier's paragraph
// goes up to the next qualifier.
func TestDebugHelpFromSysDebug(t *testing.T) {
	in := []string{
		"1 SYSDEBUG", "", "   Intro.", "",
		"2 ASM", "", "   Assembles.", "3 Parameter", " file",
		"2 EXAMINE", "3 Qualifiers", "/ASCII", "", "   Text.", "", "/PTE", "", "   A PTE.", "", "/TYPE", "   Typed.",
		"2 SET", "3 PSL", "   Sets it.", "3 RADIX", "   Radix.",
	}
	want := []string{
		"1 DEBUG", "", "   Intro.", "",
		"2 EXAMINE", "3 Qualifiers", "/ASCII", "", "   Text.", "", "/TYPE", "   Typed.",
		"2 SET", "3 RADIX", "   Radix.",
	}

	if got := DebugHelpFromSysDebug(in); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
