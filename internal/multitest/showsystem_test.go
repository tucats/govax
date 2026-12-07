package multitest_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestShowSystemSessions is SHOW SYSTEM in a multiuser system with
// several sessions (docs/planning/PHASE-145 - the system loop.md,
// Decision 8): JOB_CONTROL hibernates, the operator's process is the
// current one as it runs the command, and each user's waits at its
// prompt in LEF, a line apiece. On the host's clock, as a multiuser
// govax runs, the time the system waits idle is the null process's, not
// charged to anyone: a WAIT of 0.3 seconds adds nearly that much to it
// (all but what DCL runs as the wait begins), and the charged time and the null process's time add up to the
// uptime.
func TestShowSystemSessions(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	carol := corevms.UserAccount{Name: "CAROL", UIC: 0o200<<16 | 0o3}

	s := multitest.New(t, multitest.Options{
		System:   true,
		Accounts: []corevms.UserAccount{alice, bob, carol},
		Settings: map[string]string{"vax.hardware.clock": "true"},
	})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"ALICE", "BOB", "CAROL"} {
		if _, err := s.Login(name); err != nil {
			t.Fatal(err)
		}
	}

	sys := s.C.RTL.System
	nullBefore := sys.NullTime()

	op.Type("SHOW SYSTEM", "WAIT 00:00:00.30", `WRITE SYS$OUTPUT "AFTER"`)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	got := op.Transcript()

	for _, want := range []string{
		`(?m)^[0-9A-F]{8} JOB_CONTROL +HIB `,
		`(?m)^[0-9A-F]{8} SYSTEM +CUR `,
		`(?m)^[0-9A-F]{8} ALICE +LEF `,
		`(?m)^[0-9A-F]{8} BOB +LEF `,
		`(?m)^[0-9A-F]{8} CAROL +LEF `,
	} {
		if !regexp.MustCompile(want).MatchString(got) {
			t.Errorf("SHOW SYSTEM has no line like %s:\n%s", want, got)
		}
	}

	if n := strings.Count(got, "\n000"); n != 5 {
		t.Errorf("SHOW SYSTEM lists %d processes, want 5:\n%s", n, got)
	}

	// A VMS time unit is 100 ns: 0.3 seconds is 3,000,000. The wait's
	// first moments are DCL's, charged to SYSTEM: what it runs between
	// setting the WAIT's timer and waiting for it, which a stall of the
	// host can stretch (by half a millisecond once, under the full
	// suite's load). So the null process may get up to 10 ms less.
	if grew := sys.NullTime() - nullBefore; grew < 3_000_000-100_000 {
		t.Errorf("the null process's time grew by %d units across a WAIT of 0.3 seconds:\n%s", grew, got)
	}

	// On the host's clock each reading is a moment later than the last:
	// they agree to within a millisecond (10,000 units).
	charged, null := sys.ChargedTime(), sys.NullTime()
	up := sys.Clock() - sys.BootTime

	if diff := int64(up) - int64(charged+null); diff < 0 || diff > 10_000 {
		t.Errorf("charged %d + null %d is not the uptime %d", charged, null, up)
	}
}
