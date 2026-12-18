package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestTerminalFiles: DCL's OPEN of a terminal (docs/planning/PHASE-151 -
// multiuser close-out.md, step 6c). OPEN/WRITE of a terminal unit nobody
// is at works, and a WRITE to it goes nowhere, as on VMS (testdata/mu151,
// case T02); OPEN of the user's own terminal by name (TT:) writes to it;
// OPEN of a terminal someone else is at is refused (govax's choice).
// mu151 ran as SYSTEM; a user outside the system group is refused an
// idle unit at the TERMINAL template's profile (RMS$_PRV, as
// testdata/dev192's B01 refused TESTER LPA0:), so the operator opens
// TTA7: to the world first.
// RENAME of a terminal, an idle one or the user's own, finds no file, the
// name shown with its device as typed.
func TestTerminalFiles(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, bob}})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	// BOB stays at the prompt, on TTA1.
	b, err := s.Login("BOB")
	if err != nil {
		t.Fatal(err)
	}

	if out := s.Dispatch("SET SECURITY/CLASS=DEVICE/PROTECTION=(W:RWPL) TTA7:"); strings.Contains(out, "-F-") {
		t.Fatal(out)
	}

	a.Type(
		"OPEN/WRITE R TTA6:",
		"OPEN/WRITE X TT:",
		`WRITE X "to tt"`,
		"SHOW LOGICAL X",
		"CLOSE X",
		"OPEN/WRITE T02 TTA7:",
		`WRITE T02 "mu151 t02"`,
		"SHOW LOGICAL T02",
		"CLOSE T02",
		"OPEN/READ T02 TTA7:",
		"READ T02 LINE",
		"CLOSE T02",
		"RENAME TTA7: T02.TXT",
		"RENAME TT: T02.TXT",
		"OPEN/WRITE B TTA1:",
		"LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := a.Transcript()

	for _, want := range []string{
		"$ OPEN/WRITE R TTA6:\n%DCL-E-OPENOUT, error opening TTA6: as output\n-RMS-E-PRV, insufficient privilege or file protection violation\n",
		"$ WRITE X \"to tt\"\nto tt\n",
		`"X" = "_GOVAX$TTA0:" (LNM$PROCESS_TABLE)`,
		"$ OPEN/WRITE T02 TTA7:\n$ WRITE T02 \"mu151 t02\"\n$ SHOW LOGICAL T02\n",
		`"T02" = "_GOVAX$TTA7:" (LNM$PROCESS_TABLE)`,
		"$ READ T02 LINE\n%RMS-E-EOF, end of file detected\n",
		"$ RENAME TTA7: T02.TXT\n%RENAME-E-OPENIN, error opening TTA7:[USER].; as input\n-RMS-E-FNF, file not found\n",
		"$ RENAME TT: T02.TXT\n%RENAME-E-OPENIN, error opening TT:[USER].; as input\n-RMS-E-FNF, file not found\n",
		"$ OPEN/WRITE B TTA1:\n%SYSTEM-W-DEVALLOC, device already allocated to another user\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}

	if strings.Contains(b.Transcript(), "mu151") {
		t.Errorf("BOB's terminal got what was written to TTA7:\n%s", b.Transcript())
	}
}
