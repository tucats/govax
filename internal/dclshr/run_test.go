package dclshr_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/dclshr"
	"github.com/tucats/govax/internal/sysvol"
)

// typeImage gives console.dcl's TYPE the image SYS$SYSTEM:TYPE.EXE.
func typeImage(t testing.TB) func(string) string {
	return func(text string) string {
		const verb = "    verb type\n"
		if !strings.Contains(text, verb) {
			t.Fatal("console.dcl's TYPE isn't as this test expects")
		}

		return strings.Replace(text, verb, "    verb type/image=\"SYS$SYSTEM:TYPE.EXE\"\n", 1)
	}
}

// typeSystem is a system whose TYPE is TYPE.EXE, the committed image,
// installed in SYS$SYSTEM, with the default directory [TEST], empty.
// DCLSHR isn't in SYS$SHARE: TYPE.EXE finds the copy built into govax.
func typeSystem(t *testing.T) *consoletest.System {
	t.Helper()

	s := consoletest.NewSystem(t, typeImage(t))
	s.WriteFile(sysvol.SysExe+"TYPE.EXE", dclshr.TypeImage(), sysvol.Binary)
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[TEST]", "SET DEFAULT SYS$SYSDEVICE:[TEST]")

	return s
}

// TestTypeImage types files with TYPE.EXE: one file; a wildcard, each
// file under its heading; a list, whose second element takes the first's
// directory; and a name that finds nothing, SEARCHFAIL in TYPE's
// facility, with the list going on after it and $STATUS its condition
// value, marked shown.
func TestTypeImage(t *testing.T) {
	t.Parallel()

	s := typeSystem(t)
	s.WriteText("[TEST]A.TXT", "alpha one", "alpha two")
	s.WriteText("[TEST]B.TXT", "beta")
	s.Quietly("CREATE/DIRECTORY [.SUB]")
	s.WriteText("[TEST.SUB]C.TXT", "gamma")
	s.WriteText("[TEST.SUB]D.TXT", "delta")

	for _, tc := range []struct {
		command string
		want    []string
	}{
		{"TYPE A.TXT", []string{"alpha one", "alpha two"}},
		{"TYPE *.TXT", []string{
			" ", "SYS$SYSDEVICE:[TEST]A.TXT;1", " ", "alpha one", "alpha two",
			" ", "SYS$SYSDEVICE:[TEST]B.TXT;1", " ", "beta",
		}},
		{"TYPE [.SUB]C.TXT,D.TXT", []string{
			" ", "SYS$SYSDEVICE:[TEST.SUB]C.TXT;1", " ", "gamma",
			" ", "SYS$SYSDEVICE:[TEST.SUB]D.TXT;1", " ", "delta",
		}},
		{"TYPE NOSUCH.TXT,B.TXT", []string{
			"%TYPE-W-SEARCHFAIL, error searching for SYS$SYSDEVICE:[TEST]NOSUCH.TXT;",
			"-RMS-E-FNF, file not found",
			" ", "SYS$SYSDEVICE:[TEST]B.TXT;1", " ", "beta",
		}},
		{"TYPE B.TXT,NOSUCH.TXT", []string{
			" ", "SYS$SYSDEVICE:[TEST]B.TXT;1", " ", "beta",
			"%TYPE-W-SEARCHFAIL, error searching for SYS$SYSDEVICE:[TEST]NOSUCH.TXT;",
			"-RMS-E-FNF, file not found",
		}},
	} {
		got := strings.TrimSuffix(s.Run(tc.command), "\n")
		if want := strings.Join(tc.want, "\n"); got != want {
			t.Errorf("%s:\n got:\n%s\nwant:\n%s", tc.command, got, want)
		}
	}

	s.Run("TYPE NOSUCH.TXT")

	if got := s.Run("SHOW SYMBOL $STATUS"); got != "  $STATUS == \"%X10951238\"\n" {
		t.Errorf("$STATUS after SEARCHFAIL: %q", got)
	}
}
