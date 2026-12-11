package damage

import (
	"fmt"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
)

// The Phase 164 probe's second round (testdata/dq164/README.md, "Round
// 2") mounts a volume govax gave quotas on VMS 7.1, to see whether VMS
// reads govax's quota file as its own: SHOW QUOTA, SYSMAN's SHOW,
// ANALYZE/DISK_STRUCTURE, and REBUILD. The volume is also where the
// round's MACRO program, ACPQ164.MAR, is assembled and run.

// QuotaProbeLabel is the second round's volume label.
const QuotaProbeLabel = "DQ164R2"

// The owners the second round's volume gives files to: TESTER's UIC on
// the probe's VAX ([200,201]), and an owner with no account.
const (
	QuotaProbeTester = 0o200<<16 | 0o201
	QuotaProbeOther  = 0o300<<16 | 1
	QuotaProbeEmpty  = 0o300<<16 | 2
)

// BuildQuotaProbeVolume makes the second round's volume at path: the
// sample volume (BuildSample), labeled DQ164R2, with [D]ONE.TXT given to
// [200,201] and [D]TWO.TXT and [C]C01.TXT to C05.TXT to [300,1], then a
// quota file made and counted (GiveQuotas); then, with quotas on, an
// entry for [300,2] (22 blocks, overdraft 2) and [200,201]'s limits set
// to 200 and 50, the directories [Q] and [SRC], [Q]CHARGED.TXT (charged
// to SYSTEM as it is written), and [SRC]ACPQ164.MAR, whose records are
// source. Each step is told to log.
func BuildQuotaProbeVolume(path string, source [][]byte, log func(string, ...any)) error {
	if err := BuildSample(path, QuotaProbeLabel); err != nil {
		return err
	}

	if err := giveAway(path, log); err != nil {
		return err
	}

	if err := GiveQuotas(path); err != nil {
		return err
	}

	log("a quota file made, every owner counted (DISKQUOTA CREATE and REBUILD)")

	mounts := rms.NewMountTable()
	if err := mounts.Mount("DUA0", path, true); err != nil {
		return err
	}

	err := quotaProbeEntries(mounts, source, log)
	if dErr := mounts.Dismount("DUA0"); dErr != nil && err == nil {
		err = dErr
	}

	return err
}

// giveAway gives the second round's files their owners, raw, before the
// volume has a quota file.
func giveAway(path string, log func(string, ...any)) error {
	v, err := Open(path)
	if err != nil {
		return err
	}

	owners := []struct {
		spec  string
		owner uint32
	}{{SampleOne, QuotaProbeTester}, {SampleTwo, QuotaProbeOther}}

	for i := 1; i <= 5; i++ {
		owners = append(owners, struct {
			spec  string
			owner uint32
		}{fmt.Sprintf("[C]C%02d.TXT;1", i), QuotaProbeOther})
	}

	for _, o := range owners {
		n, nErr := v.Number(o.spec)
		if nErr == nil {
			nErr = v.SetOwner(n, o.owner)
		}

		if nErr != nil {
			err = nErr

			break
		}

		log("%s (file %d) given to [%o,%o]", o.spec, n, o.owner>>16, o.owner&0xFFFF)
	}

	if cErr := v.Close(); cErr != nil && err == nil {
		err = cErr
	}

	return err
}

// quotaProbeEntries makes the second round's entries and files with the
// volume's quotas on.
func quotaProbeEntries(mounts *rms.MountTable, source [][]byte, log func(string, ...any)) error {
	system := security.SystemCredentials()

	if _, err := mounts.AddQuota(system, "DUA0", QuotaProbeEmpty, rms.QuotaLimits{
		PermQuota: 22, SetPermQuota: true, Overdraft: 2, SetOverdraft: true,
	}); err != nil {
		return err
	}

	log("[300,2] added: quota 22, overdraft 2, no files")

	if _, _, err := mounts.ModifyQuota(system, "DUA0", rms.QuotaPattern{Owner: QuotaProbeTester}, 0, rms.QuotaChange{
		QuotaLimits: rms.QuotaLimits{PermQuota: 200, SetPermQuota: true, Overdraft: 50, SetOverdraft: true},
	}); err != nil {
		return err
	}

	log("[200,201]'s quota set to 200, its overdraft to 50")

	s := rms.NewSession(mounts)
	s.Credentials = func() security.Credentials { return system }

	for _, dir := range []string{"DUA0:[Q]", "DUA0:[SRC]"} {
		if _, err := s.CreateDirectory(dir, rms.CreateDirectoryOptions{}); err != nil {
			return fmt.Errorf("damage: creating %s: %w", dir, err)
		}
	}

	for _, f := range []struct {
		spec    string
		records [][]byte
	}{{"DUA0:[Q]CHARGED.TXT", lines("[Q]CHARGED.TXT", 300)}, {"DUA0:[SRC]ACPQ164.MAR", source}} {
		if _, err := s.CreateRecordFile(rms.FileLocation{Name: f.spec}, rms.TextRecords, f.records); err != nil {
			return fmt.Errorf("damage: creating %s: %w", f.spec, err)
		}
	}

	log("[Q] and [SRC] made, [Q]CHARGED.TXT and [SRC]ACPQ164.MAR written, charged to SYSTEM")

	return nil
}
