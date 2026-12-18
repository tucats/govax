package dclcmd_test

import (
	"strings"
	"testing"
)

// TestDeviceTemplates: SHOW SECURITY/CLASS=SECURITY_CLASS DEVICE lists
// the class's own profile and its eleven templates as VMS 7.1 did
// (testdata/dev192's A01); SET SECURITY/CLASS=SECURITY_CLASS
// /PROFILE=TEMPLATE=name changes one, which a device made afterwards
// takes and one made before doesn't; /PROFILE=TEMPLATE alone is DEFAULT.
func TestDeviceTemplates(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)

	got := s.Run("SHOW SECURITY/CLASS=SECURITY_CLASS DEVICE")

	head := "\nDEVICE object of class SECURITY_CLASS\n" +
		"     Owner: [SYSTEM]\n" +
		"     Protection: (System: RW, Owner: RW, Group: R, World: R)\n" +
		"     Access Control List: <empty>\n" +
		"\n  Template: DISK\n" +
		"     Owner: [SYSTEM]\n" +
		"     Protection: (System: RWPL, Owner: RWPL, Group: R, World)\n" +
		"     Access Control List: <empty>\n" +
		"\n  Template: TAPE\n"
	if !strings.HasPrefix(got, head) {
		t.Errorf("SHOW SECURITY/CLASS=SECURITY_CLASS DEVICE:\n%s\nwant to start\n%s", got, head)
	}

	order := []string{"DISK", "TAPE", "COMMUNICATION", "TERMINAL", "CARDREADER", "PRINTER",
		"WORKSTATION", "REALTIME", "BUS", "MAILBOX", "DEFAULT"}
	at := 0

	for _, name := range order {
		i := strings.Index(got[at:], "  Template: "+name+"\n")
		if i < 0 {
			t.Fatalf("no template %s in its place:\n%s", name, got)
		}

		at += i + 1
	}

	if !strings.Contains(got, "  Template: MAILBOX\n     Owner: [0,0]\n     Protection: (System: RWPL, Owner: RWPL, Group: RWPL, World: RWPL)\n") {
		t.Errorf("MAILBOX's template:\n%s", got)
	}

	// The TERMINAL template changed: a terminal made afterwards takes it,
	// one there before keeps its own.
	s.Quietly("DEFINE/DEVICE TTA5/DEVCLASS=TERM")
	s.Quietly("SET SECURITY/CLASS=SECURITY_CLASS/PROFILE=TEMPLATE=TERMINAL/PROTECTION=(G:R) DEVICE")

	if got := s.Run("SHOW SECURITY/CLASS=SECURITY_CLASS DEVICE"); !strings.Contains(got,
		"  Template: TERMINAL\n     Owner: [SYSTEM]\n     Protection: (System: RWPL, Owner: RWPL, Group: R, World)\n") {
		t.Errorf("the TERMINAL template after the change:\n%s", got)
	}

	s.Quietly("DEFINE/DEVICE TTA6/DEVCLASS=TERM")

	if got := s.Run("SHOW SECURITY/CLASS=DEVICE TTA6:"); !strings.Contains(got, "Protection: (System: RWPL, Owner: RWPL, Group: R, World)\n") {
		t.Errorf("a terminal made after the change:\n%s", got)
	}

	if got := s.Run("SHOW SECURITY/CLASS=DEVICE TTA5:"); !strings.Contains(got, "Protection: (System: RWPL, Owner: RWPL, Group, World)\n") {
		t.Errorf("a terminal made before the change:\n%s", got)
	}

	// /PROFILE=TEMPLATE alone is the DEFAULT template.
	s.Quietly("SET SECURITY/CLASS=SECURITY_CLASS/PROFILE=TEMPLATE/PROTECTION=(W:R) DEVICE")

	if got := s.Run("SHOW SECURITY/CLASS=SECURITY_CLASS DEVICE"); !strings.HasSuffix(got,
		"  Template: DEFAULT\n     Owner: [SYSTEM]\n     Protection: (System: RWPL, Owner: RWPL, Group: RWPL, World: R)\n     Access Control List: <empty>\n") {
		t.Errorf("the DEFAULT template after /PROFILE=TEMPLATE:\n%s", got)
	}

	// SECURITY_CLASS's own: one template, DEFAULT, its own profile.
	want := "\nSECURITY_CLASS object of class SECURITY_CLASS\n" +
		"     Owner: [SYSTEM]\n" +
		"     Protection: (System: RW, Owner: RW, Group: R, World: R)\n" +
		"     Access Control List: <empty>\n" +
		"\n  Template: DEFAULT\n" +
		"     Owner: [SYSTEM]\n" +
		"     Protection: (System: RW, Owner: RW, Group: R, World: R)\n" +
		"     Access Control List: <empty>\n"
	if got := s.Run("SHOW SECURITY/CLASS=SECURITY_CLASS SECURITY_CLASS"); got != want {
		t.Errorf("SECURITY_CLASS:\n%q\nwant\n%q", got, want)
	}

	if got := s.Run("SET SECURITY/CLASS=SECURITY_CLASS/PROFILE=TEMPLATE=NOSUCH/PROTECTION=(W:R) DEVICE"); !strings.Contains(got, "NOSUCHOBJ") {
		t.Errorf("an unknown template: %q", got)
	}
}

// TestSetProtectionDevice: SET PROTECTION=(code)/DEVICE is SET
// SECURITY/CLASS=DEVICE/PROTECTION by another name: the categories given
// change, the rest are kept, $STATUS %X10000001 (testdata/dev192's F01).
func TestSetProtectionDevice(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)
	s.Quietly("DEFINE/DEVICE TTA5/DEVCLASS=TERM")

	if got := s.Run("SET PROTECTION=(W:R)/DEVICE TTA5:"); got != "" {
		t.Errorf("SET PROTECTION=(W:R)/DEVICE TTA5: said %q", got)
	}

	if got := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(got, `$STATUS == "%X10000001"`) {
		t.Errorf("$STATUS: %q", got)
	}

	want := "     Protection: (System: RWPL, Owner: RWPL, Group, World: R)\n"
	if got := s.Run("SHOW SECURITY/CLASS=DEVICE TTA5:"); !strings.Contains(got, want) {
		t.Errorf("after SET PROTECTION=(W:R)/DEVICE:\n%s\nwant %q", got, want)
	}

	// No code changes nothing; /DEFAULT with /DEVICE conflicts.
	s.Quietly("SET PROTECTION/DEVICE TTA5:")

	if got := s.Run("SHOW SECURITY/CLASS=DEVICE TTA5:"); !strings.Contains(got, want) {
		t.Errorf("after SET PROTECTION/DEVICE:\n%s", got)
	}

	if got := s.Run("SET PROTECTION=(W)/DEVICE/DEFAULT TTA5:"); !strings.Contains(got, "CONFLICT") {
		t.Errorf("/DEVICE/DEFAULT: %q", got)
	}
}
