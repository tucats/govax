package termscript

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// reelTerm is a fake terminal that loads tape drives itself (a
// ReelLoader), recording each call.
type reelTerm struct {
	*fakeTerm
	calls  []string
	refuse bool
}

func (r *reelTerm) AttachReel(device, file string, writeLocked bool, capacity string) error {
	if r.refuse {
		return errors.New("no such drive")
	}

	how := "WRITE"
	if writeLocked {
		how = "NOWRITE"
	}

	r.calls = append(r.calls, strings.TrimSpace("ATTACH "+device+" "+file+" "+how+" "+capacity))

	return nil
}

func (r *reelTerm) DetachReel(device string) error {
	r.calls = append(r.calls, "DETACH "+device)

	return nil
}

// TestReelStatements: ATTACH REEL and DETACH REEL reach a ReelLoader
// with their arguments, the device and file decoded from the notation,
// and nothing is typed at the session (docs/planning/PHASE-198 -
// magtape driver.md, Decision 9).
func TestReelStatements(t *testing.T) {
	t.Parallel()

	term := &reelTerm{fakeTerm: newFake("$ ", true)}

	r := runScript(t, term, Options{}, `ATTACH REEL "MUA2:" "/tmp/wait.tap" WRITE
ATTACH REEL "MUA3:" "/tmp/short.tap" NOWRITE CAPACITY 1
DETACH REEL "MUA2:"
`)
	wantFailures(t, r)

	want := []string{"ATTACH MUA2: /tmp/wait.tap WRITE", "ATTACH MUA3: /tmp/short.tap NOWRITE 1", "DETACH MUA2:"}
	if !slices.Equal(term.calls, want) {
		t.Errorf("calls %q, want %q", term.calls, want)
	}

	if len(term.fed) != 0 {
		t.Errorf("keys typed: %q", term.fed)
	}

	if !strings.Contains(r.Capture, `ATTACH REEL "MUA3:" "/tmp/short.tap" NOWRITE CAPACITY 1`) {
		t.Errorf("the capture doesn't note the statement:\n%s", r.Capture)
	}
}

// TestReelStatementsRefused: a terminal that can't load a drive itself
// fails both statements, and so does a refused attach.
func TestReelStatementsRefused(t *testing.T) {
	t.Parallel()

	r := runScript(t, newFake("$ ", true), Options{}, `SET FAILURE CONTINUE
ATTACH REEL "MUA2:" "/tmp/wait.tap" WRITE
DETACH REEL "MUA2:"
`)
	wantReasons(t, r, "this terminal can't load a tape drive itself (ATTACH REEL is govax's)",
		"this terminal can't unload a tape drive itself (DETACH REEL is govax's)")

	r = runScript(t, &reelTerm{fakeTerm: newFake("$ ", true), refuse: true}, Options{},
		`ATTACH REEL "MUA9:" "/tmp/wait.tap" WRITE
`)
	wantReasons(t, r, "the reel /tmp/wait.tap can't be put in MUA9:, no such drive")
}

// TestReelStatementsChecked: WRITE or NOWRITE is required, and CAPACITY
// is a number.
func TestReelStatementsChecked(t *testing.T) {
	t.Parallel()

	for _, src := range []string{
		`ATTACH REEL "MUA2:" "/tmp/wait.tap"`,
		`ATTACH REEL "MUA2:" "/tmp/wait.tap" LOCKED`,
		`ATTACH REEL "MUA2:" "/tmp/wait.tap" WRITE CAPACITY big`,
		`DETACH REEL`,
	} {
		if _, err := Parse("t", src); err == nil {
			t.Errorf("%s: no error", src)
		}
	}
}

// wantReasons checks r's failures' reasons, in order.
func wantReasons(t *testing.T, r *Result, want ...string) {
	t.Helper()

	got := make([]string, 0, len(r.Failures))
	for _, f := range r.Failures {
		got = append(got, f.Reason)
	}

	if !slices.Equal(got, want) {
		t.Errorf("failures %q, want %q", got, want)
	}
}

// diskTerm is a fake terminal that loads disk drives itself (a
// DiskLoader), recording each call.
type diskTerm struct {
	*fakeTerm
	calls []string
}

func (d *diskTerm) AttachDisk(device, file string, writeLocked bool) error {
	how := "WRITE"
	if writeLocked {
		how = "NOWRITE"
	}

	d.calls = append(d.calls, "ATTACH "+device+" "+file+" "+how)

	return nil
}

func (d *diskTerm) DetachDisk(device string) error {
	d.calls = append(d.calls, "DETACH "+device)

	return nil
}

// TestDiskStatements: ATTACH DISK and DETACH DISK reach a DiskLoader,
// nothing typed; a terminal that isn't one fails both (docs/planning/
// PHASE-202 - image and incremental backup.md, Decision 2).
func TestDiskStatements(t *testing.T) {
	t.Parallel()

	term := &diskTerm{fakeTerm: newFake("$ ", true)}

	r := runScript(t, term, Options{}, `ATTACH DISK "DUA2:" "/tmp/source.dsk" WRITE
ATTACH DISK "DUA3:" "/tmp/fixture.dsk" NOWRITE
DETACH DISK "DUA2:"
`)
	wantFailures(t, r)

	want := []string{"ATTACH DUA2: /tmp/source.dsk WRITE", "ATTACH DUA3: /tmp/fixture.dsk NOWRITE", "DETACH DUA2:"}
	if !slices.Equal(term.calls, want) {
		t.Errorf("calls %q, want %q", term.calls, want)
	}

	if len(term.fed) != 0 {
		t.Errorf("keys typed: %q", term.fed)
	}

	r = runScript(t, newFake("$ ", true), Options{}, `SET FAILURE CONTINUE
ATTACH DISK "DUA2:" "/tmp/source.dsk" WRITE
DETACH DISK "DUA2:"
`)
	wantReasons(t, r, "this terminal can't load a disk drive itself (ATTACH DISK is govax's)",
		"this terminal can't unload a disk drive itself (DETACH DISK is govax's)")
}
