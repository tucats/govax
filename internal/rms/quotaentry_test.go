package rms

import (
	"errors"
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
