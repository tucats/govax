package rms

import (
	"errors"
	"fmt"
	"testing"

	"github.com/tucats/govax/internal/security"
)

// TestQuotaEntryAPI: CREATE, ADD, and examine through the MountTable, as
// SHOW QUOTA and SYSMAN use them: [0,0]'s defaults, the duplicate, the
// owner without an entry, and quotas off.
func TestQuotaEntryAPI(t *testing.T) {
	t.Parallel()

	s, _ := profileSession(t, uicA, "WORK")
	system := security.SystemCredentials()

	if _, err := s.Mounts.ExamineQuota(system, "DUA0", uint32(uicA)); !errors.Is(err, ErrQuotaInactive) {
		t.Fatalf("examine with quotas off: %v, want ErrQuotaInactive", err)
	}

	if err := s.Mounts.CreateQuotaFile(system, "DUA0"); err != nil {
		t.Fatalf("CreateQuotaFile: %v", err)
	}

	if !s.Mounts.QuotasOn("DUA0") {
		t.Fatal("quotas off after CREATE")
	}

	if err := s.Mounts.CreateQuotaFile(system, "DUA0"); !errors.Is(err, ErrQuotaFileExists) {
		t.Errorf("a second CREATE: %v, want ErrQuotaFileExists", err)
	}

	// [0,0] is 1000/100, as VMS 7.1's CREATE wrote it.
	e, err := s.Mounts.ExamineQuota(system, "DUA0", 0)
	if err != nil || e.PermQuota != 1000 || e.Overdraft != 100 || e.Usage != 0 {
		t.Fatalf("[0,0]: %+v, %v", e, err)
	}

	if _, err := s.Mounts.ExamineQuota(system, "DUA0", uint32(uicA)); !errors.Is(err, ErrNoQuotaEntry) {
		t.Errorf("examine of an owner without an entry: %v, want ErrNoQuotaEntry", err)
	}

	// An ADD with the overdraft alone takes [0,0]'s quota.
	e, err = s.Mounts.AddQuota(system, "DUA0", uint32(uicA), QuotaLimits{Overdraft: 7, SetOverdraft: true})
	if err != nil || e.PermQuota != 1000 || e.Overdraft != 7 || e.Owner != uint32(uicA) {
		t.Fatalf("AddQuota: %+v, %v", e, err)
	}

	if _, err := s.Mounts.AddQuota(system, "DUA0", uint32(uicA), QuotaLimits{}); !errors.Is(err, ErrDuplicateQuota) {
		t.Errorf("a second ADD: %v, want ErrDuplicateQuota", err)
	}

	if _, err := s.Mounts.AddQuota(system, "DUA0", uint32(uicB), QuotaLimits{PermQuota: 33, SetPermQuota: true}); err != nil {
		t.Fatal(err)
	}

	// A process sees its own entry without access to the quota file
	// ((S:RWED,O:RWED,G:RE,W:) gives group 200 nothing), not another's.
	a := account(uicA, 0)

	if e, err := s.Mounts.ExamineQuota(a, "DUA0", uint32(uicA)); err != nil || e.Overdraft != 7 {
		t.Errorf("its own entry: %+v, %v", e, err)
	}

	if _, err := s.Mounts.ExamineQuota(a, "DUA0", uint32(uicB)); !errors.Is(err, ErrNoPrivilege) {
		t.Errorf("another's entry: %v, want ErrNoPrivilege", err)
	}

	// Nor may it add one, or make a quota file.
	if _, err := s.Mounts.AddQuota(a, "DUA0", uint32(uicC), QuotaLimits{}); !errors.Is(err, ErrNoPrivilege) {
		t.Errorf("ADD without access: %v, want ErrNoPrivilege", err)
	}

	if err := s.Mounts.DisableQuotas("DUA0"); err != nil {
		t.Fatal(err)
	}

	if err := s.Mounts.CreateQuotaFile(a, "DUA0"); !errors.Is(err, ErrNoPrivilege) {
		t.Errorf("CREATE without privilege: %v, want ErrNoPrivilege", err)
	}

	// The file is still there with quotas off.
	if err := s.Mounts.CreateQuotaFile(system, "DUA0"); !errors.Is(err, ErrQuotaFileExists) {
		t.Errorf("CREATE with the file there and quotas off: %v, want ErrQuotaFileExists", err)
	}
}

// TestQuotaPatterns: FindQuota's wildcards in the file's order, a walk
// that stops at the first entry the process may not see, MODIFY and
// REMOVE by pattern, REBUILD's count, and who may manage the quotas.
func TestQuotaPatterns(t *testing.T) {
	t.Parallel()

	s, _ := profileSession(t, uicA, "WORK")
	system := security.SystemCredentials()

	if err := s.Mounts.RebuildQuotas(system, "DUA0"); !errors.Is(err, ErrQuotaFileMissing) {
		t.Errorf("REBUILD with no quota file: %v, want ErrQuotaFileMissing", err)
	}

	if err := s.Mounts.CreateQuotaFile(system, "DUA0"); err != nil {
		t.Fatal(err)
	}

	for _, u := range []security.UIC{uicA, uicC, uicB} {
		if _, err := s.Mounts.AddQuota(system, "DUA0", uint32(u), QuotaLimits{}); err != nil {
			t.Fatal(err)
		}
	}

	walk := func(creds security.Credentials, p QuotaPattern) ([]uint32, error) {
		var (
			owners  []uint32
			context uint32
		)

		for {
			e, next, err := s.Mounts.FindQuota(creds, "DUA0", p, context)
			if errors.Is(err, ErrNoQuotaEntry) {
				return owners, nil
			}

			if err != nil {
				return owners, err
			}

			owners = append(owners, e.Owner)
			context = next
		}
	}

	all, err := walk(system, QuotaPattern{AllMembers: true, AllGroups: true})
	if want := []uint32{0, uint32(uicA), uint32(uicC), uint32(uicB)}; err != nil || fmt.Sprint(all) != fmt.Sprint(want) {
		t.Errorf("[*,*]: %v, %v; want %v", all, err, want)
	}

	group, _ := walk(system, QuotaPattern{Owner: uint32(uicA), AllMembers: true})
	if want := []uint32{uint32(uicA), uint32(uicB)}; fmt.Sprint(group) != fmt.Sprint(want) {
		t.Errorf("[200,*]: %v, want %v", group, want)
	}

	member, _ := walk(system, QuotaPattern{Owner: uint32(uicA), AllGroups: true})
	if want := []uint32{uint32(uicA), uint32(uicC)}; fmt.Sprint(member) != fmt.Sprint(want) {
		t.Errorf("[*,1]: %v, want %v", member, want)
	}

	// An account without access sees nothing past [0,0]... which isn't
	// its own either: the walk stops at once.
	seen, err := walk(account(uicA, 0), QuotaPattern{AllMembers: true, AllGroups: true})
	if len(seen) != 0 || !errors.Is(err, ErrNoPrivilege) {
		t.Errorf("[*,*] without access: %v, %v", seen, err)
	}

	// MODIFY and REMOVE.
	e, _, err := s.Mounts.ModifyQuota(system, "DUA0", QuotaPattern{Owner: uint32(uicC)}, 0,
		QuotaChange{QuotaLimits: QuotaLimits{PermQuota: 9, SetPermQuota: true}})
	if err != nil || e.PermQuota != 9 || e.Overdraft != 100 {
		t.Errorf("MODIFY: %+v, %v", e, err)
	}

	if _, _, err := s.Mounts.ModifyQuota(account(uicA, 0), "DUA0", QuotaPattern{Owner: uint32(uicA)}, 0, QuotaChange{}); !errors.Is(err, ErrNoPrivilege) {
		t.Errorf("MODIFY without access: %v", err)
	}

	if _, _, err := s.Mounts.RemoveQuota(system, "DUA0", QuotaPattern{Owner: uint32(uicC)}, 0); err != nil {
		t.Errorf("REMOVE: %v", err)
	}

	if _, _, err := s.Mounts.RemoveQuota(system, "DUA0", QuotaPattern{Owner: uint32(uicC)}, 0); !errors.Is(err, ErrNoQuotaEntry) {
		t.Errorf("a second REMOVE: %v", err)
	}

	// REBUILD counts SYSTEM's [WORK] (a header and its blocks) and gives
	// [1,4] an entry with [0,0]'s limits.
	if err := s.Mounts.RebuildQuotas(account(uicA, 0), "DUA0"); !errors.Is(err, ErrNoPrivilege) {
		t.Errorf("REBUILD without privilege: %v", err)
	}

	if err := s.Mounts.RebuildQuotas(system, "DUA0"); err != nil {
		t.Fatal(err)
	}

	if e, err := s.Mounts.ExamineQuota(system, "DUA0", uint32(security.SystemUIC)); err != nil || e.Usage == 0 || e.PermQuota != 1000 {
		t.Errorf("SYSTEM after REBUILD: %+v, %v", e, err)
	}

	// ENABLE and DISABLE need SYSPRV, a system UIC, or the volume.
	if err := s.Mounts.DisableQuotasAs(account(uicA, 0), "DUA0"); !errors.Is(err, ErrNoPrivilege) {
		t.Errorf("DISABLE without privilege: %v", err)
	}

	if err := s.Mounts.DisableQuotasAs(account(uicA, security.PrivSYSPRV), "DUA0"); err != nil {
		t.Errorf("DISABLE with SYSPRV: %v", err)
	}

	if err := s.Mounts.RebuildQuotas(system, "DUA0"); !errors.Is(err, ErrQuotaInactive) {
		t.Errorf("REBUILD with quotas off: %v", err)
	}

	if err := s.Mounts.EnableQuotasAs(account(security.NewUIC(1, 0o10), 0), "DUA0"); err != nil {
		t.Errorf("ENABLE by a system UIC: %v", err)
	}

	if st := QuotaStatus(ErrQuotaActive); st != vmsConst("SS$_QFACTIVE") {
		t.Errorf("QuotaStatus(ErrQuotaActive) = %#x", st)
	}
}
