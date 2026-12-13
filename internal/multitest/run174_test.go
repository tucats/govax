package multitest_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/sysvol"
	"github.com/tucats/govax/internal/testproc"
)

// TestRun174Outlives: a detached process a user makes with RUN/DETACHED
// outlives the user's logout, where a RUN subprocess is deleted with the
// job (docs/planning/PHASE-174 - RUN process.md, subtask 5; VMS 7.1's
// TOUT ticked on after TESTER's batch job ended, and TSUB didn't,
// testdata/run174's T08). The detached process is the user's still, and
// SHOW SYSTEM lists it with no S.
func TestRun174Outlives(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Accounts: []corevms.UserAccount{alice}, System: true, SystemVolume: true})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("RUN/DETACHED/DELAY=1:00:00/PROCESS_NAME=ALICE_DET SYS$SYSTEM:TYPE")
	a.Type("RUN/DELAY=1:00:00/PROCESS_NAME=ALICE_SUB SYS$SYSTEM:TYPE")
	a.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	if got := a.Transcript(); strings.Count(got, "%RUN-S-PROC_ID, identification of created process is ") != 2 {
		t.Errorf("ALICE's session:\n%s", got)
	}

	var names []string

	for _, env := range s.C.RTL.Processes() {
		if !env.Deleted {
			names = append(names, env.Process.Name+"/"+env.Process.Username)
		}
	}

	if len(names) != 2 || !strings.Contains(strings.Join(names, " "), "ALICE_DET/ALICE") {
		t.Errorf("processes after the logout: %v, want process 1 and ALICE_DET", names)
	}

	show := s.Dispatch("SHOW SYSTEM")

	var line string

	for _, l := range strings.Split(show, "\n") {
		if strings.Contains(l, "ALICE_DET") {
			line = l
		}
	}

	if line == "" || strings.HasSuffix(line, " S") || strings.Contains(show, "ALICE_SUB") {
		t.Errorf("SHOW SYSTEM:\n%s", show)
	}

	if n := s.C.DetachedProcesses(); n != 1 {
		t.Errorf("DetachedProcesses: %d, want 1", n)
	}
}

// TestRun174OwnImage: RUN/DETACHED of an image in the user's own default
// directory, named without one, starts in a multiuser system
// (docs/planning/PHASE-174 - RUN process.md, subtask 8). The new process
// finds its image through its own session, from the default directory
// it inherited, not through process 1's: in a multiuser govax process 1
// is the job controller, whose default directory isn't the user's, and
// the process was deleted at its start ("unable to activate").
func TestRun174OwnImage(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{Accounts: []corevms.UserAccount{alice}, System: true, SystemVolume: true, Homes: true})

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("COPY SYS$SYSTEM:TYPE.EXE []MYTYPE.EXE",
		"RUN/DETACHED/DELAY=1:00:00/PROCESS_NAME=ALICE_OWN MYTYPE",
		"SHOW SYSTEM")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	got := a.Transcript()
	if !strings.Contains(got, "%RUN-S-PROC_ID") || !regexp.MustCompile(`(?m)^[0-9A-F]{8} ALICE_OWN +HIB `).MatchString(got) {
		t.Errorf("ALICE_OWN isn't hibernating:\n%s", got)
	}
}

// TestRun174StartupServer: a detached server started in the site's
// SYSTARTUP_VMS.COM runs for as long as govax does (docs/planning/PHASE-174
// - RUN process.md, Decision 15 and the USERS-GUIDE.md's "Starting a server
// at boot"). The server is a command procedure under LOGINOUT, which counts
// its passes in a system logical name, waiting a fifth of a second between
// them. ALICE logs in after the boot, sees the count go up and the server
// in SHOW SYSTEM, and logs out; the server is still there afterwards, the
// startup's process, not ALICE's, its creator.
func TestRun174StartupServer(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{
		Accounts: []corevms.UserAccount{alice}, System: true, SystemVolume: true,
		BootFiles: map[string][]string{
			sysvol.SysMgr + "SERVER.COM": {
				"$ count = 0",
				"$ loop:",
				"$ count = count + 1",
				"$ define/system/nolog server_count 'count'",
				"$ wait 0:00:00.20",
				"$ goto loop",
			},
			sysvol.SysMgr + "SYSTARTUP_VMS.COM": {
				"$ run/detached/process_name=SERVER -",
				"      /input=sys$manager:server.com/output=nla0: -",
				"      sys$system:loginout",
			},
		},
	})

	if !strings.Contains(s.Out.String(), "%RUN-S-PROC_ID, identification of created process is ") {
		t.Fatalf("the boot's output:\n%s", s.Out.String())
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type("SHOW LOGICAL SERVER_COUNT")
	a.Type("WAIT 0:00:01")
	a.Type("SHOW LOGICAL SERVER_COUNT")
	a.Type("SHOW SYSTEM")
	a.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatal(err)
	}

	got := a.Transcript()

	// "SERVER_COUNT" = "n" (LNM$SYSTEM_TABLE), once before the WAIT and
	// once after it.
	counts := regexp.MustCompile(`"SERVER_COUNT" = "(\d+)" \(LNM\$SYSTEM_TABLE\)`).FindAllStringSubmatch(got, -1)
	if len(counts) != 2 {
		t.Fatalf("ALICE's session:\n%s", got)
	}

	first, _ := strconv.Atoi(counts[0][1])
	second, _ := strconv.Atoi(counts[1][1])

	if first < 1 || second <= first {
		t.Errorf("SERVER_COUNT went from %d to %d, want it to go up:\n%s", first, second, got)
	}

	if !regexp.MustCompile(`(?m)^[0-9A-F]{8} SERVER `).MatchString(got) {
		t.Errorf("SHOW SYSTEM has no SERVER:\n%s", got)
	}

	var server *corevms.Environment

	for _, env := range s.C.RTL.Processes() {
		if !env.Deleted && env.Process.Name == "SERVER" {
			server = env
		}
	}

	if server == nil {
		t.Fatal("SERVER is gone after ALICE's logout")
	}

	if server.Process.Username != "SYSTEM" {
		t.Errorf("SERVER's user: %q, want SYSTEM", server.Process.Username)
	}
}
