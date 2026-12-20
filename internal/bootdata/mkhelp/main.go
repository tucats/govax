// Command mkhelp builds govax's help libraries, HELPLIB.HLB and
// DBG$HELP.HLB, from their help files in internal/bootdata/files/help and
// files/dbghelp. It's run by "go generate ./internal/bootdata", from that
// directory. It first makes files/dbghelp/debug.hlp, the DEBUG module's
// help, from sysdebug.hlp (bootdata.DebugHelpFromSysDebug).
//
// A library is written only when what builds it changed, and is then
// stamped with the govax version in cmd/govax/tools/buildver.txt, its
// librarian "GOVAX Librarian V..." (internal/buildver,
// docs/planning/PHASE-195 - build versions.md).
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/buildver"
)

func main() {
	if err := writeDebugHelp(); err != nil {
		fail(err)
	}

	files := os.DirFS("files")

	names := make([]string, 0, len(bootdata.HelpLibraries))
	for name := range bootdata.HelpLibraries {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		// buildver.Generate writes the library only if it changed: if the
		// committed library is what the help files build with the version
		// it names, it stays.
		dir := bootdata.HelpLibraries[name]
		if _, err := buildver.Generate(filepath.Join("files", name), func(version string) ([]byte, error) {
			return bootdata.BuildHelp(files, dir, version)
		}); err != nil {
			fail(err)
		}
	}
}

// writeDebugHelp makes the DEBUG module's help file from the SYSDEBUG
// module's.
func writeDebugHelp() error {
	dir := filepath.Join("files", bootdata.DebugHelpSourceDir)

	data, err := os.ReadFile(filepath.Join(dir, bootdata.SysDebugHelpFile))
	if err != nil {
		return err
	}

	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	text := strings.Join(bootdata.DebugHelpFromSysDebug(lines), "\n") + "\n"

	return os.WriteFile(filepath.Join(dir, bootdata.DebugHelpFile), []byte(text), 0o644)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "mkhelp:", err)
	os.Exit(1)
}
