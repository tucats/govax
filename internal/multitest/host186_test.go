package multitest_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// The host lockdown (docs/planning/PHASE-186 - host lockdown.md): with
// vax.multiuser.host false, the default, a remote job's processes may not
// use the host at all, whatever their privileges.

// host186Secret is the text of the host file the tests try to reach.
const host186Secret = "HOST SECRET 186"

// host186Dir makes a host directory holding notes.txt (host186Secret),
// and returns its name.
func host186Dir(t *testing.T) string {
	t.Helper()

	// A short name, so that no command wraps at the terminal's 80
	// columns (t.TempDir's are long on macOS).
	dir, err := os.MkdirTemp("/tmp", "h186")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte(host186Secret+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	return dir
}

// host186Commands are the commands that reach the host by every path a
// remote user has, for a host directory dir: a host name in a utility's
// parameter, a name with /HOST, RUN of a host image by a host path and by
// /HOST, a container file, and a subprocess's command. (SET DEFAULT to a
// host directory is refused to everyone, GOVAX-E-HOSTDEF, so it isn't a
// path.)
func host186Commands(dir string) []string {
	notes := `"` + filepath.Join(dir, "notes.txt") + `"`

	return []string{
		"COPY " + notes + " DUA1:[ALICE]COPIED.TXT",
		"DIRECTORY " + notes,
		"TYPE " + notes,
		`RUN "` + filepath.Join(dir, "prog.exe") + `"`,
		"RUN PROG.EXE/HOST",
		"TYPE/HOST NOTES.TXT",
		`MOUNT/NOASSIST DUA2: /CONTAINER="` + filepath.Join(dir, "vol.dsk") + `"`,
		`INITIALIZE/CONTAINER "` + filepath.Join(dir, "new.dsk") + `" NEW186`,
		"SPAWN TYPE " + notes,
	}
}

// host186Procedures writes the command procedures a detached process and
// a batch job run, each typing the host file and then defining a system
// logical name to say it is done, and WAITFOR.COM, which waits for one.
// Each turns verification off first, without showing that line, so that
// a batch job's log (verified by default) holds only what they write.
func host186Procedures(s *multitest.System, dir string) {
	notes := `"` + filepath.Join(dir, "notes.txt") + `"`

	for _, name := range []string{"DET", "BAT"} {
		s.WriteFile("DUA1:[ALICE]"+name+".COM",
			"$ ! 'F$VERIFY(0)'",
			"$ SET NOON",
			"$ TYPE "+notes,
			"$ DEFINE/SYSTEM/NOLOG "+name+"186 DONE")
	}

	s.WriteFile("DUA1:[ALICE]WAITFOR.COM",
		"$ LOOP:",
		`$ IF F$TRNLNM(P1) .NES. "" THEN EXIT`,
		"$ WAIT 0:00:00.20",
		"$ GOTO LOOP")
}

// refusedAfter reports whether the transcript's output after command is
// a refusal: an error's message, the host's file nowhere in it.
func refusedAfter(transcript, command string) (string, bool) {
	_, after, ok := strings.Cut(transcript, "$ "+command+"\n")
	if !ok {
		return "", false
	}

	out, _, _ := strings.Cut(after, "\n$ ")

	refused := (strings.Contains(out, "NOPRIV") || strings.Contains(out, "-PRV,")) &&
		!strings.Contains(out, host186Secret)

	return out, refused
}

// TestHost186Locked: in a system with vax.multiuser.host false, SYSTEM
// logged in at a remote terminal, with every privilege, is refused the
// host by every path: a host file name in COPY, DIRECTORY, and TYPE,
// a name with /HOST, RUN of a host image, a container file's MOUNT and
// INITIALIZE, a subprocess, a detached process it
// starts, and a batch job it submits. The console's SYSTEM, a local
// login, reads the host file.
func TestHost186Locked(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	if !s.C.RTL.System.HostLocked {
		t.Fatal("the system's host isn't locked by default")
	}

	dir := host186Dir(t)
	host186Procedures(s, dir)

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	for _, cmd := range []string{"START/QUEUE/MANAGER", "INITIALIZE/QUEUE/BATCH/START HOST186_Q"} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	remote, err := s.Login("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	commands := host186Commands(dir)

	remote.Type("SET PROCESS/PRIVILEGES=ALL")
	remote.Type(commands...)

	// The lexical functions that look at host files answer as for a
	// file that isn't there: nothing about the host.
	lexicals := []string{
		`WRITE SYS$OUTPUT "SEARCH:", F$SEARCH("` + filepath.Join(dir, "*.txt") + `"), ":"`,
		`WRITE SYS$OUTPUT F$FILE_ATTRIBUTES("` + filepath.Join(dir, "notes.txt") + `","EOF")`,
	}

	remote.Type("SET NOON")
	remote.Type(lexicals...)
	remote.Type(
		"RUN/DETACHED/INPUT=DUA1:[ALICE]DET.COM/OUTPUT=DUA1:[ALICE]DET.LOG SYS$SYSTEM:LOGINOUT",
		"SUBMIT/NOPRINTER/LOG_FILE=DUA1:[ALICE]BAT.LOG/QUEUE=HOST186_Q DUA1:[ALICE]BAT.COM",
		"@DUA1:[ALICE]WAITFOR DET186",
		"@DUA1:[ALICE]WAITFOR BAT186",
		"TYPE DUA1:[ALICE]DET.LOG",
		"TYPE DUA1:[ALICE]BAT.LOG",
		"LOGOUT")

	notes := `"` + filepath.Join(dir, "notes.txt") + `"`

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type("TYPE "+notes, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, remote.Transcript(), op.Transcript())
	}

	got := remote.Transcript()

	for _, command := range commands {
		if out, ok := refusedAfter(got, command); !ok {
			t.Errorf("%s: not refused:\n%s", command, out)
		}
	}

	if strings.Contains(got, host186Secret) {
		t.Errorf("the remote session read the host file:\n%s", got)
	}

	for _, command := range lexicals {
		_, after, ok := strings.Cut(got, "$ "+command+"\n")
		out, _, _ := strings.Cut(after, "\n$ ")

		if !ok || out != "SEARCH::" && !strings.HasPrefix(out, "%SYSTEM-F-NOPRIV,") {
			t.Errorf("%s told the remote session about the host:\n%s", command, out)
		}
	}

	for _, log := range []string{"DET", "BAT"} {
		out, ok := refusedAfter(got, "TYPE DUA1:[ALICE]"+log+".LOG")
		if !ok {
			t.Errorf("%s's log: not refused:\n%s", log, out)
		}
	}

	if _, err := os.Stat(filepath.Join(dir, "new.dsk")); err == nil {
		t.Error("INITIALIZE/CONTAINER made a host file")
	}

	if !strings.Contains(op.Transcript(), "\n"+host186Secret+"\n") {
		t.Errorf("the console's session didn't read the host file:\n%s", op.Transcript())
	}
}

// TestHost186Open: with vax.multiuser.host true, a remote job is held to
// SYSPRV as the console's is: SYSTEM, with it, reads the host file and
// finds it with F$SEARCH; ALICE, without it, is refused.
func TestHost186Open(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice},
		Settings: map[string]string{corevms.MultiuserHostSetting: "true"}})

	if s.C.RTL.System.HostLocked {
		t.Fatal("the system's host is locked with the key true")
	}

	dir := host186Dir(t)
	notes := `"` + filepath.Join(dir, "notes.txt") + `"`
	list := `WRITE SYS$OUTPUT "SEARCH:", F$SEARCH("` + filepath.Join(dir, "*.txt") + `"), ":"`

	sys, err := s.Login("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	sys.Type("TYPE "+notes, list, "LOGOUT")

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("TYPE "+notes, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, sys.Transcript(), a.Transcript())
	}

	got := sys.Transcript()
	if !strings.Contains(got, "\n"+host186Secret+"\n") || !strings.Contains(got, "notes.txt:\n") {
		t.Errorf("SYSTEM, with SYSPRV, didn't reach the host:\n%s", got)
	}

	if out, ok := refusedAfter(a.Transcript(), "TYPE "+notes); !ok {
		t.Errorf("ALICE, without SYSPRV: not refused:\n%s", out)
	}
}

// TestHost186Web: a login at a browser's terminal (TTWn:) is remote, as
// an SSH login is, so it is locked out of the host by default.
func TestHost186Web(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, WebUnits: 1})

	dir := host186Dir(t)
	command := `TYPE "` + filepath.Join(dir, "notes.txt") + `"`

	w, err := s.LoginWeb("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	w.Type("SET PROCESS/PRIVILEGES=ALL", `WRITE SYS$OUTPUT F$GETDVI("TT","DEVNAM")`, command, "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, w.Transcript())
	}

	got := w.Transcript()
	if !strings.Contains(got, "_TTW0:") {
		t.Errorf("not a browser's terminal:\n%s", got)
	}

	if out, ok := refusedAfter(got, command); !ok {
		t.Errorf("the web session: not refused:\n%s", out)
	}
}
