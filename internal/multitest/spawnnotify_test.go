package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestSpawnNotify: SPAWN/NOWAIT/NOTIFY tells the subprocess's end at the
// spawner's terminal, in VMS 7.1's bytes (tt143's G02: two bells, on a
// row of its own, the prompt again after it), as a broadcast of class
// DCL that SET BROADCAST=NODCL silences (the opr150 probe's N05).
// /NOTIFY without /NOWAIT is DCL-W-NOTIFY (N06), and nothing is spawned
// (docs/planning/PHASE-150 - operators and users.md, Decision 12).
func TestSpawnNotify(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice}})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SPAWN/NOWAIT/NOTIFY WAIT 00:00:00.20")

	if err := s.RunUntil(func() bool { return strings.Contains(a.Transcript(), "has completed") }); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	a.Type("SPAWN/NOTIFY WAIT 00:00:00.20", "SET BROADCAST=NODCL", "SPAWN/NOWAIT/NOTIFY/PROCESS=QUIET WAIT 00:00:00.10",
		"WAIT 00:00:00.50", "SET BROADCAST=ALL", `WRITE SYS$OUTPUT "end"`)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	got := a.Transcript()

	if raw := a.RawOutput(); !strings.Contains(raw, "$ \r\n\a\aSubprocess ALICE_1 has completed\r\n\r\x00$ ") {
		t.Errorf("the notice at an empty prompt: %q", raw)
	}

	if !strings.Contains(got, "$ SPAWN/NOTIFY WAIT 00:00:00.20\n%DCL-W-NOTIFY, /NOTIFY not allowed - do not use with /WAIT or in batch jobs\n$ ") {
		t.Errorf("SPAWN/NOTIFY without /NOWAIT:\n%s", got)
	}

	if strings.Contains(got, "QUIET has completed") || !strings.Contains(got, "%DCL-S-SPAWNED, process QUIET spawned") {
		t.Errorf("SPAWN/NOTIFY after SET BROADCAST=NODCL:\n%s", got)
	}
}
