package rms

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/vmstime"
	"github.com/tucats/ods2/volume"
)

// minute is a minute in VMS's ticks (100 nanoseconds).
const minute = int64(60 * 10_000_000)

// retention gives f's volume retention times of lo and hi minutes, as
// SET VOLUME/RETENTION writes them: negative delta times.
func (f *accessFixture) retention(lo, hi int64) {
	f.t.Helper()

	err := f.s.Mounts.SetVolume("DUA0", func(h *ondisk.HomeBlock) {
		h.RetentionMin = vmstime.VMSTime(-lo * minute)
		h.RetentionMax = vmstime.VMSTime(-hi * minute)
	})
	if err != nil {
		f.t.Fatalf("SetVolume: %v", err)
	}
}

// ident is the file spec's ident area, read from the volume.
func (f *accessFixture) ident(spec string) ondisk.Ident {
	f.t.Helper()

	dirs, name := split(spec)

	id, err := openEntry(f.t, f.vol, dirs, name).Header.Ident()
	if err != nil {
		f.t.Fatal(err)
	}

	return id
}

// setExpiration gives the file spec the expiration date at.
func (f *accessFixture) setExpiration(spec string, at vmstime.VMSTime) {
	f.t.Helper()

	dirs, name := split(spec)

	err := volume.UpdateHeader(openEntry(f.t, f.vol, dirs, name), func(_ *ondisk.FileHeader, id *ondisk.Ident) {
		id.ExpirationDate = at
	})
	if err != nil {
		f.t.Fatal(err)
	}
}

// near reports whether got is within a few seconds of want.
func near(got, want vmstime.VMSTime) bool {
	d := int64(got - want)

	return d > -5*10_000_000 && d < 5*10_000_000
}

// TestRetention: a volume's retention times give its files expiration
// dates as VMS 7.1's did (testdata/vol194's I01): a file made gets its
// creation plus the maximum, a read leaves a date that isn't due, a
// write moves it to the revision plus the maximum, and without
// retention a new file has none.
func TestRetention(t *testing.T) {
	f := newAccessFixture(t, "RT")
	f.retention(2, 5)

	// Made by DCL's way (CreateRecordFile) and by $CREATE.
	makeFile(t, f.s, security.SystemCredentials(), "DUA0:[RT]A.DAT")

	id := f.ident("DUA0:[RT]A.DAT")
	if id.ExpirationDate != id.CreationDate+vmstime.VMSTime(5*minute) {
		t.Errorf("made: expires %v, created %v; want 5 minutes later", id.ExpirationDate, id.CreationDate)
	}

	f.as(security.SystemCredentials())

	if sts, _ := f.create("DUA0:[RT]C.DAT", 0); sts&1 == 0 {
		t.Fatalf("$CREATE: %#x", sts)
	}

	id = f.ident("DUA0:[RT]C.DAT")
	if id.ExpirationDate == 0 || int64(id.ExpirationDate-id.CreationDate) < 5*minute {
		t.Errorf("$CREATE: expires %v, created %v; want at least 5 minutes later", id.ExpirationDate, id.CreationDate)
	}

	// A read: a date 4 minutes off is past the minimum and stays; one
	// a minute off is due, and moves to now plus the maximum.
	now := vmstime.FromTime(time.Now())
	far := now + vmstime.VMSTime(4*minute)
	f.setExpiration("DUA0:[RT]A.DAT", far)

	if sts, _ := f.open("DUA0:[RT]A.DAT", facGet); sts&1 == 0 {
		t.Fatalf("read: %#x", sts)
	}

	if got := f.ident("DUA0:[RT]A.DAT").ExpirationDate; got != far {
		t.Errorf("a read 4 minutes ahead of the date moved it to %v", got)
	}

	f.setExpiration("DUA0:[RT]A.DAT", now+vmstime.VMSTime(minute))

	if sts, _ := f.open("DUA0:[RT]A.DAT", facGet); sts&1 == 0 {
		t.Fatalf("read: %#x", sts)
	}

	if got := f.ident("DUA0:[RT]A.DAT").ExpirationDate; !near(got, now+vmstime.VMSTime(5*minute)) {
		t.Errorf("a read a minute ahead of the date: %v, want now plus 5 minutes", got)
	}

	// A write: the revision plus the maximum, whatever the date was.
	f.setExpiration("DUA0:[RT]A.DAT", far+vmstime.VMSTime(60*minute))

	if sts, _ := f.open("DUA0:[RT]A.DAT", facPut); sts&1 == 0 {
		t.Fatalf("write: %#x", sts)
	}

	id = f.ident("DUA0:[RT]A.DAT")
	if id.ExpirationDate != id.RevisionDate+vmstime.VMSTime(5*minute) {
		t.Errorf("written: expires %v, revised %v; want 5 minutes later", id.ExpirationDate, id.RevisionDate)
	}

	// No retention: none for a new file, and a read moves nothing.
	f.retention(0, 0)
	makeFile(t, f.s, security.SystemCredentials(), "DUA0:[RT]B.DAT")

	if got := f.ident("DUA0:[RT]B.DAT").ExpirationDate; got != 0 {
		t.Errorf("no retention: expires %v, want none", got)
	}

	f.setExpiration("DUA0:[RT]A.DAT", now)
	f.as(security.SystemCredentials())

	if sts, _ := f.open("DUA0:[RT]A.DAT", facGet); sts&1 == 0 {
		t.Fatalf("read: %#x", sts)
	}

	if got := f.ident("DUA0:[RT]A.DAT").ExpirationDate; got != now {
		t.Errorf("no retention: a read moved the date to %v", got)
	}
}

// fileBlocks gives the logical blocks the file spec holds.
func (f *accessFixture) fileBlocks(spec string) []uint32 {
	f.t.Helper()

	dirs, name := split(spec)

	var lbns []uint32

	for _, e := range openEntry(f.t, f.vol, dirs, name).Extents {
		for i := range e.Count {
			lbns = append(lbns, e.StartLBN+i)
		}
	}

	return lbns
}

// zeroed reports whether every block of lbns holds zeros.
func (f *accessFixture) zeroed(lbns []uint32) bool {
	f.t.Helper()

	for _, lbn := range lbns {
		data, err := f.s.Mounts.ReadLogical("DUA0", lbn, 1)
		if err != nil {
			f.t.Fatal(err)
		}

		if !bytes.Equal(data, make([]byte, len(data))) {
			return false
		}
	}

	return true
}

// TestEraseOnDelete: DELETE/ERASE and PURGE/ERASE leave zeros in the
// blocks they free, and SET FILE/ERASE_ON_DELETE has a plain DELETE do
// it; a plain DELETE leaves the data (testdata/vol194's J02 to J05).
func TestEraseOnDelete(t *testing.T) {
	f := newAccessFixture(t, "ER")
	sys := security.SystemCredentials()

	for _, name := range []string{"PLAIN", "ERASE", "MARKED"} {
		makeFile(t, f.s, sys, "DUA0:[ER]"+name+".DAT")
	}

	makeFile(t, f.s, sys, "DUA0:[ER]OLD.DAT")
	old := f.fileBlocks("DUA0:[ER]OLD.DAT")
	makeFile(t, f.s, sys, "DUA0:[ER]OLD.DAT")

	plain, erase, marked := f.fileBlocks("DUA0:[ER]PLAIN.DAT"), f.fileBlocks("DUA0:[ER]ERASE.DAT"), f.fileBlocks("DUA0:[ER]MARKED.DAT")

	if _, err := f.s.DeleteSelected("DUA0:[ER]PLAIN.DAT;*", FileSelection{}); err != nil {
		t.Fatal(err)
	}

	if f.zeroed(plain) {
		t.Error("a plain DELETE erased the file")
	}

	if _, err := f.s.DeleteSelected("DUA0:[ER]ERASE.DAT;*", FileSelection{Erase: true}); err != nil {
		t.Fatal(err)
	}

	if !f.zeroed(erase) {
		t.Error("DELETE/ERASE left the file's data")
	}

	objects, err := f.s.SecurityObjects("DUA0:[ER]MARKED.DAT;0")
	if err != nil || len(objects) != 1 {
		t.Fatalf("SecurityObjects: %v, %d", err, len(objects))
	}

	if err := objects[0].SetEraseOnDelete(true); err != nil {
		t.Fatal(err)
	}

	dirs, name := split("DUA0:[ER]MARKED.DAT")
	if openEntry(t, f.vol, dirs, name).Header.FileCharacteristics&ondisk.FchErase == 0 {
		t.Fatal("SET FILE/ERASE_ON_DELETE left FCH$V_ERASE clear")
	}

	if _, err := f.s.DeleteSelected("DUA0:[ER]MARKED.DAT;*", FileSelection{}); err != nil {
		t.Fatal(err)
	}

	if !f.zeroed(marked) {
		t.Error("a file marked erase on delete kept its data")
	}

	if _, err := f.s.PurgeSelected("DUA0:[ER]OLD.DAT", 1, FileSelection{Erase: true}); err != nil {
		t.Fatal(err)
	}

	if !f.zeroed(old) {
		t.Error("PURGE/ERASE left the old version's data")
	}
}

// TestAttributeItems: /FULL's file attributes line breaks between items
// at a terminal's width, the line before ending without its comma, as
// VMS 7.1's did at 80 columns (testdata/vol194's J03); without a width
// every item is on the one line.
func TestAttributeItems(t *testing.T) {
	a := FileAttributes{Allocated: 36, Characteristics: ondisk.FchErase}
	items := attributeItems(a, "No version limit")

	var b strings.Builder

	writeAttributeItems(&b, items, 80)

	want := "File attributes:    Allocation: 36, Extend: 0, Global buffer count: 0\n" +
		"                    No version limit, Erase before deletion\n"
	if b.String() != want {
		t.Errorf("at 80 columns:\n%s\nwant:\n%s", b.String(), want)
	}

	b.Reset()
	writeAttributeItems(&b, items, 0)

	want = "File attributes:    Allocation: 36, Extend: 0, Global buffer count: 0, No version limit, Erase before deletion\n"
	if b.String() != want {
		t.Errorf("in a file:\n%s\nwant:\n%s", b.String(), want)
	}
}
