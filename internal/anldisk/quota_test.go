package anldisk_test

import (
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/tucats/govax/internal/anldisk"
	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/vmstime"
)

// quotaSample is the sample volume given a quota file whose usage is
// right (damage.GiveQuotas), built once.
var quotaSample = sync.OnceValues(func() ([]byte, error) {
	data, err := sample()
	if err != nil {
		return nil, err
	}

	dir, err := os.MkdirTemp("", "anldisk")
	if err != nil {
		return nil, err
	}

	defer os.RemoveAll(dir)

	path := filepath.Join(dir, "quota.dsk")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return nil, err
	}

	if err := damage.GiveQuotas(path); err != nil {
		return nil, err
	}

	return os.ReadFile(path)
})

// quotaDamaged is damaged's, over quotaSample.
func quotaDamaged(t *testing.T, harm func(v *damage.Volume) error) string {
	t.Helper()

	data, err := quotaSample()
	if err != nil {
		t.Fatalf("quota sample: %v", err)
	}

	path := filepath.Join(t.TempDir(), "quota.dsk")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	v, err := damage.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	err = harm(v)
	if cErr := v.Close(); err == nil {
		err = cErr
	}

	if err != nil {
		t.Fatalf("damaging the sample: %v", err)
	}

	return path
}

// The owners the tests use: SYSTEM, which owns the sample's files, and
// two others.
var (
	ownerSystem = uint32(security.SystemUIC)
	owner3001   = uint32(security.NewUIC(0o300, 1))
)

// TestQuotaStages holds stages 2 and 7 to VMS 7.1's (testdata/dq164,
// R7A): a volume whose quota file is right gives nothing at all; a wrong
// usage, an owner with files and no record, and a file given another
// owner behind the file system's back each give INCQUOTA, a two-line
// warning, the records' order first, then the owners without one.
func TestQuotaStages(t *testing.T) {
	t.Parallel()

	whole := analyze(t, quotaDamaged(t, func(*damage.Volume) error { return nil }))
	if len(whole.Findings) != 0 {
		t.Errorf("a volume whose quota file is right:\n%s", messages(whole))
	}

	// What SYSTEM's files take, from a scan of a volume whose record says
	// 1 block.
	stale := analyze(t, quotaDamaged(t, func(v *damage.Volume) error { return v.SetQuotaUsage(ownerSystem, 1) }))
	if len(stale.Findings) != 1 || stale.Findings[0].Ident != "INCQUOTA" {
		t.Fatalf("a wrong usage:\n%s", messages(stale))
	}

	actual := stale.Findings[0].Args[1].(uint32)

	want := "%ANALDISK-W-INCQUOTA, QUOTA.SYS indicates 1 blocks used,\n\tactual use is " +
		strconv.FormatUint(uint64(actual), 10) + " blocks for [1,4]\n"
	if got := messages(stale); got != want {
		t.Errorf("a wrong usage:\n%s\nwant\n%s", got, want)
	}

	// No record for SYSTEM: "indicates 0".
	removed := analyze(t, quotaDamaged(t, func(v *damage.Volume) error { return v.RemoveQuotaRecord(ownerSystem) }))

	want = "%ANALDISK-W-INCQUOTA, QUOTA.SYS indicates 0 blocks used,\n\tactual use is " +
		strconv.FormatUint(uint64(actual), 10) + " blocks for [1,4]\n"
	if got := messages(removed); got != want {
		t.Errorf("no record:\n%s\nwant\n%s", got, want)
	}

	// [D]ONE.TXT given to [300,1]: SYSTEM's record is over by the file's
	// blocks and its header, and [300,1], with no record, comes after.
	moved := analyze(t, quotaDamaged(t, func(v *damage.Volume) error {
		return v.SetOwner(number(t, v, "[D]ONE.TXT;1"), owner3001)
	}))

	if len(moved.Findings) != 2 {
		t.Fatalf("a file given away:\n%s", messages(moved))
	}

	took := moved.Findings[1].Args[1].(uint32)
	if moved.Findings[0].Args[0] != actual || moved.Findings[0].Args[1] != actual-took ||
		moved.Findings[1].Args[0] != uint32(0) || moved.Findings[1].Args[2] != "[300,1]" || took < 2 {
		t.Errorf("a file given away:\n%s", messages(moved))
	}
}

// TestQuotaRepair repairs each kind of stale quota file and scans it
// again: nothing is left, and the owner without a record has one, with
// its usage and [0,0]'s limits (1000 and 100, as a new quota file has
// them). It repairs both a
// container mounted nowhere and a volume mounted with its quotas on.
func TestQuotaRepair(t *testing.T) {
	t.Parallel()

	now, _ := vmstime.ParseVMSTime("01-JAN-2090 00:00:00.00")

	harm := func(v *damage.Volume) error {
		if err := v.SetQuotaUsage(ownerSystem, 1); err != nil {
			return err
		}

		return v.SetOwner(number(t, v, "[D]ONE.TXT;1"), owner3001)
	}

	check := func(t *testing.T, path string) {
		t.Helper()

		if again := analyze(t, path); len(again.Findings) != 0 {
			t.Errorf("after repair:\n%s", messages(again))
		}

		mounts := rms.NewMountTable()
		if err := mounts.Mount("DUA0", path, true); err != nil {
			t.Fatal(err)
		}

		defer func() { _ = mounts.Dismount("DUA0") }()

		e, err := mounts.ExamineQuota(security.SystemCredentials(), "DUA0", owner3001)
		if err != nil || e.Usage < 2 || e.PermQuota != 1000 || e.Overdraft != 100 {
			t.Errorf("[300,1]'s record: %+v, %v", e, err)
		}
	}

	t.Run("container", func(t *testing.T) {
		t.Parallel()

		path := quotaDamaged(t, harm)

		report, failed, err := rms.RepairContainer(path, anldisk.Options{Now: now})
		if err != nil || len(failed) > 0 {
			t.Fatalf("RepairContainer: %v %v", err, failed)
		}

		if len(report.Findings) != 2 {
			t.Errorf("the repair's scan:\n%s", messages(report))
		}

		check(t, path)
	})

	t.Run("mounted", func(t *testing.T) {
		t.Parallel()

		path := quotaDamaged(t, harm)

		mounts := rms.NewMountTable()
		if err := mounts.Mount("DUA0", path, true); err != nil {
			t.Fatal(err)
		}

		if !mounts.QuotasOn("DUA0") {
			t.Fatal("quotas off after MOUNT")
		}

		report, err := mounts.AnalyzeDiskStructure(security.SystemCredentials(), "DUA0", anldisk.Options{Now: now, Repair: true})
		if err != nil {
			t.Fatal(err)
		}

		if failed, err := mounts.RepairDiskStructure("DUA0", report); err != nil || len(failed) > 0 {
			t.Fatalf("RepairDiskStructure: %v %v", err, failed)
		}

		if err := mounts.Dismount("DUA0"); err != nil {
			t.Fatal(err)
		}

		check(t, path)
	})
}

// TestQuotaProbeVolume builds the probe's second-round volume
// (damage.BuildQuotaProbeVolume, testdata/dq164's genvol): ANALYZE finds
// nothing on it, and its entries are those the README shows.
func TestQuotaProbeVolume(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "r2.dsk")
	source := [][]byte{[]byte("\t.TITLE\tACPQ164"), []byte("\t.END")}

	if err := damage.BuildQuotaProbeVolume(path, source, func(string, ...any) {}); err != nil {
		t.Fatal(err)
	}

	if r := analyze(t, path); len(r.Findings) != 0 {
		t.Errorf("the second round's volume:\n%s", messages(r))
	}

	mounts := rms.NewMountTable()
	if err := mounts.Mount("DUA0", path, true); err != nil {
		t.Fatal(err)
	}

	defer func() { _ = mounts.Dismount("DUA0") }()

	system := security.SystemCredentials()

	for _, want := range []struct{ owner, perm, over uint32 }{
		{damage.QuotaProbeTester, 200, 50},
		{damage.QuotaProbeOther, 1000, 100},
		{damage.QuotaProbeEmpty, 22, 2},
	} {
		e, err := mounts.ExamineQuota(system, "DUA0", want.owner)
		if err != nil || e.PermQuota != want.perm || e.Overdraft != want.over {
			t.Errorf("%#x: %+v, %v", want.owner, e, err)
		}
	}
}
