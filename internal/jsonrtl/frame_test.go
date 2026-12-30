package jsonrtl_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// newSystem returns a whole govax with its system volume, the default
// directory an empty [TEST].
func newSystem(t *testing.T) *consoletest.System {
	t.Helper()

	s := consoletest.NewSystem(t, nil)
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[TEST]", "SET DEFAULT SYS$SYSDEVICE:[TEST]")

	return s
}

// build writes a MACRO program to NAME.MAR in the default directory, and
// assembles and links it with no options file: LINK must find the JSON$
// routines by itself. It fails the test if MACRO or LINK prints anything.
func build(t *testing.T, s *consoletest.System, name, source string) {
	t.Helper()

	s.WriteText("[TEST]"+name+".MAR", strings.Split(strings.TrimSuffix(source, "\n"), "\n")...)

	for _, command := range []string{"MACRO " + name, "LINK " + name} {
		if out := s.Run(command); out != "" {
			t.Fatalf("%s printed:\n%s", command, out)
		}
	}
}

// TestFrame checks the library's place in a system: a MACRO program links
// against SYS$SHARE:JSONRTL.EXE with no options file, the image activator
// finds the library at RUN, a routine runs and returns, and DCL shows the
// text of a JSON condition. The program gives JSON$TYPE the handle 0,
// which is no item: the type must come back JSON$K_INVALID (0), and the
// status, with which the program exits, JSON$_INVITEM.
func TestFrame(t *testing.T) {
	t.Parallel()

	s := newSystem(t)

	build(t, s, "FRAME", `
	.TITLE	FRAME
	$JSONDEF
	.PSECT	DATA,NOEXE,WRT,LONG
ITEM:	.LONG	0
TYPE:	.LONG	99
	.PSECT	CODE,EXE,NOWRT,LONG
	.ENTRY	FRAME,^M<>
	PUSHAL	TYPE
	PUSHAL	ITEM
	CALLS	#2,G^JSON$TYPE
	CMPL	TYPE,#JSON$K_INVALID
	BEQL	10$
	MOVL	#SS$_ABORT,R0		; the type was not cleared
10$:	RET
	.END	FRAME
`)

	if got, want := s.Run("RUN FRAME"), "%JSON-E-INVITEM, invalid JSON item\n"; got != want {
		t.Errorf("RUN FRAME printed %q, want %q", got, want)
	}

	if got, want := s.Run("SHOW SYMBOL $STATUS"), "  $STATUS == \"%X0FF98012\"\n"; got != want {
		t.Errorf("$STATUS is %q, want %q", got, want)
	}

	// The image is on the system volume, where a user looks for it.
	if got := s.Run(`WRITE SYS$OUTPUT F$SEARCH("SYS$SHARE:JSONRTL.EXE") .NES. ""`); got != "1\n" {
		t.Errorf("SYS$SHARE:JSONRTL.EXE: %s", got)
	}
}
