package multitest_test

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// The security review of containers (docs/planning/PHASE-191 -
// containers and devices.md, subtask 18): who may put which container in
// which drive, at a remote terminal, held to the phase's audit ("The
// security audit: the lockdown holds"). Every user here logs in at a
// remote line, as an SSH or web user does; the console is the host
// user's.

// secAccounts are the users of the review: ALICE with no privilege,
// CAROL an operator (OPER), and DAVE with SYSPRV and no OPER, all in
// group 200, outside the system group.
func secAccounts(t *testing.T) []corevms.UserAccount {
	t.Helper()

	return []corevms.UserAccount{
		alice,
		operAccount(t),
		{Name: "DAVE", UIC: 0o200<<16 | 0o4, Privileges: privilegeMask(t, "SYSPRV")},
	}
}

// secDir makes a host directory with two containers, ONE.DSK labeled ONE
// and TWO.DSK labeled TWO, and returns its name, short so that no command
// wraps at the terminal's 80 columns.
func secDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "c191")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	for name, label := range map[string]string{"one.dsk": "ONE", "two.dsk": "TWO"} {
		if err := damage.BuildSample(filepath.Join(dir, name), label); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

// secLogin logs user in at a remote line, with the privileges named
// enabled.
func secLogin(t *testing.T, s *multitest.System, user string, privileges ...string) *multitest.Line {
	t.Helper()

	l, err := s.Login(user)
	if err != nil {
		t.Fatal(err)
	}

	if len(privileges) > 0 {
		l.Type("SET PROCESS/PRIVILEGES=(" + strings.Join(privileges, ",") + ")")
	}

	return l
}

// secRun runs the system until every line is idle.
func secRun(t *testing.T, s *multitest.System, lines ...*multitest.Line) {
	t.Helper()

	if err := s.Run(); err != nil {
		var all []string
		for _, l := range lines {
			all = append(all, l.Transcript())
		}

		t.Fatalf("%v\n%s", err, strings.Join(all, "\n----\n"))
	}
}

// attachedTo is the host path of the container in drive, "" for none.
func attachedTo(s *multitest.System, drive string) string {
	a, ok := s.C.RTL.Mounts.AttachmentOf(drive)
	if !ok {
		return ""
	}

	return a.Path
}

// sysman is the command that runs SYSMAN's CONTAINER ATTACH of name to
// drive; a host path is quoted.
func sysman(drive, name string) string {
	if strings.Contains(name, "/") {
		name = `"` + name + `"`
	}

	return "MCR SYSMAN CONTAINER ATTACH " + drive + " " + name
}

// TestContainerSecurity191Locked: with vax.multiuser.host false, the
// default, and no containers.json, no remote process may attach a host
// path, whatever its privileges: SYSTEM with every privilege, CAROL with
// OPER, by SYSMAN or MOUNT/CONTAINER, nor a batch job SYSTEM submits.
// The console's SYSTEM, the host user, may.
func TestContainerSecurity191Locked(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: secAccounts(t)})
	dir := secDir(t)
	one := filepath.Join(dir, "one.dsk")

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	for _, cmd := range []string{"START/QUEUE/MANAGER", "INITIALIZE/QUEUE/BATCH/START SEC191_Q"} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	// The job's log, verified by default, holds only what the job writes.
	s.WriteFile("DUA1:[ALICE]ATT.COM",
		"$ ! 'F$VERIFY(0)'",
		"$ SET NOON",
		"$ "+sysman("DUA4", one),
		"$ SHOW SYMBOL $STATUS",
		"$ DEFINE/SYSTEM/NOLOG ATT191 DONE")
	s.WriteFile("DUA1:[ALICE]WAITFOR.COM",
		"$ LOOP:",
		`$ IF F$TRNLNM(P1) .NES. "" THEN EXIT`,
		"$ WAIT 0:00:00.20",
		"$ GOTO LOOP")

	sys := secLogin(t, s, "SYSTEM", "ALL")
	carol := secLogin(t, s, "CAROL", "OPER")

	sysCommands := []string{
		sysman("DUA2", one),
		`MOUNT/NOASSIST/CONTAINER="` + one + `" DUA2: ONE`,
	}
	sys.Type(sysCommands...)
	sys.Type("SUBMIT/NOPRINTER/LOG_FILE=DUA1:[ALICE]ATT.LOG/QUEUE=SEC191_Q DUA1:[ALICE]ATT.COM",
		"@DUA1:[ALICE]WAITFOR ATT191",
		"TYPE DUA1:[ALICE]ATT.LOG")
	carol.Type(sysman("DUA3", one), `MOUNT/NOASSIST/CONTAINER="`+one+`" DUA3: ONE`)

	secRun(t, s, sys, carol)

	for _, cmd := range sysCommands {
		if out, ok := refusedAfter(sys.Transcript(), cmd); !ok {
			t.Errorf("SYSTEM's %s: not refused:\n%s", cmd, out)
		}
	}

	if out := after(sys.Transcript(), "TYPE DUA1:[ALICE]ATT.LOG"); !strings.Contains(out, "-SYSTEM-F-NOPRIV") {
		t.Errorf("the batch job's attach: %q", out)
	}

	if out := after(carol.Transcript(), sysman("DUA3", one)); !strings.Contains(out, "-SYSTEM-F-NOPRIV") {
		t.Errorf("CAROL's attach: %q", out)
	}

	if out := after(carol.Transcript(), `MOUNT/NOASSIST/CONTAINER="`+one+`" DUA3: ONE`); !strings.Contains(out, "%MOUNT-F-NOPRIV") {
		t.Errorf("CAROL's mount: %q", out)
	}

	for _, drive := range []string{"DUA2", "DUA3", "DUA4"} {
		if got := attachedTo(s, drive); got != "" {
			t.Errorf("%s holds %s after a remote attach", drive, got)
		}
	}

	// The host user's console attaches the path.
	if out := s.Dispatch(sysman("DUA2", one)); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
		t.Errorf("the console's attach: %s", out)
	}

	if got := attachedTo(s, "DUA2"); got != one {
		t.Errorf("DUA2 holds %q after the console's attach, want %s", got, one)
	}
}

// after is the output of command's last use in a transcript, up to the
// next prompt.
func after(transcript, command string) string {
	at := strings.LastIndex(transcript, "$ "+command+"\n")
	if at < 0 {
		return "(no " + command + ")"
	}

	rest := transcript[at+len(command)+3:]
	if strings.HasPrefix(rest, "$ ") {
		return ""
	}

	out, _, _ := strings.Cut(rest, "\n$ ")

	return out
}

// TestContainerSecurity191Open: with vax.multiuser.host true and no
// list, a host path needs OPER and SYSPRV both: SYSTEM attaches; CAROL
// (OPER) is refused the host, DAVE (SYSPRV) is refused for want of OPER,
// and ALICE, with neither, too. A MOUNT/CONTAINER asks the drive's
// protection after OPER and the host, before the container is put in:
// DAVE and CAROL, outside the system group, are refused without leaving
// a container in the drive. The operator log records each host file
// reached, a mount's too.
func TestContainerSecurity191Open(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: secAccounts(t),
		Settings: map[string]string{corevms.MultiuserHostSetting: "true"}})
	dir := secDir(t)
	one, two := filepath.Join(dir, "one.dsk"), filepath.Join(dir, "two.dsk")

	// The operator log, on the scratch volume (the harness's system
	// volume isn't mounted), records each host file reached.
	if out := s.Dispatch("DEFINE/SYSTEM/EXECUTIVE_MODE SYS$MANAGER DUA1:[000000]"); out != "" {
		t.Fatal(out)
	}

	sys := secLogin(t, s, "SYSTEM", "ALL")
	carol := secLogin(t, s, "CAROL", "OPER")
	dave := secLogin(t, s, "DAVE", "SYSPRV")
	a := secLogin(t, s, "ALICE")

	sys.Type(sysman("DUA2", one), `MOUNT/NOASSIST/NOLOG/CONTAINER="`+two+`" DUA4: TWO`, "DISMOUNT DUA4:")
	carol.Type(sysman("DUA3", two))
	dave.Type(sysman("DUA3", two), `MOUNT/NOASSIST/CONTAINER="`+two+`" DUA3: TWO`)
	a.Type(sysman("DUA3", two))

	secRun(t, s, sys, carol, dave, a)

	if got := attachedTo(s, "DUA2"); got != one {
		t.Errorf("SYSTEM's attach: DUA2 holds %q\n%s", got, sys.Transcript())
	}

	for _, c := range []struct {
		who  *multitest.Line
		cmd  string
		want string
	}{
		{carol, sysman("DUA3", two), "-SYSTEM-F-NOPRIV"},
		{dave, sysman("DUA3", two), "%SYSMAN-F-NOOPER"},
		{dave, `MOUNT/NOASSIST/CONTAINER="` + two + `" DUA3: TWO`, "%MOUNT-F-NOOPER"},
		{a, sysman("DUA3", two), "%SYSMAN-F-NOOPER"},
	} {
		if out := after(c.who.Transcript(), c.cmd); !strings.Contains(out, c.want) {
			t.Errorf("%s: no %s: %q", c.cmd, c.want, out)
		}
	}

	if got := attachedTo(s, "DUA3"); got != "" {
		t.Errorf("DUA3 holds %s", got)
	}

	// The operator log names the user, the drive, and the host file of
	// each: SYSMAN's attach, and the mount's, which the operators'
	// terminals don't hear of.
	log := s.Dispatch("TYPE SYS$MANAGER:OPERATOR.LOG")
	for _, want := range []string{
		`Container "one.dsk" attached to _GOVAX$DUA2:` + "\nHost file " + one + "\n",
		`Container "two.dsk" attached to _GOVAX$DUA4: for a mount` + "\nHost file " + two + "\n",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("the operator log has no %q:\n%s", want, log)
		}
	}

	if strings.Contains(sys.Transcript(), "for a mount") {
		t.Errorf("a mount's attach was broadcast:\n%s", sys.Transcript())
	}
}

// TestContainerSecurity191List: with containers.json, a name chooses a
// listed file and nothing else, at a remote terminal with the host
// locked: CAROL (OPER) attaches a listed name, and is refused a path and
// a name the list hasn't; ALICE, without OPER, is refused a listed name.
// CAROL's MOUNT/CONTAINER of a listed name needs the drive's protection
// too, and leaves the drive empty when it is refused. One file listed
// under two names is one container. A FIFO and a device node are
// refused, listed or not, without govax waiting on the FIFO. A file
// swapped on the host after the attach isn't the one mounted.
func TestContainerSecurity191List(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: secAccounts(t)})
	dir := secDir(t)
	s.C.HostRoot = dir

	if err := syscall.Mkfifo(filepath.Join(dir, "fifo.dsk"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.Link(filepath.Join(dir, "one.dsk"), filepath.Join(dir, "alias.dsk")); err != nil {
		t.Fatal(err)
	}

	writeList(t, dir, `{"Data": "one.dsk", "Alias": "alias.dsk", "Other": "two.dsk",`+
		` "Pipe": "fifo.dsk", "Null": "/dev/null"}`)

	carol := secLogin(t, s, "CAROL", "OPER")
	a := secLogin(t, s, "ALICE")

	carolCommands := [][2]string{
		{sysman("DUA2", "DATA"), ""},
		{sysman("DUA3", filepath.Join(dir, "two.dsk")), "-SYSMAN-E-NOTLISTED"},
		{sysman("DUA3", "MISSING"), "-SYSMAN-E-NOTLISTED"},
		{sysman("DUA3", "ALIAS"), "-SYSMAN-E-INUSE"},
		{sysman("DUA3", "PIPE"), "-SYSMAN-E-NOTREGULAR"},
		{sysman("DUA3", "NULL"), "-SYSMAN-E-NOTREGULAR"},
		{"MOUNT/NOASSIST/CONTAINER=OTHER DUA3: TWO", "%MOUNT-F-NOPRIV"},
	}

	for _, c := range carolCommands {
		carol.Type(c[0])
	}

	carol.Type("MCR SYSMAN CONTAINER SHOW/FULL DUA2")
	a.Type(sysman("DUA3", "OTHER"))

	secRun(t, s, carol, a)

	// CONTAINER SHOW names a listed container by its name, and shows no
	// host path to a process the host gate refuses (S1-10).
	if out := after(carol.Transcript(), "MCR SYSMAN CONTAINER SHOW/FULL DUA2"); !strings.Contains(out, "Container: Data") || strings.Contains(out, dir) {
		t.Errorf("CONTAINER SHOW/FULL: %q", out)
	}

	for _, c := range carolCommands {
		out := after(carol.Transcript(), c[0])

		switch {
		case c[1] == "" && (strings.Contains(out, "-E-") || strings.Contains(out, "-F-")):
			t.Errorf("CAROL's %s: %q", c[0], out)
		case c[1] != "" && !strings.Contains(out, c[1]):
			t.Errorf("CAROL's %s: no %s: %q", c[0], c[1], out)
		}
	}

	if out := after(a.Transcript(), sysman("DUA3", "OTHER")); !strings.Contains(out, "%SYSMAN-F-NOOPER") {
		t.Errorf("ALICE's attach: %q", out)
	}

	if got := attachedTo(s, "DUA2"); got != filepath.Join(dir, "one.dsk") {
		t.Errorf("DUA2 holds %q", got)
	}

	if got := attachedTo(s, "DUA3"); got != "" {
		t.Errorf("DUA3 holds %s", got)
	}

	// The file swapped on the host after the attach: DATA's path now
	// names TWO's volume, but DUA2 holds the file that was opened.
	if err := os.Rename(filepath.Join(dir, "two.dsk"), filepath.Join(dir, "one.dsk")); err != nil {
		t.Fatal(err)
	}

	openDrives(t, s, "DUA2")
	carol.Type("MOUNT/NOASSIST DUA2: ONE", "DISMOUNT/NOUNLOAD DUA2:")
	secRun(t, s, carol)

	if out := after(carol.Transcript(), "MOUNT/NOASSIST DUA2: ONE"); !strings.Contains(out, "%MOUNT-I-MOUNTED, ONE mounted on") {
		t.Errorf("the mount after the swap: %q", out)
	}
}

// writeList writes containers.json in root, readable by the owner alone.
func writeList(t *testing.T, root, text string) {
	t.Helper()

	if err := os.WriteFile(filepath.Join(root, "containers.json"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestContainerSecurity191BadList: a list that can't be used refuses
// every name and never falls back to paths, and the operators are told
// why (CAROL, an operator for DISKS): one that isn't JSON, one that names a container twice, and one
// that another host account may write.
func TestContainerSecurity191BadList(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: secAccounts(t),
		Settings: map[string]string{corevms.MultiuserHostSetting: "true"}})
	dir := secDir(t)
	s.C.HostRoot = dir
	one := filepath.Join(dir, "one.dsk")

	sys := secLogin(t, s, "SYSTEM", "ALL")
	carol := secLogin(t, s, "CAROL", "OPER")
	carol.Type("REPLY/ENABLE=DISKS")

	for _, c := range []struct {
		name, text string
		mode       os.FileMode
	}{
		{"not JSON", `{"Data": "one.dsk"`, 0o600},
		{"a name twice", `{"Data": "one.dsk", "DATA": "two.dsk"}`, 0o600},
		{"writable by others", `{"Data": "one.dsk"}`, 0o666},
	} {
		list := filepath.Join(dir, "containers.json")
		if err := os.WriteFile(list, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}

		if err := os.Chmod(list, c.mode); err != nil {
			t.Fatal(err)
		}

		sys.Type(sysman("DUA2", "DATA"), sysman("DUA2", one))
		secRun(t, s, sys, carol)

		got := sys.Transcript()
		for _, cmd := range []string{sysman("DUA2", "DATA"), sysman("DUA2", one)} {
			if out := after(got, cmd); !strings.Contains(out, "-SYSMAN-E-BADLIST") {
				t.Errorf("%s, %s: %q", c.name, cmd, out)
			}
		}

		if got := attachedTo(s, "DUA2"); got != "" {
			t.Errorf("%s: DUA2 holds %s", c.name, got)
		}
	}

	// CAROL, an operator for DISKS, heard why.
	if !strings.Contains(carol.Transcript(), "The container list containers.json can't be used") {
		t.Errorf("the operator wasn't told:\n%s", carol.Transcript())
	}
}
