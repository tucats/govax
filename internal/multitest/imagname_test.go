package multitest_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestPseudoImageName: while a command VMS runs as an image is done in Go,
// the process's JPI$_IMAGNAME names the image VMS would have run
// (docs/planning/PHASE-159 - WHAT utility.md, D.7): ALICE's Ctrl/T during
// CREATE, waiting for its lines, says CREATE, and the operator's F$GETJPI
// of her IMAGNAME gives SYS$SYSTEM's CREATE.EXE;1 (VMS doesn't install
// it; this system has no system volume, so the name is the logical one).
// Once CREATE is done, and during a command DCL does itself (WAIT), she
// runs no image. Her CREATE waits for its lines without holding up the
// operator's session.
func TestPseudoImageName(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	creating := func() bool { return regexp.MustCompile(`(?m)^GOVAX::ALICE \S+ CREATE `).MatchString(a.Transcript()) }
	seen := func() bool { return strings.Contains(op.Transcript(), "IMG=[") }

	a.Type("SET CONTROL=T", "CREATE X.TXT")
	a.Press("\x14")
	a.TypeWhen(seen, "line one")
	a.KeysWhen(seen, func() string { return "\x1a" })
	a.Type(`WRITE SYS$OUTPUT "AFTER=[", F$GETJPI("","IMAGNAME"), "]"`, "WAIT 00:00:01")
	a.Press("\x14")
	a.Type("CREATE Y.TXT")
	a.Press("\x19")
	a.Type(`WRITE SYS$OUTPUT "CTRLY=[", F$GETJPI("","IMAGNAME"), "]"`)

	op.TypeWhen(creating, fmt.Sprintf(`WRITE SYS$OUTPUT "IMG=[", F$GETJPI("%08X","IMAGNAME"), "]"`, a.Env.Process.PID))

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	as, ops := a.Transcript(), op.Transcript()

	got := statusLine.FindAllStringSubmatch(as, -1)
	if len(got) != 2 || got[0][2] != "CREATE   " || got[1][2] != "  (DCL)  " {
		t.Errorf("ALICE's status lines %q in\n%s", got, as)
	}

	if !strings.Contains(ops, "IMG=[SYS$SYSTEM:CREATE.EXE;1]") {
		t.Errorf("the operator's F$GETJPI of ALICE's IMAGNAME:\n%s", ops)
	}

	if !strings.Contains(as, "CTRLY=[]") {
		t.Errorf("ALICE's IMAGNAME after Ctrl/Y in CREATE:\n%s", as)
	}

	if !strings.Contains(as, "AFTER=[]") {
		t.Errorf("ALICE's IMAGNAME after CREATE:\n%s", as)
	}
}
