package dclshr_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// selectionFiles makes [TEST]A.TXT, B.TXT, and [TEST.SUB]C.TXT on s,
// B.TXT owned by [200,201] and A.TXT expiring on 1-JAN-1990.
func selectionFiles(s *consoletest.System) {
	s.WriteText("[TEST]A.TXT", "alpha")
	s.WriteText("[TEST]B.TXT", "beta")
	s.Quietly("CREATE/DIRECTORY [.SUB]")
	s.WriteText("[TEST.SUB]C.TXT", "gamma")
	s.Quietly("SET FILE/OWNER_UIC=[200,201] B.TXT", "SET FILE/EXPIRATION_DATE=1-JAN-1990 A.TXT")
}

// selectionSystems are two systems with selectionFiles: one whose TYPE
// is TYPE.EXE, and one whose TYPE is govax's Go handler, the file
// selection qualifiers' rules as Phase 139 matched them to VMS 7.1.
func selectionSystems(t *testing.T) (image, handler *consoletest.System) {
	t.Helper()

	image = typeSystem(t)
	selectionFiles(image)

	handler = consoletest.NewSystem(t, nil)
	handler.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[TEST]", "SET DEFAULT SYS$SYSDEVICE:[TEST]")
	selectionFiles(handler)

	return image, handler
}

// TestTypeSelection: DCLSHR's file selection qualifiers choose the files
// TYPE.EXE types as the Go handler's rules choose them, each command's
// output and $STATUS the same on both systems: /EXCLUDE's names, with
// and without a directory, a relative one, an ellipsis, a version; the
// times and the date kinds; /BY_OWNER's forms; and each qualifier's
// failure, CLI's message shown and $STATUS its value. A few results are
// spelled out too, so that the two can't drift together.
func TestTypeSelection(t *testing.T) {
	t.Parallel()

	image, handler := selectionSystems(t)

	spelled := map[string]string{
		"TYPE [...]*.TXT/EXCLUDE=(A,B)":          " \nSYS$SYSDEVICE:[TEST.SUB]C.TXT;1\n \ngamma\n",
		"TYPE [...]*.TXT/EXPIRED/BEFORE=TODAY":   " \nSYS$SYSDEVICE:[TEST]A.TXT;1\n \nalpha\n",
		"TYPE [...]*.TXT/BY_OWNER=[200,201]":     " \nSYS$SYSDEVICE:[TEST]B.TXT;1\n \nbeta\n",
		"TYPE [...]*.TXT/SINCE=TOMORROW":         "",
		"TYPE A.TXT/EXCLUDE=A.TXT":               "",
		"TYPE [...]*.TXT/CREATED/MODIFIED/SINCE": "%CLI-F-CONFQUAL, conflicting qualifiers\n",
		"TYPE [...]*.TXT/MODIFIED":               "%CLI-F-QUALMISS, qualifier, /BEFORE or /SINCE, missing from command line\n",
		"TYPE [...]*.TXT/EXCLUDE=DUA0:A.TXT":     "%CLI-F-INVQUAVAL, value 'DUA0:A.TXT' invalid for /EXCLUDE qualifier\n",
		"TYPE [...]*.TXT/BY_OWNER=[GARBAGE]":     "%CLI-F-NOSUCHID, unknown rights identifier\n",
	}

	for _, command := range []string{
		"TYPE [...]*.TXT/EXCLUDE=B.TXT",
		"TYPE [...]*.TXT/EXCLUDE=[.SUB]*.*",
		"TYPE [...]*.TXT/EXCLUDE=[TEST...]C.TXT",
		"TYPE [...]*.TXT/EXCLUDE=[...]C.TXT",
		"TYPE [...]*.TXT/EXCLUDE=[TEST]",
		"TYPE [...]*.TXT/EXCLUDE=(A,B)",
		"TYPE [...]*.TXT/EXCLUDE=*.TXT;1",
		"TYPE [...]*.TXT/EXCLUDE=*.TXT;2",
		"TYPE [...]*.TXT/EXCLUDE=*.TXT;-1",
		"TYPE [...]*.TXT/EXCLUDE=%.TXT",
		"TYPE [.SUB]*.TXT/EXCLUDE=[-.SUB]C",
		"TYPE A.TXT/EXCLUDE=A.TXT",
		"TYPE A.TXT,B.TXT/EXCLUDE=A.TXT",
		"TYPE [...]*.TXT/EXCLUDE=DUA0:A.TXT",
		"TYPE [...]*.TXT/SINCE=TOMORROW",
		"TYPE [...]*.TXT/BEFORE=TOMORROW",
		"TYPE [...]*.TXT/SINCE",
		"TYPE [...]*.TXT/SINCE=YESTERDAY/BEFORE=TOMORROW",
		"TYPE [...]*.TXT/MODIFIED/SINCE=TODAY",
		"TYPE [...]*.TXT/EXPIRED/BEFORE=TODAY",
		"TYPE [...]*.TXT/EXPIRED/SINCE=1-JAN-1980",
		"TYPE [...]*.TXT/BACKUP/BEFORE=TOMORROW",
		"TYPE [...]*.TXT/CREATED/MODIFIED/SINCE",
		"TYPE [...]*.TXT/MODIFIED",
		"TYPE [...]*.TXT/SINCE=SOON",
		"TYPE [...]*.TXT/BY_OWNER",
		"TYPE [...]*.TXT/BY_OWNER=[GARBAGE]",
		"TYPE [...]*.TXT/BY_OWNER=[200,201]",
		"TYPE [...]*.TXT/BY_OWNER=[*,201]",
		"TYPE [...]*.TXT/BY_OWNER=[1,*]",
		"TYPE [...]*.TXT/BY_OWNER=[1,4]",
		"TYPE [...]*.TXT/BY_OWNER=[8,1]",
		"TYPE [...]*.TXT/BY_OWNER=[77777,1]",
		"TYPE [...]*.TXT/BY_OWNER=SYSTEM",
		"TYPE [...]*.TXT/BY_OWNER=[SYSTEM]",
		"TYPE [...]*.TXT/BY_OWNER=[SYSTEM,SYSTEM]",
		"TYPE [...]*.TXT/BY_OWNER=NOSUCHNAME",
	} {
		got, want := image.Run(command), handler.Run(command)
		if got != want {
			t.Errorf("%s:\nTYPE.EXE:\n%s\nGo's TYPE:\n%s", command, got, want)
		}

		if s, ok := spelled[command]; ok && got != s {
			t.Errorf("%s:\n got %q\nwant %q", command, got, s)
		}

		status, want := image.Run("SHOW SYMBOL $STATUS"), handler.Run("SHOW SYMBOL $STATUS")
		if status != want {
			t.Errorf("%s: $STATUS: TYPE.EXE %q, Go's TYPE %q", command, status, want)
		}
	}
}

// TestTypeConfirm: /CONFIRM asks TYPE.EXE's question about each file
// selected at the terminal, as Go's TYPE asks it: YES, NO, RETURN, 1,
// ALL, QUIT, an answer that isn't one (CLI-W-INVALANS and the question
// again), and Ctrl/Z, which takes no more files.
func TestTypeConfirm(t *testing.T) {
	t.Parallel()

	image, handler := selectionSystems(t)

	spelled := map[string]string{
		"y\nx\nq\n": "TYPE SYS$SYSDEVICE:[TEST]A.TXT;1 ? [N]:  \nSYS$SYSDEVICE:[TEST]A.TXT;1\n \nalpha\n" +
			"TYPE SYS$SYSDEVICE:[TEST]B.TXT;1 ? [N]: %CLI-W-INVALANS, X is an invalid answer\n" +
			"TYPE SYS$SYSDEVICE:[TEST]B.TXT;1 ? [N]: ",
	}

	for _, typed := range []string{"y\nx\nq\n", "a\n", "n\n\n1\n", "TRUE\nf\nYe\n", "", "Al\n"} {
		image.Console.In = strings.NewReader(typed)
		handler.Console.In = strings.NewReader(typed)

		const command = "TYPE [...]*.TXT/CONFIRM"

		got, want := image.Run(command), handler.Run(command)
		if got != want {
			t.Errorf("%s, typing %q:\nTYPE.EXE:\n%s\nGo's TYPE:\n%s", command, typed, got, want)
		}

		if s, ok := spelled[typed]; ok && got != s {
			t.Errorf("%s, typing %q:\n got %q\nwant %q", command, typed, got, s)
		}
	}
}
