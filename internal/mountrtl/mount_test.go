package mountrtl_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/rms"
)

// atoi is text's number, which the test fails without.
func atoi(t *testing.T, text string) int {
	t.Helper()

	n, err := strconv.Atoi(text)
	if err != nil {
		t.Fatalf("%q is not a number", text)
	}

	return n
}

// mountItem is one entry of a test program's $MOUNT item list: its code
// (a $MNTDEF name, or a number), and its buffer, Text's characters, or
// Long's or Word's value (an expression in $MNTDEF's names). Length, when
// not -1, is the entry's length instead of its buffer's.
type mountItem struct {
	Code   string
	Text   string
	Long   string
	Word   string
	Length int
}

// mountCall is one $MOUNT the program makes: a name for its output line,
// and the items of its list. NoList calls $MOUNT with an item list
// address of 0.
type mountCall struct {
	Name   string
	Items  []mountItem
	NoList bool
}

// dev, vol, and flags are the usual items.
func dev(name string) mountItem   { return mountItem{Code: "DEVNAM", Text: name, Length: -1} }
func vol(label string) mountItem  { return mountItem{Code: "VOLNAM", Text: label, Length: -1} }
func flags(expr string) mountItem { return mountItem{Code: "FLAGS", Long: expr, Length: -1} }

// mountProgram is a MACRO-32 program making calls, writing for each a
// line "NAME XXXXXXXX", the name and the condition value $MOUNT returned.
func mountProgram(calls []mountCall) []string {
	lines := []string{
		"	.TITLE	MNTT",
		"	$MNTDEF",
		"	.PSECT	DATA,NOEXE,WRT,LONG",
		"FAOCTL:	.ASCID	/!AS !XL/",
		"OUTBUF:	.BLKB	80",
		"OUTDSC:	.WORD	80",
		"	.BYTE	14,1",
		"	.ADDRESS	OUTBUF",
		"OUTLEN:	.WORD	0",
	}

	var table []string

	for i, call := range calls {
		lines = append(lines, fmt.Sprintf("N%d:	.ASCID	/%s/", i, call.Name))

		list := "0"
		if !call.NoList {
			list = fmt.Sprintf("L%d", i)
			lines = append(lines, list+":")

			var buffers []string

			for j, it := range call.Items {
				code := it.Code
				if code[0] < '0' || code[0] > '9' {
					code = "MNT$_" + code
				}

				buffer := fmt.Sprintf("B%d_%d", i, j)

				size, data := len(it.Text), "	.ASCII	/"+it.Text+"/"

				switch {
				case it.Long != "":
					size, data = 4, "	.LONG	"+it.Long
				case it.Word != "":
					size, data = 2, "	.WORD	"+it.Word
				}

				if it.Length >= 0 {
					size = it.Length
				}

				lines = append(lines, fmt.Sprintf("	.WORD	%d, %s", size, code), "	.ADDRESS	"+buffer, "	.LONG	0")
				buffers = append(buffers, buffer+":", data)
			}

			lines = append(lines, "	.LONG	0")
			lines = append(lines, buffers...)
		}

		table = append(table, fmt.Sprintf("	.ADDRESS	N%d", i), "	.LONG	"+list)
	}

	lines = append(lines, "TABLE:")
	lines = append(lines, table...)
	lines = append(lines, "	.LONG	0, 0",
		"	.PSECT	CODE,EXE,NOWRT",
		"	.ENTRY	START, ^M<R6,R7,R8,R9>",
		"	MOVAL	TABLE, R6",
		"10$:	MOVL	(R6)+, R7",
		"	BEQL	90$",
		"	MOVL	(R6)+, R8",
		"	PUSHL	R8",
		"	CALLS	#1, G^SYS$MOUNT",
		"	MOVL	R0, R9",
		"	MOVW	#80, OUTDSC",
		"	$FAO_S	CTRSTR=FAOCTL, OUTLEN=OUTLEN, OUTBUF=OUTDSC, P1=R7, P2=R9",
		"	MOVW	OUTLEN, OUTDSC",
		"	PUSHAQ	OUTDSC",
		"	CALLS	#1, G^LIB$PUT_OUTPUT",
		"	BRB	10$",
		"90$:	MOVL	#1, R0",
		"	RET",
		"	.END	START")

	return lines
}

// runMounts builds calls into a program on s and runs it, returning each
// call's status by name, and the output's other lines.
func runMounts(t *testing.T, s *consoletest.System, program string, calls []mountCall) (map[string]string, []string) {
	t.Helper()

	s.WriteText("[M193]"+program+".MAR", mountProgram(calls)...)

	if out := s.Run("MACRO/NOLIST " + program); strings.Contains(out, "%") {
		t.Fatalf("MACRO %s:\n%s", program, out)
	}

	if out := s.Run("LINK " + program); strings.Contains(out, "%") {
		t.Fatalf("LINK %s:\n%s", program, out)
	}

	statuses := map[string]string{}

	var other []string

	line := regexp.MustCompile(`^([A-Z0-9_]+) ([0-9A-F]{8})$`)

	for _, text := range strings.Split(s.Run("RUN "+program), "\n") {
		if m := line.FindStringSubmatch(strings.TrimSpace(text)); m != nil {
			statuses[m[1]] = m[2]
		} else if text != "" {
			other = append(other, text)
		}
	}

	return statuses, other
}

// ramDisk makes the RAM disk MDA3: with a volume labeled RAMT on it,
// not mounted, and [M193] on the system volume the default directory.
func ramDisk(t *testing.T, s *consoletest.System) {
	t.Helper()

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[M193]", "SET DEFAULT SYS$SYSDEVICE:[M193]")

	if got := s.Run("DEFINE/DEVICE MDA3 /MAXBLOCK=2000"); !strings.Contains(got, "RAMDISK") {
		t.Fatalf("DEFINE/DEVICE MDA3: %s", got)
	}

	s.Quietly("MOUNT/NOLOG MDA3: RAMT", "DISMOUNT MDA3:")
}

// TestMountService: a program's $MOUNT, from the item list to the
// volume mounted, in VMS 7.1's statuses (testdata/mnt193's C, D, and E
// cases), on a RAM disk; with MNT$M_MESSAGE the service writes its
// messages and inhibits the status, without it nothing.
func TestMountService(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	ramDisk(t, s)

	none := flags("MNT$M_NOASSIST")
	message := flags("MNT$M_NOASSIST!MNT$M_MESSAGE")

	calls := []mountCall{
		{Name: "NOLIST", NoList: true},
		{Name: "NODEV", Items: []mountItem{vol("RAMT"), none}},
		{Name: "NOVOL", Items: []mountItem{dev("DUA7:"), none}},
		{Name: "ZEROLEN", Items: []mountItem{{Code: "DEVNAM", Text: "MDA3:", Length: 0}, vol("RAMT")}},
		{Name: "UNKNOWN", Items: []mountItem{dev("MDA3:"), vol("RAMT"), {Code: "99", Long: "0", Length: -1}}},
		{Name: "CONFQUAL", Items: []mountItem{dev("MDA3:"), flags("MNT$M_OVR_IDENT!MNT$M_SHARE")}},
		{Name: "DEVCOUNT", Items: []mountItem{dev("MDA3:"), dev("MDA1:"), vol("RAMT")}},
		{Name: "ILLQUAL", Items: []mountItem{dev("MDA3:"), vol("RAMT"), {Code: "DENSITY", Long: "1600", Length: -1}}},
		{Name: "FOREIGN", Items: []mountItem{dev("MDA3:"), vol("RAMT"), flags("MNT$M_FOREIGN")}},
		{Name: "NOSUCHDEV", Items: []mountItem{dev("DUA9:"), vol("RAMT"), none}},
		{Name: "WRONGLABEL", Items: []mountItem{dev("MDA3:"), vol("OTHER"), none}},
		{Name: "LOWERCASE", Items: []mountItem{dev("MDA3:"), vol("ramt"), none}},
		{Name: "MSGFAIL", Items: []mountItem{dev("DUA9:"), vol("RAMT"), message}},
		{Name: "MOUNTED", Items: []mountItem{dev("MDA3:"), vol("RAMT"), message,
			{Code: "OWNER", Long: "^X00800081", Length: -1}, {Code: "VPROT", Word: "^XFA00", Length: -1},
			{Code: "LOGNAM", Text: "RAMVOL", Length: -1}}},
		{Name: "AGAIN", Items: []mountItem{dev("MDA3:"), vol("RAMT"), none}},
	}

	volumes := func() string {
		return strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$GETJPI("","VOLUMES")`))
	}

	before := volumes()
	statuses, other := runMounts(t, s, "MNTT", calls)

	// The one mount the program made counts in the process's VOLUMES, as
	// a command's does (testdata/mnt193's J01).
	if after := volumes(); after != fmt.Sprint(atoi(t, before)+1) {
		t.Errorf("VOLUMES went from %s to %s, want one more", before, after)
	}

	want := map[string]string{
		"NOLIST":     "0072000C",
		"NODEV":      "00720014",
		"NOVOL":      "00720014",
		"ZEROLEN":    "00720014",
		"UNKNOWN":    "00720014",
		"CONFQUAL":   "0072802C",
		"DEVCOUNT":   "0072818C",
		"ILLQUAL":    "0072812C",
		"FOREIGN":    "00728034",
		"NOSUCHDEV":  "0072090C",
		"WRONGLABEL": "0072010C",
		"LOWERCASE":  "0072010C",
		"MSGFAIL":    "1072090C",
		"MOUNTED":    "00000001",
		"AGAIN":      "0072006C",
	}

	for name, status := range want {
		if statuses[name] != status {
			t.Errorf("%s: %%X%s, want %%X%s", name, statuses[name], status)
		}
	}

	// What MNT$M_MESSAGE wrote: the failure's message, and MOUNTED; the
	// calls without it, nothing.
	wantOther := []string{
		"%MOUNT-F-NOSUCHDEV, no such device available",
		"%MOUNT-I-MOUNTED, RAMT mounted on _GOVAX$MDA3:",
	}
	if strings.Join(other, "\n") != strings.Join(wantOther, "\n") {
		t.Errorf("the program's other lines:\n%s\nwant:\n%s", strings.Join(other, "\n"), strings.Join(wantOther, "\n"))
	}

	// MNT$_OWNER and MNT$_VPROT are the volume's for this mount, shown
	// as VMS 7.1 showed them (testdata/mnt193's D cases), and
	// MNT$_LOGNAM names it.
	full := s.Run("SHOW DEVICE/FULL MDA3:")
	for _, want := range []string{"[200,201]", "S:RWCD,O:RWCD,G:RC,W"} {
		if !strings.Contains(full, want) {
			t.Errorf("SHOW DEVICE/FULL MDA3: has no %q:\n%s", want, full)
		}
	}

	if got := s.Run("WRITE SYS$OUTPUT F$TRNLNM(\"RAMVOL\")"); !strings.Contains(got, "MDA3:") {
		t.Errorf("RAMVOL is %q", got)
	}

	// The next mount reads the volume's own owner again.
	s.Quietly("DISMOUNT MDA3:", "MOUNT/NOLOG MDA3: RAMT")

	if full := s.Run("SHOW DEVICE/FULL MDA3:"); strings.Contains(full, "[200,201]") {
		t.Errorf("the next mount kept MNT$_OWNER's owner:\n%s", full)
	}
}

// TestMountServicePrivileges: a $MOUNT's privileges in VMS 7.1's order
// and statuses (testdata/mnt193's D cases): SYSNAM for MNT$M_SYSTEM even
// of a drive that doesn't exist, OPER for MNT$_PROCESSOR (NOOPER) before
// the device, and OPER for the OPER items (NOPRIV) after it.
func TestMountServicePrivileges(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	ramDisk(t, s)

	none := flags("MNT$M_NOASSIST")

	calls := []mountCall{
		{Name: "SYSTEM", Items: []mountItem{dev("DUA9:"), vol("RAMT"), flags("MNT$M_NOASSIST!MNT$M_SYSTEM")}},
		{Name: "GROUP", Items: []mountItem{dev("DUA9:"), vol("RAMT"), flags("MNT$M_NOASSIST!MNT$M_GROUP")}},
		{Name: "PROCESSOR", Items: []mountItem{dev("DUA9:"), vol("RAMT"), none, {Code: "PROCESSOR", Text: "UNIQUE", Length: -1}}},
		{Name: "WINDOW", Items: []mountItem{dev("MDA3:"), vol("RAMT"), none, {Code: "WINDOW", Long: "7", Length: -1}}},
		{Name: "WINDOWNODEV", Items: []mountItem{dev("DUA9:"), vol("RAMT"), none, {Code: "WINDOW", Long: "7", Length: -1}}},
	}

	s.Quietly("SET PROCESS/PRIVILEGE=(NOSYSNAM,NOGRPNAM,NOOPER,NOBYPASS,NOSYSPRV)")
	statuses, _ := runMounts(t, s, "MNTP", calls)
	s.Quietly("SET PROCESS/PRIVILEGE=ALL")

	want := map[string]string{
		"SYSTEM":      "00722814",
		"GROUP":       "0072281C",
		"PROCESSOR":   "00722894",
		"WINDOW":      "00720024",
		"WINDOWNODEV": "0072090C",
	}

	for name, status := range want {
		if statuses[name] != status {
			t.Errorf("%s: %%X%s, want %%X%s", name, statuses[name], status)
		}
	}
}

// TestMountServiceForeignTape: $MOUNT of a tape drive (docs/planning/
// PHASE-198 - magtape driver.md, subtask 7). Without MNT$M_FOREIGN a
// blank reel is NOTLABELMT; a foreign mount takes MNT$_BLOCKSIZE and
// MNT$_DENSITY, which set the drive's buffer size and density, and
// refuses MNT$_UCS, a CD-ROM's (ILLOPT); a second mount is DEVMOUNT.
func TestMountServiceForeignTape(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[M193]", "SET DEFAULT SYS$SYSDEVICE:[M193]")

	path := filepath.Join(t.TempDir(), "reel.tap")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Console.RTL.Mounts.Attach("MUA0", rms.AttachOptions{Name: path, Path: path, Tape: true,
		Kind: rms.AttachStanding}); err != nil {
		t.Fatal(err)
	}

	foreign := flags("MNT$M_NOASSIST!MNT$M_FOREIGN")

	calls := []mountCall{
		{Name: "LABELED", Items: []mountItem{dev("MUA0:"), vol("FIRST1"), flags("MNT$M_NOASSIST")}},
		{Name: "UCS", Items: []mountItem{dev("MUA0:"), foreign, {Code: "UCS", Long: "80", Length: -1}}},
		{Name: "FOREIGN", Items: []mountItem{dev("MUA0:"), foreign,
			{Code: "BLOCKSIZE", Long: "1024", Length: -1}, {Code: "DENSITY", Long: "1600", Length: -1}}},
		{Name: "AGAIN", Items: []mountItem{dev("MUA0:"), foreign}},
	}

	statuses, other := runMounts(t, s, "MNTF", calls)

	want := map[string]string{
		"LABELED":   "007201DC",
		"UCS":       "00728034",
		"FOREIGN":   "00000001",
		"AGAIN":     "0072006C",
	}

	for name, status := range want {
		if statuses[name] != status {
			t.Errorf("%s: %%X%s, want %%X%s", name, statuses[name], status)
		}
	}

	if len(other) != 0 {
		t.Errorf("the program wrote, with no MNT$M_MESSAGE:\n%s", strings.Join(other, "\n"))
	}

	// DEVDEPEND is %X8105C0, the density 6250 whatever MNT$_DENSITY
	// asked, as VMS 7.1's (testdata/drv198's G02).
	for item, want := range map[string]string{"DEVBUFSIZ": "1024", "DEVDEPEND": "8455616", "MNT": "TRUE", "FOR": "TRUE"} {
		if got := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$GETDVI("MUA0:","` + item + `")`)); got != want {
			t.Errorf("F$GETDVI(MUA0:, %s) = %s, want %s", item, got, want)
		}
	}
}

// TestMountServiceLabeledTape: $MOUNT of a labeled tape (docs/planning/
// PHASE-199 - ANSI tape volumes.md, subtask 3): a label is needed unless
// MNT$M_OVR_IDENT; a wrong one is INCVOLLABEL; MNT$_BLOCKSIZE under 18
// is ILLANSIBS; and the volume mounts with MNT$_BLOCKSIZE and
// MNT$_RECORDSIZ, which set the drive's buffer and record sizes, and
// MNT$M_NOHDR3, which the mount keeps.
func TestMountServiceLabeledTape(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[M193]", "SET DEFAULT SYS$SYSDEVICE:[M193]")

	path := filepath.Join(t.TempDir(), "reel.tap")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Console.RTL.Mounts.Attach("MUA0", rms.AttachOptions{Name: path, Path: path, Tape: true,
		Kind: rms.AttachStanding}); err != nil {
		t.Fatal(err)
	}

	if got := s.Run("INITIALIZE MUA0: TAPE1"); got != "" {
		t.Fatalf("INITIALIZE MUA0: TAPE1\n%s", got)
	}

	labeled := flags("MNT$M_NOASSIST!MNT$M_NOHDR3")

	calls := []mountCall{
		{Name: "NOLABEL", Items: []mountItem{dev("MUA0:"), labeled}},
		{Name: "WRONG", Items: []mountItem{dev("MUA0:"), vol("TAPE2"), labeled}},
		{Name: "SMALL", Items: []mountItem{dev("MUA0:"), vol("TAPE1"), labeled, {Code: "BLOCKSIZE", Long: "10", Length: -1}}},
		{Name: "LABELED", Items: []mountItem{dev("MUA0:"), vol("TAPE1"), labeled,
			{Code: "BLOCKSIZE", Long: "4096", Length: -1}, {Code: "RECORDSIZ", Long: "512", Length: -1}}},
	}

	statuses, other := runMounts(t, s, "MNTL", calls)

	want := map[string]string{
		"NOLABEL": "00720014",
		"WRONG":   "0072010C",
		"SMALL":   "007280DC",
		"LABELED": "00000001",
	}

	for name, status := range want {
		if statuses[name] != status {
			t.Errorf("%s: %%X%s, want %%X%s", name, statuses[name], status)
		}
	}

	if len(other) != 0 {
		t.Errorf("the program wrote, with no MNT$M_MESSAGE:\n%s", strings.Join(other, "\n"))
	}

	for item, want := range map[string]string{"DEVBUFSIZ": "4096", "RECSIZ": "512", "MNT": "TRUE", "FOR": "FALSE", "VOLNAM": "TAPE1"} {
		if got := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$GETDVI("MUA0:","` + item + `")`)); got != want {
			t.Errorf("F$GETDVI(MUA0:, %s) = %s, want %s", item, got, want)
		}
	}

	if m, mounted := s.Console.RTL.Mounts.TapeMounted("MUA0"); !mounted || !m.NoHDR3 || m.BlockSize != 4096 || m.RecordSize != 512 {
		t.Errorf("the mount: %+v, %v", m, mounted)
	}
}
