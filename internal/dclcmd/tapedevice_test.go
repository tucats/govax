package dclcmd_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/rms"
)

// tapeDVIItems are the items of testdata/tp197's TP197D.COM that tell a
// drive's kind and state, with what VMS 7.1 answered for simh's empty
// MUA1: (D01), integers in hexadecimal as TP197D.COM writes them.
var tapeDVIItems = []struct{ item, want string }{
	{"DEVCLASS", "%X00000002"},
	{"DEVTYPE", "%X00000008"},
	{"DEVCHAR", "%X0C444038"},
	{"DEVCHAR2", "%X00002221"},
	{"DEVDEPEND", "%X000004C0"},
	{"DEVDEPEND2", "%X00000104"},
	{"DEVBUFSIZ", "%X00000800"},
	{"DEVSTS", "%X00000000"},
	{"STS", "%X00000010"},
	{"AVL", "TRUE"},
	{"MNT", "FALSE"},
	{"FOD", "TRUE"},
	{"SQD", "TRUE"},
	{"RND", "FALSE"},
	{"SHR", "FALSE"},
	{"ALL", "FALSE"},
	{"DIR", "TRUE"},
	{"ELG", "TRUE"},
	{"REFCNT", "%X00000000"},
	{"OWNUIC", "[SYSTEM]"},
	{"PID", ""},
	{"VPROT", "SYSTEM=RWED, OWNER=RWED, GROUP=R, WORLD"},
	{"VOLNAM", ""},
	{"VOLNUMBER", "%X00000000"},
	{"VOLCOUNT", "%X00000000"},
	{"MAXBLOCK", "%X00000000"},
	{"MEDIA_NAME", "TU81"},
	{"MEDIA_TYPE", "MU"},
	{"MEDIA_ID", "%X6D695051"},
	{"DEVLOCKNAM", "3A3141554D245841564F475F"}, // "_GOVAX$MUA1:" backwards
}

// tapeDVI is F$GETDVI's answer for item of device, written as TP197D.COM
// writes it: an integer in hexadecimal.
func tapeDVI(s *consoletest.System, device, item string) string {
	out := strings.TrimRight(s.Run(fmt.Sprintf(`WRITE SYS$OUTPUT F$GETDVI("%s","%s")`, device, item)), "\n")

	if isNumber(out) {
		var n int64

		_, _ = fmt.Sscan(out, &n)
		out = fmt.Sprintf("%%X%08X", uint32(n))
	}

	return out
}

// TestTapeDrives: STARTUP.COM defines four TU81 tape drives, MUA0: to
// MUA3:, which answer F$GETDVI, SHOW DEVICE, and SHOW SECURITY as VMS
// 7.1's did on simh (testdata/tp197's S00, D01, and D02), and ALLOCATE
// takes one by its name, by MU:, the class's first free drive, and by
// /GENERIC TU81.
func TestTapeDrives(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	for _, c := range tapeDVIItems {
		if got := tapeDVI(s, "MUA1:", c.item); got != c.want {
			t.Errorf("F$GETDVI(MUA1:, %s) = %q, want %q", c.item, got, c.want)
		}
	}

	if got := tapeDVI(s, "MUA4:", "EXISTS"); got != "FALSE" {
		t.Errorf("F$GETDVI(MUA4:, EXISTS) = %q: STARTUP.COM defines four drives", got)
	}

	brief := func(allocated string) string {
		return "\n" +
			"Device                  Device           Error    Volume         Free  Trans Mnt\n" +
			" Name                   Status           Count     Label        Blocks Count Cnt\n" +
			"GOVAX$MUA0:             Online" + allocated + "\n" +
			"GOVAX$MUA1:             Online               0\n" +
			"GOVAX$MUA2:             Online               0\n" +
			"GOVAX$MUA3:             Online               0\n"
	}

	if got, want := s.Run("SHOW DEVICE MU"), brief("               0"); got != want {
		t.Errorf("SHOW DEVICE MU:\n%s\nwant\n%s", got, want)
	}

	// The sentence wraps at 80 columns, as VMS 7.1's did.
	const (
		idle = "Magtape GOVAX$MUA1:, device type TU81, is online, file-oriented device,\n" +
			"    available to cluster, error logging is enabled.\n"
		allocated = "Magtape GOVAX$MUA1:, device type TU81, is online, allocated, file-oriented\n" +
			"    device, available to cluster, error logging is enabled.\n"
	)

	full := func(sentence, owner, pid, refs string) string {
		return "\n" + sentence +
			"\n" +
			"    Error count                    0    Operations completed                  0\n" +
			fmt.Sprintf("    Owner process           %8s    Owner UIC                      [SYSTEM]\n", owner) +
			"    Owner process ID        " + pid + "    Dev Prot            S:RWPL,O:RWPL,G:R,W\n" +
			"    Reference count                " + refs + "    Default buffer size                2048\n" +
			"    Density                     1600    Format                        Normal-11\n" +
			"\n" +
			"  Volume status:  no-unload on dismount, odd parity.\n" +
			"\n"
	}

	if got, want := s.Run("SHOW DEVICE/FULL MUA1:"), full(idle, `""`, "00000000", "0"); got != want {
		t.Errorf("SHOW DEVICE/FULL MUA1:\n%s\nwant\n%s", got, want)
	}

	wantSecurity := "\n_GOVAX$MUA0: object of class DEVICE\n" +
		"     Owner: [SYSTEM]\n" +
		"     Protection: (System: RWPL, Owner: RWPL, Group: R, World)\n" +
		"     Access Control List: <empty>\n"
	if got := s.Run("SHOW SECURITY/CLASS=DEVICE MUA0:"); got != wantSecurity {
		t.Errorf("SHOW SECURITY/CLASS=DEVICE MUA0:\n%s\nwant\n%s", got, wantSecurity)
	}

	// ALLOCATE of a drive by its name: DEV$M_ALL and the reference.
	if got := s.Run("ALLOCATE MUA1:"); got != "%DCL-I-ALLOC, _GOVAX$MUA1: allocated\n" {
		t.Errorf("ALLOCATE MUA1:\n%s", got)
	}

	if got := tapeDVI(s, "MUA1:", "DEVCHAR"); got != "%X0CC44038" {
		t.Errorf("an allocated drive's DEVCHAR = %s, want %%X0CC44038", got)
	}

	pid := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$GETJPI("","PID")`))
	process := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$GETJPI("","PRCNAM")`))

	if got, want := s.Run("SHOW DEVICE/FULL MUA1:"), full(allocated, fmt.Sprintf("%q", process), pid, "1"); got != want {
		t.Errorf("SHOW DEVICE/FULL of an allocated MUA1:\n%s\nwant\n%s", got, want)
	}

	s.Run("DEALLOCATE MUA1:")

	// The class's first free drive, then the first free TU81.
	if got := s.Run("ALLOCATE MU: TAPE"); got != "%DCL-I-ALLOC, _GOVAX$MUA0: allocated\n" {
		t.Errorf("ALLOCATE MU: TAPE:\n%s", got)
	}

	if got, want := s.Run("SHOW DEVICE MU"), brief(" alloc         0"); got != want {
		t.Errorf("SHOW DEVICE MU after ALLOCATE:\n%s\nwant\n%s", got, want)
	}

	if got := s.Run("ALLOCATE/GENERIC TU81 TAPE2"); got != "%DCL-I-ALLOC, _GOVAX$MUA1: allocated\n" {
		t.Errorf("ALLOCATE/GENERIC TU81 TAPE2:\n%s", got)
	}

	if got := s.Run("SHOW LOGICAL TAPE2"); got != `   "TAPE2" = "_GOVAX$MUA1:" (LNM$PROCESS_TABLE)`+"\n" {
		t.Errorf("SHOW LOGICAL TAPE2:\n%s", got)
	}

	s.Run("DEALLOCATE/ALL")

	if got, want := s.Run("SHOW DEVICE MU"), brief("               0"); got != want {
		t.Errorf("SHOW DEVICE MU after DEALLOCATE/ALL:\n%s\nwant\n%s", got, want)
	}
}

// TestParseTapeDrives: vax.tape.drives takes a number of drives from 0
// to 16.
func TestParseTapeDrives(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		text string
		want int
		ok   bool
	}{
		{"4", 4, true},
		{" 0 ", 0, true},
		{"16", 16, true},
		{"17", 0, false},
		{"-1", 0, false},
		{"%X4", 0, false},
		{"four", 0, false},
		{"", 0, false},
	} {
		got, ok := dclcmd.ParseTapeDrives(c.text)
		if got != c.want || ok != c.ok {
			t.Errorf("ParseTapeDrives(%q) = %d, %v; want %d, %v", c.text, got, ok, c.want, c.ok)
		}
	}
}

// TestParseTapeCapacity: vax.tape.capacity and CONTAINER ATTACH/CAPACITY
// take millions of bytes, 0 for none (rms.NoTapeCapacity).
func TestParseTapeCapacity(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		text string
		want int64
		ok   bool
	}{
		{"1", 1_000_000, true},
		{" 180 ", 180_000_000, true},
		{"0", rms.NoTapeCapacity, true},
		{"1000000", 1_000_000_000_000, true},
		{"1000001", 0, false},
		{"-1", 0, false},
		{"1.5", 0, false},
		{"", 0, false},
	} {
		if got, ok := dclcmd.ParseTapeCapacity(c.text); got != c.want || ok != c.ok {
			t.Errorf("ParseTapeCapacity(%q) = %d, %v; want %d, %v", c.text, got, ok, c.want, c.ok)
		}
	}
}
