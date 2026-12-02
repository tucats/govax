package console_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/testproc"
)

// pcalcDebugMasks are what a change to PCALC or the compiler moves in the
// debugger's session, each made a word, as fcalcDebugMasks are for
// fcalc's: SHOW CALLS's line and PCs, the MACRO line and instruction under
// a break, and a break's PL/I line number (its statement's text stays).
// The names, the values, and the calls' order are compared as they are.
var pcalcDebugMasks = []struct {
	pattern *regexp.Regexp
	with    string
}{
	{regexp.MustCompile(`(?m)^(!?\*\S+ +\S+) +\d+ +[0-9A-F]{8} +[0-9A-F]{8} *$`), "$1  line  rel-PC  abs-PC"},
	{regexp.MustCompile(`(?m)^(!?) +\d+: +\S.*$`), "$1  line: instruction"},
	{regexp.MustCompile(`PL/I line \d+:`), "PL/I line n:"},
}

// TestPcalcDebugger runs PCALC under the debugger (docs/planning/PHASE-133 -
// PLI milestone.md, subtask 14), as TestFcalcDebugger runs fcalc:
// testdata/pcalc's PCALCD.COM builds it /DEBUG and runs it with DBG$INPUT
// naming PCALCD.DBG, which breaks at each level of a user's function's
// recursion, walks the expression trees through their pointers, shows the
// calls, and logs itself. The session's log, PCALCD.DLG, and the
// procedure's, PCALCD.LOG, are held to pcalcd.dlg and pcalcd.out,
// pcalcDebugMasks applied to both; PCALCD_WRITE=1 writes them instead.
func TestPcalcDebugger(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	dir := filepath.Join("..", "..", "testdata", "pcalc")
	pcalcSourceDirectory := filepath.Join("..", "pcalc", "src")

	order, err := os.ReadFile(filepath.Join(pcalcSourceDirectory, "compiles.txt"))
	if err != nil {
		t.Fatal(err)
	}

	// The procedure and the session (testdata/pcalc), and the sources and
	// include files (internal/pcalc/src), gathered in one directory for
	// runProbeProcedure.
	gathered := t.TempDir()
	sources := []string{"pcalcd.com", "pcalcd.dbg"}
	from := map[string]string{"pcalcd.com": dir, "pcalcd.dbg": dir}

	for name := range strings.FieldsSeq(string(order)) {
		sources = append(sources, strings.ToLower(name)+".pli")
		from[strings.ToLower(name)+".pli"] = pcalcSourceDirectory
	}

	includes, err := filepath.Glob(filepath.Join(pcalcSourceDirectory, "*.inc"))
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range includes {
		sources = append(sources, filepath.Base(path))
		from[filepath.Base(path)] = pcalcSourceDirectory
	}

	for _, name := range sources {
		data, err := os.ReadFile(filepath.Join(from[name], name))
		if err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(gathered, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	out := runProbeProcedure(t, gathered, sources, "PCALCD", []string{"pcalcd"})

	for _, file := range []struct{ made, held string }{
		{"pcalcd.dlg", "pcalcd.dlg"},
		{"pcalcd.log", "pcalcd.out"},
	} {
		data, err := os.ReadFile(filepath.Join(out, file.made))
		if err != nil {
			t.Fatal(err)
		}

		got := string(data)
		for _, mask := range pcalcDebugMasks {
			got = mask.pattern.ReplaceAllString(got, mask.with)
		}

		held := filepath.Join(dir, file.held)

		if os.Getenv("PCALCD_WRITE") != "" {
			if err := os.WriteFile(held, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}

			continue
		}

		want, err := os.ReadFile(held)
		if err != nil {
			t.Fatal(err)
		}

		if got != string(want) {
			t.Errorf("%s differs from %s:\n%s", file.made, file.held, firstDifference(string(want), got))
		}
	}
}
