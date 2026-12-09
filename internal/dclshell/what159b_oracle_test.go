package dclshell_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestWhat159PrivilegedImageOracle replays part B of the Phase 159
// probe's round 2 (testdata/what159/what159b.com, cases B01 to B08) and
// holds govax to VMS 7.1's log of it (vax/what159b.raw) line for line
// (docs/planning/PHASE-159 - WHAT utility.md, V.9): W159P, installed
// /PRIVILEGED=WORLD or not, finds its shareable image W159S by executive-
// and kernel-mode logical names only, then SYS$SHARE, and runs only if
// W159S is installed too. The commands are the log's own, as SET VERIFY
// showed them.
//
// What can't read the same on two systems is evened out first: the
// system disk's physical names (VMS's SIMVAX$DUA0:[SYS0.SYSCOMMON.]) and
// how many processes W159P's wildcard $GETJPI saw and was refused (VMS's
// had a batch job and more; this system has its own).
func TestWhat159PrivilegedImageOracle(t *testing.T) {
	t.Parallel()

	repo := func(name string) string {
		t.Helper()

		data, err := os.ReadFile(consoletest.RepoPath(t, "testdata", "what159", name))
		if err != nil {
			t.Fatal(err)
		}

		return strings.ReplaceAll(string(data), "\r", "")
	}

	// Part B in VMS's log: from its first case's WRITE up to part C's
	// comment.
	log := repo("vax/what159b.raw")
	start := strings.Index(log, `$ WRITE SYS$OUTPUT "#### B01`)
	end := -1
	if start >= 0 {
		end = strings.Index(log[start:], "$ !\n$ ! Part C: ")
	}

	if start < 0 || end < 0 {
		t.Fatal("no part B in vax/what159b.raw")
	}

	want := strings.Split(strings.TrimRight(log[start:start+end], "\n"), "\n")

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[W159]", "SET DEFAULT SYS$SYSDEVICE:[W159]")

	for _, name := range []string{"w159s.mar", "w159s.opt", "w159p.mar", "w159p.opt"} {
		s.WriteText("[W159]"+strings.ToUpper(name), strings.Split(strings.TrimRight(repo(name), "\n"), "\n")...)
	}

	s.Quietly(
		"MACRO/NOLIST W159S",
		"LINK/NOMAP/NOTRACEBACK/SHAREABLE W159S,W159S/OPTIONS",
		"MACRO/NOLIST W159P",
		"LINK/NOMAP/NOTRACEBACK W159P,W159P/OPTIONS",
		"SET PROCESS/PRIVILEGES=(NOGROUP,NOWORLD)",
	)

	var got []string

	for _, line := range want {
		command, ok := strings.CutPrefix(line, "$ ")
		if !ok {
			continue
		}

		got = append(got, line)

		if out := s.Run(command); out != "" {
			got = append(got, strings.Split(strings.TrimRight(out, "\n"), "\n")...)
		}
	}

	counts := regexp.MustCompile(`seen=\d+ refused=\d+`)
	even := func(lines []string, disk *strings.Replacer) []string {
		out := make([]string, len(lines))
		for i, line := range lines {
			out[i] = counts.ReplaceAllString(disk.Replace(line), "seen=n refused=m")
		}

		return out
	}

	got = even(got, strings.NewReplacer("_DUA0:[SYSTEM.]", "DISK:[SYSROOT.]", "_DUA0:[", "DISK:["))
	want = even(want, strings.NewReplacer("SIMVAX$DUA0:[SYS0.SYSCOMMON.]", "DISK:[SYSROOT.]", "SIMVAX$DUA0:[", "DISK:["))

	for i := 0; i < max(len(got), len(want)); i++ {
		var g, w string
		if i < len(got) {
			g = got[i]
		}

		if i < len(want) {
			w = want[i]
		}

		if g != w {
			t.Errorf("line %d:\n\tgot  %q\n\twant %q", i+1, g, w)
		}
	}
}
