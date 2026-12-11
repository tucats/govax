package rms

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/backup"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// These tests are rms's disk quota rules (quota.go): a volume with a
// quota file, its quotas on, and work done by accounts without EXQUOTA,
// filling a quota through each kind of operation.

// quotaSession is a session on a fresh volume whose directory [WORK]
// every account may write, with a quota file giving uicA perm blocks
// and an overdraft of over, and the volume's quotas on. The session
// works as uicA, without privileges.
func quotaSession(t *testing.T, perm, over uint32) (*Session, *volume.Volume) {
	t.Helper()

	s, vol := profileSession(t, uicA, "WORK")

	q, err := volume.CreateQuotaFile(vol, ondisk.Uic{Group: 1, Member: 1}, volume.QuotaFileProtection)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := q.Add(diskUIC(uicA), perm, over, 0); err != nil {
		t.Fatal(err)
	}

	if err := q.Close(); err != nil {
		t.Fatal(err)
	}

	if err := s.Mounts.EnableQuotas("DUA0"); err != nil {
		t.Fatalf("EnableQuotas: %v", err)
	}

	if err := s.SetDefault("DUA0:[WORK]"); err != nil {
		t.Fatal(err)
	}

	setCreds(s, account(uicA, 0))

	return s, vol
}

// setCreds makes the session work with creds.
func setCreds(s *Session, creds security.Credentials) {
	s.Credentials = func() security.Credentials { return creds }
}

// usageOf is u's usage in the volume's quota file, -1 with no entry.
func usageOf(t *testing.T, s *Session, u security.UIC) int {
	t.Helper()

	q, err := s.Mounts.QuotaFile("DUA0")
	if err != nil {
		t.Fatalf("QuotaFile: %v", err)
	}

	rec, ok := q.Lookup(diskUIC(u))
	if !ok {
		return -1
	}

	return int(rec.Usage)
}

// addEntry gives u a quota entry.
func addEntry(t *testing.T, s *Session, u security.UIC, perm, over uint32) {
	t.Helper()

	q, err := s.Mounts.QuotaFile("DUA0")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := q.Add(diskUIC(u), perm, over, 0); err != nil {
		t.Fatal(err)
	}
}

// record is a 200-byte record: a few to a block.
var record = []byte(strings.Repeat("quota-rec", 23)[:200])

// fillDCL writes records to a file opened as DCL's OPEN /WRITE (or
// /APPEND) until n writes have been refused, and returns how many went
// through before each refusal.
func fillDCL(t *testing.T, f *DCLFile, refusals int) []int {
	t.Helper()

	var (
		runs []int
		ok   int
	)

	for range 2000 {
		sts := f.Put(record)

		switch sts {
		case rmsNormal:
			ok++

			continue
		case rmsExtendFailed:
		default:
			t.Fatalf("Put = %08X, want RMS$_NORMAL or RMS$_EXT", sts)
		}

		runs = append(runs, ok)
		ok = 0

		if len(runs) == refusals {
			return runs
		}
	}

	t.Fatalf("only %d refusals in 2000 writes", len(runs))

	return nil
}

// A create that doesn't fit the permanent quota is refused with RMS$_CRE
// over SS$_EXDISKQUOTA, and leaves no usage behind.
func TestQuotaCreateRefused(t *testing.T) {
	s, _ := quotaSession(t, 0, 10)

	_, err := s.OpenDCLFile(FileLocation{Name: "A.TXT"}, DCLAccess{Write: true})

	var de *DCLFileError
	if !errors.As(err, &de) || de.Status != rmsCreateFailed || de.STV != ssExDiskQuota {
		t.Fatalf("OPEN/WRITE over quota = %v, want RMS$_CRE, SS$_EXDISKQUOTA", err)
	}

	if _, err := s.CreateRecordFile(FileLocation{Name: "B.TXT"}, TextRecords, [][]byte{record}); !OverQuota(err) {
		t.Fatalf("CreateRecordFile over quota = %v, want a disk quota error", err)
	}

	if u := usageOf(t, s, uicA); u != 0 {
		t.Errorf("usage after refused creates = %d, want 0", u)
	}
}

// An open file's writes fill the permanent quota; the first extend past
// it is refused, the open's later ones go on into the overdraft, and
// the overdraft's end refuses them again. Deleting the file gives every
// block back.
func TestQuotaOverdraft(t *testing.T) {
	s, _ := quotaSession(t, 10, 5)

	f, err := s.OpenDCLFile(FileLocation{Name: "A.TXT"}, DCLAccess{Write: true})
	if err != nil {
		t.Fatal(err)
	}

	runs := fillDCL(t, f, 3)

	if runs[0] == 0 || runs[1] == 0 {
		t.Errorf("writes between refusals = %v: the quota, then the overdraft, should each take some", runs)
	}

	if runs[2] != 0 {
		t.Errorf("writes after the overdraft's end = %d, want 0", runs[2])
	}

	if u := usageOf(t, s, uicA); u != 15 {
		t.Errorf("usage at the overdraft's end = %d, want 15", u)
	}

	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Delete("A.TXT;*"); err != nil {
		t.Fatal(err)
	}

	if u := usageOf(t, s, uicA); u != 0 {
		t.Errorf("usage after DELETE = %d, want 0", u)
	}
}

// Each open starts unmarked: a second open of a file over its quota is
// refused its first extend again, then may use the overdraft.
func TestQuotaOverdraftPerOpen(t *testing.T) {
	s, _ := quotaSession(t, 10, 20)

	f, err := s.OpenDCLFile(FileLocation{Name: "A.TXT"}, DCLAccess{Write: true})
	if err != nil {
		t.Fatal(err)
	}

	fillDCL(t, f, 1)

	if sts := f.Put(record); sts != rmsNormal {
		t.Fatalf("Put after the first refusal = %08X, want the overdraft", sts)
	}

	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	g, err := s.OpenDCLFile(FileLocation{Name: "A.TXT"}, DCLAccess{Append: true})
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()

	runs := fillDCL(t, g, 2)
	if runs[1] == 0 {
		t.Errorf("appends after the second open's refusal = %v, want the rest of the overdraft", runs)
	}

	if u := usageOf(t, s, uicA); u != 30 {
		t.Errorf("usage = %d, want 30", u)
	}
}

// EXQUOTA lifts the limits, and is still charged.
func TestQuotaExquota(t *testing.T) {
	s, _ := quotaSession(t, 0, 0)
	setCreds(s, account(uicA, privEXQUOTA))

	if _, err := s.CreateRecordFile(FileLocation{Name: "A.TXT"}, TextRecords, [][]byte{record, record, record}); err != nil {
		t.Fatalf("create with EXQUOTA: %v", err)
	}

	if u := usageOf(t, s, uicA); u < 2 {
		t.Errorf("usage with EXQUOTA = %d, want the header and the blocks", u)
	}
}

// An owner with no entry is refused, unless EXQUOTA, which goes through
// uncharged.
func TestQuotaNoEntry(t *testing.T) {
	s, _ := quotaSession(t, 100, 0)
	setCreds(s, account(uicB, 0))

	if _, err := s.CreateRecordFile(FileLocation{Name: "B.TXT"}, TextRecords, [][]byte{record}); !OverQuota(err) {
		t.Fatalf("create with no entry = %v, want a disk quota error", err)
	}

	setCreds(s, account(uicB, privEXQUOTA))

	if _, err := s.CreateRecordFile(FileLocation{Name: "B.TXT"}, TextRecords, [][]byte{record}); err != nil {
		t.Fatalf("create with no entry and EXQUOTA: %v", err)
	}

	if u := usageOf(t, s, uicB); u != -1 {
		t.Errorf("uicB's usage = %d, want no entry", u)
	}
}

// A file given to another owner is charged to it when it fits; without
// room it's refused, and with EXQUOTA its owner changes uncharged. The
// old owner is credited either way.
func TestQuotaOwnerChange(t *testing.T) {
	s, _ := quotaSession(t, 100, 0)
	addEntry(t, s, uicB, 0, 0)

	if _, err := s.CreateRecordFile(FileLocation{Name: "A.TXT"}, TextRecords, [][]byte{record}); err != nil {
		t.Fatal(err)
	}

	had := usageOf(t, s, uicA)

	give := func(creds security.Credentials) error {
		setCreds(s, creds)

		o, err := s.FindSecurityObject("A.TXT")
		if err != nil {
			t.Fatal(err)
		}

		return o.SetOwnerProtection(uicB, o.Profile().Protection)
	}

	sysprv := uint64(1) << vmsConst("PRV$V_SYSPRV")

	if err := give(account(uicA, sysprv)); !OverQuota(err) {
		t.Fatalf("owner change past the quota = %v, want a disk quota error", err)
	}

	if u := usageOf(t, s, uicA); u != had {
		t.Errorf("uicA's usage after the refusal = %d, want %d", u, had)
	}

	if err := give(account(uicA, sysprv|privEXQUOTA)); err != nil {
		t.Fatalf("owner change with EXQUOTA: %v", err)
	}

	if a, b := usageOf(t, s, uicA), usageOf(t, s, uicB); a != 0 || b != 0 {
		t.Errorf("usage after the uncharged change = %d, %d, want 0, 0", a, b)
	}
}

// Quotas off charge nothing: DisableQuotas closes the quota file, and
// EnableQuotas opens it again.
func TestQuotaDisable(t *testing.T) {
	s, _ := quotaSession(t, 0, 0)

	if err := s.Mounts.DisableQuotas("DUA0"); err != nil {
		t.Fatal(err)
	}

	if err := s.Mounts.DisableQuotas("DUA0"); !errors.Is(err, ErrQuotaInactive) {
		t.Errorf("second DisableQuotas = %v, want ErrQuotaInactive", err)
	}

	if _, err := s.CreateRecordFile(FileLocation{Name: "A.TXT"}, TextRecords, [][]byte{record}); err != nil {
		t.Fatalf("create with quotas off: %v", err)
	}

	if err := s.Mounts.EnableQuotas("DUA0"); err != nil {
		t.Fatal(err)
	}

	if err := s.Mounts.EnableQuotas("DUA0"); !errors.Is(err, ErrQuotaActive) {
		t.Errorf("second EnableQuotas = %v, want ErrQuotaActive", err)
	}

	if u := usageOf(t, s, uicA); u != 0 {
		t.Errorf("usage = %d, want 0: nothing charged while off", u)
	}
}

// COPY of a file too big for the quota fails at its open, RMS$_CRE over
// SS$_EXDISKQUOTA, and leaves nothing charged.
func TestQuotaCopy(t *testing.T) {
	s, _ := quotaSession(t, 5, 100)

	host := filepath.Join(t.TempDir(), "big.txt")
	if err := os.WriteFile(host, []byte(strings.Repeat(string(record)+"\n", 40)), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := s.Copy(host, true, "BIG.TXT", false, CopyOptions{})

	var ce *CreateError
	if !errors.As(err, &ce) || ce.STV != ssExDiskQuota {
		t.Fatalf("COPY over quota = %v, want a CreateError over SS$_EXDISKQUOTA", err)
	}

	if u := usageOf(t, s, uicA); u != 0 {
		t.Errorf("usage after the refused COPY = %d, want 0", u)
	}
}

// CONVERT's $PUTs into an existing file are an open's extends: refused
// RMS$_EXT over SS$_EXDISKQUOTA past the quota, then the overdraft.
func TestQuotaConvert(t *testing.T) {
	s, _ := quotaSession(t, 4, 3)

	if _, err := s.CreateRecordFile(FileLocation{Name: "OUT.TXT"}, TextRecords, nil); err != nil {
		t.Fatal(err)
	}

	o, err := s.OpenConvertOutput("OUT.TXT", false, true)
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()

	refusals := 0

	for range 500 {
		sts, stv := o.Put(nil, record, false, false)
		if sts == rmsNormal {
			continue
		}

		if sts != rmsExtendFailed || stv != ssExDiskQuota {
			t.Fatalf("Put = %08X, %08X, want RMS$_EXT, SS$_EXDISKQUOTA", sts, stv)
		}

		if refusals++; refusals == 3 {
			break
		}
	}

	if u := usageOf(t, s, uicA); u != 7 {
		t.Errorf("usage = %d, want 7: the quota and the overdraft", u)
	}
}

// The ACP's create is refused SS$_EXDISKQUOTA past the quota; its
// extend of a file accessed for writing is refused, then has the
// overdraft.
func TestQuotaACP(t *testing.T) {
	s, _ := quotaSession(t, 6, 4)
	creds := account(uicA, 0)

	did, _, err := s.Mounts.ACPLookup("DUA0", mfd, "WORK.DIR;1")
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.Mounts.ACPCreate("DUA0", ACPCreateRequest{Directory: did, Name: "BIG.DAT", Blocks: 20, Credentials: &creds})
	if !errors.Is(err, ErrACPDiskQuota) {
		t.Fatalf("ACPCreate of 20 blocks = %v, want ErrACPDiskQuota", err)
	}

	if u := usageOf(t, s, uicA); u != 0 {
		t.Errorf("usage after the refused create = %d, want 0", u)
	}

	made, err := s.Mounts.ACPCreate("DUA0", ACPCreateRequest{Directory: did, Name: "A.DAT", Blocks: 2, Credentials: &creds})
	if err != nil {
		t.Fatal(err)
	}

	f, err := s.Mounts.ACPAccessWith("DUA0", made.FID, ACPAccessMode{Write: true, Credentials: &creds})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Deaccess() }()

	if _, err := f.Extend(10); !errors.Is(err, ErrACPDiskQuota) {
		t.Fatalf("Extend past the quota = %v, want ErrACPDiskQuota", err)
	}

	// 3 blocks used; the overdraft's 5, then 5 more cut to the 2 left.
	for _, n := range []uint32{5, 5} {
		if _, err := f.Extend(n); err != nil {
			t.Fatalf("Extend(%d) into the overdraft: %v", n, err)
		}
	}

	if _, err := f.Extend(1); !errors.Is(err, ErrACPDiskQuota) {
		t.Fatalf("Extend past the overdraft = %v, want ErrACPDiskQuota", err)
	}

	if u := usageOf(t, s, uicA); u != 10 {
		t.Errorf("usage = %d, want 10: the quota and the overdraft", u)
	}
}

// BACKUP's restore makes its files as the process's: one that doesn't
// fit its owner's quota is refused.
func TestQuotaRestore(t *testing.T) {
	s, _ := quotaSession(t, 1, 0)
	set := readSaveSet(t, "b69.bck")

	var big *backup.File

	for _, f := range set.Files {
		if !f.Directory() && f.Allocated > 1 && (big == nil || f.Allocated > big.Allocated) {
			big = f
		}
	}

	if big == nil {
		t.Fatal("no file in the save set to restore")
	}

	name := big.Name[strings.LastIndex(big.Name, "]")+1:]

	target, err := s.Locate("DUA0:[WORK]"+name, false)
	if err != nil {
		t.Fatal(err)
	}

	owner := diskUIC(uicA)
	if _, err := s.RestoreFile(target, big, RestoreOptions{Owner: &owner}); !OverQuota(err) {
		t.Fatalf("RestoreFile of %d blocks over a 1-block quota = %v, want a disk quota error", big.Allocated, err)
	}

	if u := usageOf(t, s, uicA); u != 0 {
		t.Errorf("usage after the refused restore = %d, want 0", u)
	}
}

// MOUNT turns quotas on when a volume mounted for writing has a quota
// file, and not for one mounted read-only; DISMOUNT closes the quota
// file, which then doesn't hold the volume open.
func TestQuotaMount(t *testing.T) {
	path := newTestVolumeFile(t, "QUOTA")
	m := NewMountTable()

	if err := m.Mount("DUA0", path, true); err != nil {
		t.Fatal(err)
	}

	if m.QuotasOn("DUA0") {
		t.Error("quotas on for a volume without a quota file")
	}

	vol, _ := m.Lookup("DUA0")

	q, err := volume.CreateQuotaFile(vol, ondisk.Uic{Group: 1, Member: 1}, volume.QuotaFileProtection)
	if err != nil {
		t.Fatal(err)
	}

	if err := q.Close(); err != nil {
		t.Fatal(err)
	}

	for _, write := range []bool{true, true, false} {
		if err := m.Dismount("DUA0"); err != nil {
			t.Fatalf("Dismount (quotas on: %v): %v", m.QuotasOn("DUA0"), err)
		}

		if err := m.Mount("DUA0", path, write); err != nil {
			t.Fatal(err)
		}

		if m.QuotasOn("DUA0") != write {
			t.Errorf("mount for writing %v: quotas on %v", write, m.QuotasOn("DUA0"))
		}
	}

	t.Cleanup(func() { _ = m.DismountAll() })

	if err := m.EnableQuotas("DUA0"); !errors.Is(err, ErrACPWriteLocked) {
		t.Errorf("EnableQuotas on a read-only mount = %v, want ErrACPWriteLocked", err)
	}
}

// QUOTA.SYS can't be deleted while quotas are on: it's open, RMS$_FLK
// (VMS 7.1: %DELETE-W-FILNOTDEL over -RMS-E-FLK, testdata/dq164).
func TestQuotaFileLocked(t *testing.T) {
	s, _ := quotaSession(t, 10, 0)
	setCreds(s, account(security.NewUIC(1, 4), uint64(1)<<vmsConst("PRV$V_BYPASS")))

	_, err := s.Delete("DUA0:[000000]QUOTA.SYS;1")

	var nd *NotDeletedError
	if !errors.As(err, &nd) || !nd.Locked["DUA0:[000000]QUOTA.SYS;1"] {
		t.Fatalf("DELETE of QUOTA.SYS with quotas on = %v, want it refused as locked", err)
	}
}
