// Command mkhelp builds govax's help libraries, HELPLIB.HLB and
// DBG$HELP.HLB, from their help files in internal/bootdata/files/help and
// files/dbghelp. It's run by "go generate ./internal/bootdata", from that
// directory. It first makes files/dbghelp/debug.hlp, the DEBUG module's
// help, from sysdebug.hlp (bootdata.DebugHelpFromSysDebug).
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/tucats/govax/internal/bootdata"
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
		data, err := bootdata.BuildHelp(files, bootdata.HelpLibraries[name])
		if err != nil {
			fail(err)
		}

		if err := os.WriteFile(filepath.Join("files", name), data, 0o644); err != nil {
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
