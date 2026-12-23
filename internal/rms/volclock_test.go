package rms

import (
	"testing"
	"time"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/ods2/vmstime"
)

// TestFileDatesFollowTheSystemClock: a file's dates on a volume are the
// system's time (MountTable.Clock), not the host's, as a VMS file's are
// its system's: a file made by DCL's way and by $CREATE, a write's
// revision, and the expiration date a read under retention moves. The
// clock is years from the host's, so a date the host gave can't pass;
// it's given after the volume is mounted, as corevms gives a table its
// clock, so the mounted volume follows the table's clock as it changes.
func TestFileDatesFollowTheSystemClock(t *testing.T) {
	f := newAccessFixture(t, "CK")

	now := vmsdef.Time(time.Date(2001, 2, 3, 4, 5, 6, 0, time.Local))
	f.s.Mounts.Clock = func() uint64 { return now }

	at := func() vmstime.VMSTime { return vmstime.VMSTime(now) }

	makeFile(t, f.s, security.SystemCredentials(), "DUA0:[CK]A.DAT")

	if id := f.ident("DUA0:[CK]A.DAT"); id.CreationDate != at() || id.RevisionDate != at() {
		t.Errorf("made: created %v, revised %v; want %v", id.CreationDate, id.RevisionDate, at())
	}

	f.as(security.SystemCredentials())

	if sts, _ := f.create("DUA0:[CK]C.DAT", 0); sts&1 == 0 {
		t.Fatalf("$CREATE: %#x", sts)
	}

	if id := f.ident("DUA0:[CK]C.DAT"); id.CreationDate != at() || id.RevisionDate != at() {
		t.Errorf("$CREATE: created %v, revised %v; want %v", id.CreationDate, id.RevisionDate, at())
	}

	// A write a day later revises the file then, its creation date left.
	created := at()
	now += uint64(24 * 60 * minute)

	if sts, _ := f.open("DUA0:[CK]A.DAT", facPut); sts&1 == 0 {
		t.Fatalf("write: %#x", sts)
	}

	if id := f.ident("DUA0:[CK]A.DAT"); id.RevisionDate != at() || id.CreationDate != created {
		t.Errorf("written: created %v, revised %v; want created %v, revised %v", id.CreationDate, id.RevisionDate, created, at())
	}

	// Under retention, a read of a file whose date is due moves it to the
	// system's time plus the maximum.
	f.retention(2, 5)
	f.setExpiration("DUA0:[CK]A.DAT", at()+vmstime.VMSTime(minute))

	if sts, _ := f.open("DUA0:[CK]A.DAT", facGet); sts&1 == 0 {
		t.Fatalf("read: %#x", sts)
	}

	if got, want := f.ident("DUA0:[CK]A.DAT").ExpirationDate, at()+vmstime.VMSTime(5*minute); got != want {
		t.Errorf("read under retention: expires %v, want %v", got, want)
	}
}

// TestVolumeClockWithoutOne: a table with no clock dates by the host's
// time.
func TestVolumeClockWithoutOne(t *testing.T) {
	t.Parallel()

	m := &MountTable{}

	before := vmsdef.Time(time.Now())
	got := uint64(m.volumeClock()())
	after := vmsdef.Time(time.Now())

	if got < before || got > after {
		t.Errorf("no clock: %v, want the host's time, between %v and %v", got, before, after)
	}

	if clockFrom(nil) != nil {
		t.Error("clockFrom(nil) is a clock, want nil (the host's)")
	}
}
