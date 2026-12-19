package mountrtl_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// dismountCall is one $DISMOU a test program makes: a name for its
// output line, the device name (none: a descriptor address of 0), and
// the DMT$M_ flags, an expression in $DMTDEF's names.
type dismountCall struct {
	Name, Device, Flags string
}

// dismountProgram is a MACRO-32 program making calls, writing for each a
// line "NAME XXXXXXXX", the name and the condition value $DISMOU
// returned.
func dismountProgram(calls []dismountCall) []string {
	lines := []string{
		"	.TITLE	DMTT",
		"	$DMTDEF",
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

		dev := "0"
		if call.Device != "" {
			dev = fmt.Sprintf("D%d", i)
			lines = append(lines, fmt.Sprintf("%s:	.ASCID	/%s/", dev, call.Device))
		}

		flags := call.Flags
		if flags == "" {
			flags = "0"
		}

		table = append(table, fmt.Sprintf("	.ADDRESS	N%d", i), "	.LONG	"+dev, "	.LONG	"+flags)
	}

	lines = append(lines, "TABLE:")
	lines = append(lines, table...)
	lines = append(lines, "	.LONG	0, 0, 0",
		"	.PSECT	CODE,EXE,NOWRT",
		"	.ENTRY	START, ^M<R6,R7,R8,R9>",
		"	MOVAL	TABLE, R6",
		"10$:	MOVL	(R6)+, R7",
		"	BEQL	90$",
		"	MOVL	(R6)+, R8",
		"	PUSHL	(R6)+",
		"	PUSHL	R8",
		"	CALLS	#2, G^SYS$DISMOU",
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

// runDismounts builds calls into a program on s and runs it, returning
// each call's status by name and the output's other lines.
func runDismounts(t *testing.T, s *consoletest.System, program string, calls []dismountCall) (map[string]string, []string) {
	t.Helper()

	s.WriteText("[M193]"+program+".MAR", dismountProgram(calls)...)

	for _, cmd := range []string{"MACRO/NOLIST " + program, "LINK " + program} {
		if out := s.Run(cmd); strings.Contains(out, "%") {
			t.Fatalf("%s:\n%s", cmd, out)
		}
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

// TestDismountService: a program's $DISMOU in VMS 7.1's statuses
// (testdata/mnt193's H and I cases): the system services' for a device
// it can't dismount, and with a file open the DISMOUNT facility's,
// written by the service: USERFILES refused (%X10739030), and with
// DMT$M_OVR_CHECKS the volume marked for dismount (%X1073A003), which a
// new open is refused (RMS$_DNR), a directory still lists, and the
// file's close dismounts.
func TestDismountService(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	ramDisk(t, s)

	s.Quietly("MOUNT/NOLOG MDA3: RAMT", "CREATE MDA3:[000000]HELD.TXT", "OPEN/READ HELD MDA3:[000000]HELD.TXT")

	calls := []dismountCall{
		{Name: "NODEV", Device: ""},
		{Name: "NOSUCHDEV", Device: "DUA9:"},
		{Name: "NONLOCAL", Device: "DUA2::X"},
		{Name: "OPEN", Device: "MDA3:"},
		{Name: "MARKED", Device: "MDA3:", Flags: "DMT$M_OVR_CHECKS"},
	}

	statuses, other := runDismounts(t, s, "DMTT", calls)

	want := map[string]string{
		"NODEV":     "0000000C",
		"NOSUCHDEV": "00000908",
		"NONLOCAL":  "000008F0",
		"OPEN":      "10739030",
		"MARKED":    "1073A003",
	}

	for name, status := range want {
		if statuses[name] != status {
			t.Errorf("%s: %%X%s, want %%X%s", name, statuses[name], status)
		}
	}

	wantOther := []string{
		"%DISM-W-CANNOTDMT, MDA3: cannot be dismounted",
		"%DISM-W-USERFILES, 1 user file open on volume",
		"%DISM-I-USERFILES, 1 user file open on volume",
		"%DISM-I-MARKEDDMT, MDA3: has been marked for dismount",
	}
	if strings.Join(other, "\n") != strings.Join(wantOther, "\n") {
		t.Errorf("the program's other lines:\n%s\nwant:\n%s", strings.Join(other, "\n"), strings.Join(wantOther, "\n"))
	}

	// Marked: MNT and DMT, no mounts, its names gone, "Mounted
	// dismount"; a new open refused, a directory search still listing.
	for expr, want := range map[string]string{
		`F$GETDVI("MDA3:","MNT")`:      "TRUE",
		`F$GETDVI("MDA3:","DMT")`:      "TRUE",
		`F$GETDVI("MDA3:","MOUNTCNT")`: "0",
		`F$TRNLNM("DISK$RAMT")`:        "",
	} {
		if got := strings.TrimSpace(s.Run("WRITE SYS$OUTPUT " + expr)); got != want {
			t.Errorf("%s = %q, want %q", expr, got, want)
		}
	}

	if got := s.Run("SHOW DEVICE MDA3:"); !strings.Contains(got, "Mounted dismount") {
		t.Errorf("SHOW DEVICE MDA3:\n%s", got)
	}

	if got := s.Run("OPEN/READ OTHER MDA3:[000000]HELD.TXT"); !strings.Contains(got, "-RMS-E-DNR, device not ready, not mounted, or unavailable") {
		t.Errorf("an open of a marked volume's file: %q", got)
	}

	if got := s.Run("DIRECTORY MDA3:[000000]HELD.TXT"); !strings.Contains(got, "HELD.TXT;1") {
		t.Errorf("DIRECTORY of a marked volume:\n%s", got)
	}

	// While it is marked, every $MOUNT is DEVMOUNT and every $DISMOU
	// DEVNOTMOUNT, with no message written (testdata/mnt193b's K01).
	mounts, written := runMounts(t, s, "DMTM", []mountCall{
		{Name: "SYSTEM", Items: []mountItem{dev("MDA3:"), vol("RAMT"), flags("MNT$M_NOASSIST!MNT$M_SYSTEM!MNT$M_MESSAGE")}},
		{Name: "SHARE", Items: []mountItem{dev("MDA3:"), vol("RAMT"), flags("MNT$M_NOASSIST!MNT$M_SHARE")}},
		{Name: "PRIVATE", Items: []mountItem{dev("MDA3:"), vol("RAMT"), flags("MNT$M_NOASSIST")}},
	})

	for _, name := range []string{"SYSTEM", "SHARE", "PRIVATE"} {
		// MNT$M_MESSAGE shows the refusal, inhibited; the others don't.
		want := "0072006C"
		if name == "SYSTEM" {
			want = "1072006C"
		}

		if mounts[name] != want {
			t.Errorf("$MOUNT %s of a marked volume: %%X%s, want %%X%s", name, mounts[name], want)
		}
	}

	if strings.Join(written, "\n") != "%MOUNT-F-DEVMOUNT, device is already mounted" {
		t.Errorf("the $MOUNTs wrote:\n%s", strings.Join(written, "\n"))
	}

	again, written := runDismounts(t, s, "DMTA", []dismountCall{
		{Name: "PLAIN", Device: "MDA3:"},
		{Name: "CHECKS", Device: "MDA3:", Flags: "DMT$M_OVR_CHECKS"},
		{Name: "ABORT", Device: "MDA3:", Flags: "DMT$M_ABORT"},
	})

	for _, name := range []string{"PLAIN", "CHECKS", "ABORT"} {
		if again[name] != "0000007C" {
			t.Errorf("$DISMOU %s of a marked volume: %%X%s, want %%X0000007C", name, again[name])
		}
	}

	if len(written) != 0 {
		t.Errorf("the $DISMOUs of a marked volume wrote:\n%s", strings.Join(written, "\n"))
	}

	// The last close dismounts it.
	s.Quietly("CLOSE HELD")

	if got := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$GETDVI("MDA3:","MNT")`)); got != "FALSE" {
		t.Errorf("after the last close, MNT is %s\n%s", got, s.Run("SHOW DEVICE MDA3:"))
	}
}

// TestMarkedPrivateVolume: a private volume marked for dismount with its
// own job's file open (testdata/mnt193b's K02): its logical name and
// DISK$label go at once, the device stays allocated ("Mounted dismount
// alloc"), and the last close dismounts it and deallocates the device.
func TestMarkedPrivateVolume(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	ramDisk(t, s)

	mounts, _ := runMounts(t, s, "PRVM", []mountCall{
		{Name: "PRIVATE", Items: []mountItem{dev("MDA3:"), vol("RAMT"), {Code: "LOGNAM", Text: "WORK193", Length: -1}, flags("MNT$M_NOASSIST")}},
	})
	if mounts["PRIVATE"] != "00000001" {
		t.Fatalf("$MOUNT of MDA3: %%X%s", mounts["PRIVATE"])
	}

	s.Quietly("CREATE MDA3:[000000]HELD.TXT", "OPEN/READ HELD MDA3:[000000]HELD.TXT")

	statuses, _ := runDismounts(t, s, "PRVD", []dismountCall{{Name: "MARKED", Device: "MDA3:", Flags: "DMT$M_OVR_CHECKS"}})
	if statuses["MARKED"] != "1073A003" {
		t.Fatalf("$DISMOU OVR_CHECKS: %%X%s", statuses["MARKED"])
	}

	for expr, want := range map[string]string{
		`F$TRNLNM("WORK193")`:     "",
		`F$TRNLNM("DISK$RAMT")`:   "",
		`F$GETDVI("MDA3:","MNT")`: "TRUE",
		`F$GETDVI("MDA3:","DMT")`: "TRUE",
		`F$GETDVI("MDA3:","ALL")`: "TRUE",
	} {
		if got := strings.TrimSpace(s.Run("WRITE SYS$OUTPUT " + expr)); got != want {
			t.Errorf("marked: %s = %q, want %q", expr, got, want)
		}
	}

	if got := s.Run("SHOW DEVICE MDA3:"); !strings.Contains(got, "Mounted dismount") || !strings.Contains(got, "alloc") {
		t.Errorf("SHOW DEVICE MDA3: while marked:\n%s", got)
	}

	s.Quietly("CLOSE HELD")

	for expr, want := range map[string]string{
		`F$GETDVI("MDA3:","MNT")`: "FALSE",
		`F$GETDVI("MDA3:","DMT")`: "FALSE",
		`F$GETDVI("MDA3:","ALL")`: "FALSE",
	} {
		if got := strings.TrimSpace(s.Run("WRITE SYS$OUTPUT " + expr)); got != want {
			t.Errorf("after the close: %s = %q, want %q", expr, got, want)
		}
	}
}

// TestDismountInstalledImage: an image installed from a volume refuses
// the dismount that would end it, INSTIMAGE the last message and its
// status (%X10739028, testdata/mnt193's I cases); once it is removed the
// volume dismounts.
func TestDismountInstalledImage(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	ramDisk(t, s)

	s.Quietly("MOUNT/NOLOG MDA3: RAMT")
	s.WriteText("[M193]HELLO.MAR", "	.TITLE	HELLO", "	.ENTRY	START, ^M<>", "	MOVL	#1, R0", "	RET", "	.END	START")
	s.Quietly("MACRO/NOLIST HELLO", "LINK/EXECUTABLE=MDA3:[000000]HELLO HELLO", "INSTALL ADD MDA3:[000000]HELLO.EXE")

	got := s.Run("DISMOUNT MDA3:")
	want := "%DISM-W-CANNOTDMT, MDA3: cannot be dismounted\n%DISM-W-INSTIMAGE, 1 image installed on volume\n"

	if got != want {
		t.Errorf("DISMOUNT with an image installed:\n%s\nwant:\n%s", got, want)
	}

	if st := strings.TrimSpace(s.Run("SHOW SYMBOL $STATUS")); !strings.Contains(st, "%X10739028") {
		t.Errorf("$STATUS: %s", st)
	}

	s.Quietly("INSTALL REMOVE MDA3:[000000]HELLO.EXE")

	if got := s.Run("DISMOUNT MDA3:"); got != "" {
		t.Errorf("DISMOUNT after the image's REMOVE: %q", got)
	}
}
