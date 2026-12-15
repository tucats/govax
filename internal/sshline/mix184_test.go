package sshline_test

import (
	"fmt"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/tucats/govax/internal/breakin"
	"github.com/tucats/govax/internal/browsertest"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/sshline"
	"github.com/tucats/govax/internal/testproc"
)

// The multiuser mix (docs/planning/PHASE-184 - web terminal
// milestone.md, subtask 8): one system with every kind of terminal at
// once, as a multiuser govax runs it. The operator is at the console;
// BOB comes by SSH; ALICE and SYSTEM each at a page in a browser of
// their own; both listeners share one break-in Checker, as cmd/govax's
// do, and the system's loop runs in the background as cmd/govax's main
// goroutine runs it.
//
//   - CAROL fails once at a page and once by SSH: SHOW INTRUSION counts
//     both against the one source, 127.0.0.1::CAROL.
//   - SHOW USERS, SHOW TERMINAL, and WHAT at each kind of terminal: each
//     terminal its own (OPA0:, TTA0:, TTW0:, TTW1:), every user seen.
//   - ALICE's tab closed in the middle of a command: her process goes,
//     as a VMS process goes when its terminal hangs up; she logs in
//     again in the same browser.
//   - SYSTEM, at the second page, shuts the system down with SYSMAN's
//     SHUTDOWN NODE: every terminal, the console, SSH, and both pages,
//     sees each warning; at its end the system shuts down, each page
//     shows it, and the SSH session ends.
func TestMix184(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	// Two browsers at once: Safari allows one session.
	page1 := browsertest.ForTest(t, browsertest.Options{Width: 1000, Height: 700})
	if page1.Name() == "safari" {
		t.Skip("two browsers at once: Safari has one WebDriver session at a time")
	}

	page2 := browsertest.ForTest(t, browsertest.Options{Width: 1000, Height: 700})

	carol := corevms.UserAccount{Name: "CAROL", UIC: 0o200<<16 | 0o3}

	// The host's clock, as a multiuser govax always has.
	s := multitest.New(t, multitest.Options{
		System: true, SystemVolume: true, WebUnits: 2,
		Accounts: []corevms.UserAccount{alice, bob, carol},
		Settings: map[string]string{"vax.hardware.clock": "true"},
	})
	sys := s.C.RTL.System
	node := s.C.RTL.NodeName

	// WHAT, installed as SYSTARTUP_VMS.COM's commented line would: each
	// user sees every user's processes.
	if out := s.Dispatch("INSTALL ADD SYS$SYSTEM:WHAT.EXE/PRIVILEGED=(WORLD)"); strings.Contains(out, "%") {
		t.Fatalf("INSTALL: %s", out)
	}

	console, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"SYSTEM", "ALICE", "BOB", "CAROL"} {
		s.SetPassword(name, password)
	}

	sys.SetShutdownMinute(300 * time.Millisecond)

	web := s.StartWeb()
	ss := startMixSSH(t, s, console, web.Checker())
	stopped := s.RunInBackground()

	// The console's commands, typed when the session reads, each
	// waited for.
	consoleDCL := func(command string) string {
		t.Helper()

		before := console.Transcript()
		console.Feed(command + "\r")

		var out string

		waitFor(t, "the console's prompt after "+command, func() string { return console.Transcript() }, func() bool {
			after := console.Transcript()
			if len(after) <= len(before) {
				return false
			}

			out = after[len(before):]

			return strings.HasSuffix(out, "\n$ ") && strings.Count(out, "$ ") >= 1
		})

		return out
	}

	p1 := openMixPage(t, page1, web.URL)
	p2 := openMixPage(t, page2, web.URL)

	// CAROL's two failures, at a page and by SSH.
	p2.login("CAROL", "wrong", "User authorization failure")

	if _, err := ssh.Dial("tcp", ss.addr, &ssh.ClientConfig{
		User: "carol", Auth: []ssh.AuthMethod{ssh.Password("wrong")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // a test's own server
		Timeout:         10 * time.Second,
	}); err == nil {
		t.Fatal("CAROL logged in by SSH with a wrong password")
	}

	intrusion := consoleDCL("SHOW INTRUSION")
	if !regexp.MustCompile(`NETWORK +SUSPECT +2 .*127\.0\.0\.1::CAROL\n`).MatchString(intrusion) {
		t.Errorf("SHOW INTRUSION doesn't count CAROL's failures together:\n%s", intrusion)
	}

	// Everyone logs in.
	p2.login("SYSTEM", password, "$ ")
	p1.login("ALICE", password, "$ ")

	bobSSH, err := ss.dial("bob", password, false)
	if err != nil {
		t.Fatal(err)
	}

	waitFor(t, "BOB's prompt", bobSSH.text, bobSSH.has("$ ", 1))

	bobDCL := func(command string) string {
		t.Helper()

		before := bobSSH.text()
		bobSSH.send(t, command+"\r")

		waitFor(t, "BOB's prompt after "+command, bobSSH.text, func() bool {
			return strings.HasSuffix(bobSSH.text(), "\n$ ") && len(bobSSH.text()) > len(before)+len(command)
		})

		return bobSSH.text()[len(before):]
	}

	// Each terminal is its own, and each user sees everyone.
	terminals := map[string]string{}
	terminals["OPA0"] = consoleDCL("SHOW TERMINAL")
	terminals["BOB"] = bobDCL("SHOW TERMINAL")
	terminals["ALICE"] = p1.dcl("SHOW TERMINAL")
	terminals["SYSTEM"] = p2.dcl("SHOW TERMINAL")

	for who, want := range map[string]string{"OPA0": "_OPA0:", "BOB": "_TTA0:", "ALICE": "_TTW", "SYSTEM": "_TTW"} {
		if !strings.Contains(terminals[who], "Terminal: "+want) {
			t.Errorf("%s's SHOW TERMINAL:\n%s", who, terminals[who])
		}
	}

	if strings.Contains(terminals["ALICE"], firstLine(t, terminals["SYSTEM"], "Terminal: ")) {
		t.Errorf("ALICE and SYSTEM at the same web unit:\n%s\n%s", terminals["ALICE"], terminals["SYSTEM"])
	}

	everyone := []string{"SYSTEM", "ALICE", "BOB"}

	for who, out := range map[string]string{
		"OPA0": consoleDCL("SHOW USERS"), "BOB": bobDCL("SHOW USERS"),
		"ALICE": p1.dcl("SHOW USERS"), "SYSTEM": p2.dcl("SHOW USERS"),
	} {
		for _, user := range everyone {
			if !regexp.MustCompile(`(?m)^ *` + user + ` `).MatchString(out) {
				t.Errorf("%s's SHOW USERS has no %s:\n%s", who, user, out)
			}
		}
	}

	// WHAT's verb, as SYLOGIN.COM's commented line would give it.
	const setWhat = "SET COMMAND SYS$EXAMPLES:WHAT"

	consoleDCL(setWhat)
	bobDCL(setWhat)
	p1.dcl(setWhat)
	p2.dcl(setWhat)

	for who, out := range map[string]string{
		"OPA0": consoleDCL("WHAT"), "BOB": bobDCL("WHAT"),
		"ALICE": p1.dcl("WHAT"), "SYSTEM": p2.dcl("WHAT"),
	} {
		for _, terminal := range []string{"OPA0 ", "TTA0 ", "TTW0 ", "TTW1 "} {
			if !strings.Contains(out, "\n"+terminal) && !regexp.MustCompile(`(?m)^[0-9A-F]{8} `+terminal).MatchString(out) {
				t.Errorf("%s's WHAT has no process at %s:\n%s", who, terminal, out)
			}
		}
	}

	// ALICE's tab closed while her command runs: her process goes.
	p1.typ("WAIT 00:10:00\r")
	time.Sleep(200 * time.Millisecond)
	p1.term.HangUp()

	waitFor(t, "ALICE's process to go", bobSSH.text, func() bool {
		return strings.Contains(bobDCL("SHOW USERS ALICE"), "%SHOW-I-NOSUCHUSER")
	})

	// She comes back in the same browser.
	p1 = openMixPage(t, page1, web.URL)
	p1.login("ALICE", password, "$ ")

	// SYSTEM, at the second page, shuts the system down.
	p2.typ(`MCR SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=2/REASON="MIX 184"` + "\r")

	select {
	case <-stopped:
	case <-time.After(time.Minute):
		t.Fatal("the system didn't come to its shutdown")
	}

	web.Close()
	_ = ss.srv.Close()
	sys.CloseLogins()

	if err := s.ShutDown(console); err != nil {
		t.Fatal(err)
	}

	warnings := []string{
		node + " will shut down in 2 minutes; back up later.  Please log off node " + node + ".\nMIX 184",
		node + " will shut down in 1 minute; back up later.  Please log off node " + node + ".\nMIX 184",
		node + " will shut down in 0 minutes; back up later.  Please log off node " + node + ".\nMIX 184",
	}

	warned := func(who, text string) {
		t.Helper()

		rest := text
		for _, w := range warnings {
			at := strings.Index(rest, w)
			if at < 0 {
				t.Errorf("%s has no warning %q in order:\n%s", who, w, text)

				return
			}

			rest = rest[at+len(w):]
		}
	}

	warned("the console", console.Transcript())
	warned("ALICE", p1.received())
	warned("SYSTEM", p2.received())

	waitFor(t, "BOB's session to end", bobSSH.text, func() bool {
		select {
		case err := <-bobSSH.ended:
			bobSSH.ended <- err

			return true
		default:
			return false
		}
	})

	warned("BOB", bobSSH.text())

	if got := console.Transcript(); !strings.Contains(got, corevms.ShutdownComplete+"\n") {
		t.Errorf("the console has no %q:\n%s", corevms.ShutdownComplete, got)
	}

	for who, p := range map[string]*mixPage{"ALICE": p1, "SYSTEM": p2} {
		waitFor(t, who+"'s page to show the shutdown", p.picture, func() bool { return p.connection() == "shutdown" })
	}

	browsertest.NoErrors(t, page1)
	browsertest.NoErrors(t, page2)
}

// startMixSSH starts an SSH server in front of s, its tries checked by
// checker, and returns it as the SSH tests' sshSystem.
func startMixSSH(t *testing.T, s *multitest.System, console *multitest.Line, checker *breakin.Checker) *sshSystem {
	t.Helper()

	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	sys := s.C.RTL.System

	srv, err := sshline.New(sshline.Config{
		HostKey: key,
		Checker: checker,
		Login:   func(l *sshline.Line) error { return sys.PostLogin(l, l.Username()) },
		Banner:  sys.Announcement,
	})
	if err != nil {
		t.Fatal(err)
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	go func() { _ = srv.Serve(l) }()

	t.Cleanup(func() { _ = srv.Close() })

	return &sshSystem{t: t, sys: s, console: console, srv: srv, addr: l.Addr().String()}
}

// mixPage is a page in a browser at the web terminal, typed at as a
// person types and read as what it has received.
type mixPage struct {
	t    *testing.T
	b    browsertest.Browser
	term *browsertest.Terminal
}

// openMixPage opens the page at url in b, once its connection is up.
func openMixPage(t *testing.T, b browsertest.Browser, url string) *mixPage {
	t.Helper()

	if err := b.Open(url); err != nil {
		t.Fatal(err)
	}

	term, err := browsertest.NewTerminal(b, nil)
	if err != nil {
		t.Fatal(err)
	}

	return &mixPage{t: t, b: b, term: term}
}

// typ types keys at the page as key events.
func (p *mixPage) typ(keys string) {
	p.t.Helper()

	p.term.Feed([]byte(keys))

	if err := p.term.Err(); err != nil {
		p.t.Fatal(err)
	}
}

// received is what the page has received since it was opened, its
// returns and NULs taken out, as the SSH client's text is: a NUL is
// fill, which a terminal shows as nothing (DCL's prompt has one).
func (p *mixPage) received() string {
	return strings.NewReplacer("\r", "", "\x00", "").Replace(string(p.term.Output()))
}

// picture is the page's screen.
func (p *mixPage) picture() string {
	pic, err := p.term.Picture()
	if err != nil {
		return err.Error()
	}

	return pic
}

// connection is the page's connection state.
func (p *mixPage) connection() string {
	var state string
	if err := p.b.Evaluate("govaxTerminal.connection()", &state); err != nil {
		return err.Error()
	}

	return state
}

// login begins a login with a Return and gives username and pw, then
// waits for then, which the page receives after the password.
func (p *mixPage) login(username, pw, then string) {
	p.t.Helper()

	count := func(s string) int { return strings.Count(p.received(), s) }

	usernames := count("Username: ")
	p.typ("\r")
	waitFor(p.t, "the Username prompt", p.picture, func() bool { return count("Username: ") > usernames })

	passwords := count("Password: ")
	p.typ(username + "\r")
	waitFor(p.t, "the Password prompt", p.picture, func() bool { return count("Password: ") > passwords })

	thens := count(then)
	p.typ(pw + "\r")
	waitFor(p.t, username+"'s "+strings.TrimSpace(then), p.picture, func() bool { return count(then) > thens })
}

// dcl types command at the page and returns its output to DCL's next
// prompt.
func (p *mixPage) dcl(command string) string {
	p.t.Helper()

	before := len(p.received())
	p.typ(command + "\r")

	var out string

	waitFor(p.t, "DCL's prompt after "+command, func() string { return fmt.Sprintf("%q", p.received()[before:]) }, func() bool {
		out = p.received()[before:]

		return len(out) > len(command) && strings.HasSuffix(out, "\n$ ")
	})

	return out
}

// waitFor waits up to 30 seconds for cond, failing the test with what
// and show's text if it doesn't come.
func waitFor(t *testing.T, what string, show func() string, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(30 * time.Second)

	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("no %s:\n%s", what, show())
		}

		time.Sleep(20 * time.Millisecond)
	}
}

// firstLine is the first line of text holding mark.
func firstLine(t *testing.T, text, mark string) string {
	t.Helper()

	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, mark) {
			return strings.TrimSpace(line)
		}
	}

	t.Fatalf("no line with %q:\n%s", mark, text)

	return ""
}
