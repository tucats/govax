package dclshell_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestImageDriverPage: the few instructions that start an image and call
// $EXIT when it returns, its driver, are in a page of the process's own
// P1, at 7FFEDC00 in every process (corevms.ImageDriverPage). An image
// can read its driver and can't change it: user mode has no write
// access, and $SETPRT, $DELTVA, and $CRETVA refuse the page,
// SS$_PAGOWNVIO, since kernel mode owns it. A store to the page is an
// access violation, which ends that image and harms nothing: the next
// image has a driver of its own. The same in process 1 and in a
// subprocess, whose driver is another page at the same address.
func TestImageDriverPage(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[XDRV]", "SET DEFAULT SYS$SYSDEVICE:[XDRV]")

	// XDRV exits with 1 when every step is as it should be, and with the
	// failed step's own status otherwise (each a warning with its
	// message inhibited, so that DCL shows nothing).
	// A step that fails leaves with the step's own status, in R2. The
	// exit is too far for a byte branch, so each test branches round a
	// word branch to it: failIf("EQL") fails the step when Z is set.
	label := 0
	failIf := func(condition string) []string {
		label++

		over := map[string]string{"EQL": "BNEQ", "NEQ": "BEQL"}[condition]
		l := strconv.Itoa(label) + "$"

		return []string{"\t" + over + "\t" + l, "\tBRW\t90$", l + ":"}
	}

	service := func(status, call string) []string {
		lines := []string{"\tMOVL\t#" + status + ",R2", "\t" + call, "\tCMPL\tR0,#PAGOWNVIO"}

		return append(lines, failIf("NEQ")...)
	}

	// XDRV exits with 1 when every step is as it should be, and with the
	// failed step's own status otherwise (each a warning with its
	// message inhibited, so that DCL shows nothing).
	lines := []string{
		"\t.TITLE\tXDRV",
		"PAGE = ^X7FFEDC00",
		"PAGOWNVIO = ^X1EC",
		"RANGE:\t.LONG\tPAGE",
		"\t.LONG\tPAGE+511",
		"\t.ENTRY\tSTART,^M<R2>",
		// The page can be read, and it holds this image's driver.
		"\tMOVL\t#^X10000008,R2",
		"\tPROBER\t#0,#4,@#PAGE",
	}
	lines = append(lines, failIf("EQL")...)
	lines = append(lines, "\tTSTL\t@#PAGE")
	lines = append(lines, failIf("EQL")...)

	// User mode can't write it.
	lines = append(lines, "\tMOVL\t#^X10000010,R2", "\tPROBEW\t#0,#4,@#PAGE")
	lines = append(lines, failIf("NEQ")...)

	// Nor change its protection, delete it, or create a new page in its
	// place.
	lines = append(lines, service("^X10000018", "$SETPRT_S INADR=RANGE,PROT=#4")...)
	lines = append(lines, service("^X10000020", "$DELTVA_S INADR=RANGE")...)
	lines = append(lines, service("^X10000028", "$CRETVA_S INADR=RANGE")...)

	// The driver is still there, and the image returns into it.
	lines = append(lines, "\tMOVL\t#^X10000030,R2", "\tTSTL\t@#PAGE")
	lines = append(lines, failIf("EQL")...)
	lines = append(lines,
		"\tMOVL\t#1,R0",
		"\tRET",
		"90$:\tPUSHL\tR2",
		"\tCALLS\t#1,G^SYS$EXIT",
		"\t.END\tSTART")

	s.WriteText("[XDRV]XDRV.MAR", lines...)

	// XDRVW writes over its own driver, or tries to.
	s.WriteText("[XDRV]XDRVW.MAR",
		"\t.TITLE\tXDRVW",
		"\t.ENTRY\tSTART,^M<>",
		"\tCLRL\t@#^X7FFEDC00",
		"\tMOVL\t#1,R0",
		"\tRET",
		"\t.END\tSTART")

	s.Quietly("MACRO XDRV", "LINK XDRV", "MACRO XDRVW", "LINK XDRVW", "SET NOON")

	s.WriteText("[XDRV]BOTH.COM",
		"$ SET NOON",
		"$ RUN XDRV",
		"$ SHOW SYMBOL $STATUS",
		"$ RUN XDRVW",
		"$ RUN XDRV",
		"$ SHOW SYMBOL $STATUS")

	check := func(where, out string) {
		t.Helper()

		first, rest, found := strings.Cut(out, "%SYSTEM-F-ACCVIO")
		if !found {
			t.Fatalf("%s: the store to the driver's page was no access violation:\n%s", where, out)
		}

		if !strings.Contains(rest, "virtual address=7FFEDC00") {
			t.Errorf("%s: the access violation isn't at the driver's page:\n%s", where, rest)
		}

		for when, part := range map[string]string{"before": first, "after": rest} {
			if !strings.Contains(part, `$STATUS == "%X00000001"`) {
				t.Errorf("%s: XDRV %s the store: its status isn't success:\n%s", where, when, part)
			}
		}
	}

	check("process 1", s.Run("RUN XDRV")+s.Run("SHOW SYMBOL $STATUS")+s.Run("RUN XDRVW")+
		s.Run("RUN XDRV")+s.Run("SHOW SYMBOL $STATUS"))

	check("a subprocess", s.Run("SPAWN @BOTH"))
}
