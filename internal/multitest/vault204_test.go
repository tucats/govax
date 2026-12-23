package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// The vault (docs/planning/PHASE-204 - tape vault.md).

// runUntilWait runs s until a process waits silently for a volume, and
// returns the wait.
func runUntilWait(t *testing.T, s *multitest.System, lines ...*multitest.Line) *corevms.VolumeWait {
	t.Helper()

	sys := s.C.RTL.System

	if err := s.RunUntil(func() bool { return len(sys.VolumeWaits()) > 0 }); err != nil {
		var all []string
		for _, l := range lines {
			all = append(all, l.Transcript())
		}

		t.Fatalf("%v: no wait for a volume\n%s", err, strings.Join(all, "\n-----\n"))
	}

	return sys.VolumeWaits()[0]
}

// TestVaultNeeds204: what each request for a volume needs (Decision 4),
// with no vault: BACKUP's save to an empty tape drive waits silently for
// its first reel, the wait saying the label, the save set, and that it
// may be a new reel; a restore's wait says it reads; MOUNT's says its
// label alone. Given up, each fails as it would have without waiting. A
// disk's assisted mount says its need with its request.
func TestVaultNeeds204(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, a, c, _ := assistSystem(t)
	openDrives(t, s, "MUA1")
	s.WriteFile("DUA1:[ALICE]X.TXT", "the file BACKUP saves")

	sys := s.C.RTL.System

	steps := []struct {
		command string
		want    corevms.VaultNeed
		after   string
	}{
		{
			"BACKUP X.TXT MUA1:W52F01.BCK/REWIND",
			corevms.VaultNeed{Kind: corevms.VaultMount, Device: "MUA1", Label: "W52F01", Write: true, Create: true, SaveSet: "W52F01.BCK", Volume: 1},
			"medium is offline",
		},
		{
			"BACKUP MUA1:W52F01.BCK/SAVE_SET/LIST",
			corevms.VaultNeed{Kind: corevms.VaultMount, Device: "MUA1", Label: "W52F01", SaveSet: "W52F01.BCK", Volume: 1},
			"medium is offline",
		},
		{
			"MOUNT MUA1: VBG035",
			corevms.VaultNeed{Kind: corevms.VaultMount, Device: "MUA1", Label: "VBG035"},
			"medium is offline",
		},
	}

	for _, step := range steps {
		before := strings.Count(a.Transcript(), step.after)

		a.Type(step.command)
		w := runUntilWait(t, s, a)

		if got := w.Need(); got != step.want {
			t.Errorf("%s: the need is %+v, want %+v", step.command, got, step.want)
		}

		if w.User() != "ALICE" {
			t.Errorf("%s: the wait's user is %q", step.command, w.User())
		}

		// Nothing was asked of the operators.
		for _, r := range sys.OutstandingRequests() {
			t.Errorf("%s: a request: %v", step.command, r.Lines)
		}

		w.GiveUp()

		if err := s.RunUntil(func() bool { return strings.Count(a.Transcript(), step.after) > before }); err != nil {
			t.Fatalf("%s: %v\n%s", step.command, err, a.Transcript())
		}

		if waits := sys.VolumeWaits(); len(waits) != 0 {
			t.Errorf("%s: %d waits left", step.command, len(waits))
		}
	}

	// A disk's assisted mount asks the operators, its need beside the
	// request.
	a.Type("MOUNT DUA3: SCR191")
	runUntil(t, s, "Please mount volume SCR191 in device _GOVAX$DUA3:", c, a)

	requests := sys.OutstandingRequests()
	if len(requests) != 1 || requests[0].Need == nil {
		t.Fatalf("the requests: %+v", requests)
	}

	want := corevms.VaultNeed{Kind: corevms.VaultMount, Device: "DUA3", Disk: true, Label: "SCR191"}
	if got := *requests[0].Need; got != want || requests[0].User != "ALICE" {
		t.Errorf("the disk's need is %+v from %s, want %+v", got, requests[0].User, want)
	}

	c.Type("REPLY/ABORT=" + lastRequest(c.Transcript()))
	runUntil(t, s, "OPRABORT", a, c)
}
