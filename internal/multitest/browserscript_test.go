package multitest_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/browsertest"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
)

// Terminal scripts through the browser (docs/planning/PHASE-184 - web
// terminal milestone.md, subtask 6): a script by the library's
// web-govax connection, at a whole system's web terminal in a real
// browser, its keys key events, its output what the page received. The
// browser is browsertest's (headless Chrome, or Safari): without one,
// the tests skip.

// browserPassword is the accounts' password in these tests.
const browserPassword = "BROWSER184"

// passwordMap is a run's passwords by account, as a script's TYPE
// PASSWORD types them (termscript.Passwords).
type passwordMap map[string]string

func (p passwordMap) Use(account string, fn func(plain []byte)) error {
	pw, ok := p[strings.ToUpper(account)]
	if !ok {
		return fmt.Errorf("no password for %s", account)
	}

	plain := []byte(pw)
	fn(plain)
	clear(plain)

	return nil
}

// browserSession is a whole system with a web listener, and a browser at
// its page with the screen columns by rows, ready for a script: the
// system's loop running in the background.
type browserSession struct {
	sys  *multitest.System
	web  *multitest.Web
	b    browsertest.Browser
	term *browsertest.Terminal
}

// newBrowserSession boots the system with opts (system mode and web
// units added), runs setups at it (its console's commands, before
// anyone logs in), gives SYSTEM and the accounts browserPassword, and
// opens the page in a browser, its screen made columns by rows.
func newBrowserSession(t *testing.T, opts multitest.Options, columns, rows int, setups ...func(*multitest.System)) *browserSession {
	t.Helper()

	b := browsertest.ForTest(t, browsertest.Options{Width: 1000, Height: 700})

	opts.System, opts.WebUnits = true, 2
	s := multitest.New(t, opts)

	for _, setup := range setups {
		setup(s)
	}

	// The operator's session, at the console, as a multiuser govax always
	// has.
	if _, err := s.LoginConsole("SYSTEM"); err != nil {
		t.Fatal(err)
	}

	s.SetPassword("SYSTEM", browserPassword)

	for _, a := range opts.Accounts {
		s.SetPassword(a.Name, browserPassword)
	}

	web := s.StartWeb()
	s.RunInBackground()

	if err := b.Open(web.URL); err != nil {
		t.Fatal(err)
	}

	term, err := browsertest.NewTerminal(b, web)
	if err != nil {
		t.Fatal(err)
	}

	if err := term.Resize(columns, rows); err != nil {
		t.Fatal(err)
	}

	return &browserSession{sys: s, web: web, b: b, term: term}
}

// run runs the script src, named name (a host file's path, beside which
// its INCLUDEs are found), through the browser by the library's
// web-govax connection, and returns its Result.
func (bs *browserSession) run(t *testing.T, name, src string) *termscript.Result {
	t.Helper()

	return bs.runSelected(t, name, src, termscript.Selection{})
}

// runSelected is run running only the cases sel chooses.
func (bs *browserSession) runSelected(t *testing.T, name, src string, sel termscript.Selection) *termscript.Result {
	t.Helper()

	cf, ok := termscript.LibraryConnection("web-govax")
	if !ok {
		t.Fatal("no web-govax connection in the library")
	}

	sc, err := termscript.ParseWith(name, src, termscript.LoadOptions{Connection: cf})
	if err != nil {
		var se *termscript.SyntaxError
		if errors.As(err, &se) {
			t.Fatalf("%v: %s", err, se.Reason)
		}

		t.Fatal(err)
	}

	if err := sc.Select(sel); err != nil {
		t.Fatal(err)
	}

	columns, rows, err := pageSizeOf(bs.b)
	if err != nil {
		t.Fatal(err)
	}

	sess := termscript.NewSession(bs.term, termscript.Options{
		Name:      filepath.Base(name),
		Columns:   columns,
		Rows:      rows,
		Passwords: passwordMap{"SYSTEM": browserPassword, "ALICE": browserPassword},
	})

	sc.Run(sess)

	r := sess.Finish()

	if err := bs.term.Err(); err != nil {
		t.Errorf("the browser: %v", err)
	}

	return r
}

// login logs in as account at the page, by a script of its own (the
// library's LOGIN), leaving the session at DCL's prompt for the next,
// whose capture begins after it (Terminal.Restart).
func (bs *browserSession) login(t *testing.T, account string) {
	t.Helper()

	if r := bs.run(t, "login.script", "LOGIN "+account+"\n"); !r.OK() {
		t.Fatalf("logging in as %s: %v\n%s", account, r.Failures, r.Capture)
	}

	bs.term.Restart()
}

// pageSizeOf is the page's screen's size.
func pageSizeOf(b browsertest.Browser) (columns, rows int, err error) {
	var size [2]int
	err = b.Evaluate("govaxTerminal.size()", &size)

	return size[0], size[1], err
}

// TestBrowserScript: a script through the browser, as a person at the
// page: LOGIN's dialog (a Return, the username, the password typed from
// the run's passwords), DCL's commands with SYNC waiting for DCL's read,
// Ctrl/Y and a keypad key as key events, SET SIZE resizing the window
// and reaching SHOW TERMINAL, and LOGOUT ending the session. The page's
// own screen agrees with the script's model of it, and the capture has
// the page's answers noted, not typed.
func TestBrowserScript(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	bs := newBrowserSession(t, multitest.Options{Accounts: []corevms.UserAccount{alice}}, 80, 24)

	r := bs.run(t, "browser.script", `INCLUDE "dcl.inc"
LOGIN ALICE
DCL "SHOW TERMINAL"
EXPECT "Terminal: _TTW0:"
EXPECT "Width:  80"
TYPE "WAIT 00:01:00"
WAIT QUIET 1
KEY CTRL/Y
SYNC "<NUL>$ "
EXPECT "Interrupt"
SET SIZE 100 30
DCL "SHOW TERMINAL"
EXPECT "Width: 100"
EXPECT "Page:   30"
DCL "SET TERMINAL/APPLICATION_KEYPAD"
KEY PF1
KEY CTRL/U
SYNC "<NUL>$ "
LOGOUT
`)

	if !r.OK() {
		t.Errorf("the script failed: %v\n%s", r.Failures, r.Capture)
	}

	for _, want := range []string{"Username: ", "ALICE", "Password: ", "# 3 DCL \"SHOW TERMINAL\"", "logged out at"} {
		if !strings.Contains(r.Capture, want) {
			t.Errorf("the capture has no %q:\n%s", want, r.Capture)
		}
	}

	if strings.Contains(r.Capture, browserPassword) {
		t.Errorf("the capture has the password:\n%s", r.Capture)
	}

	// The page drew what the script's model drew.
	page, err := bs.term.Picture()
	if err != nil {
		t.Fatal(err)
	}

	if model := r.Screen.Picture(); page != model {
		t.Errorf("the page's screen:\n%s\nthe script's model:\n%s", page, model)
	}

	browsertest.NoErrors(t, bs.b)
}

// TestBrowserEDT172Milestone: the milestone's EDT session
// (testdata/edt172/milestone.script) through the browser, at 24 by 80:
// every key of keypad mode and line mode a key event at the page. The
// files it leaves are those TestEDT172Milestone checks, and each case's
// output and pictures are held to VMS's capture as that test holds them.
func TestBrowserEDT172Milestone(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	dir := filepath.Join("..", "..", "testdata", "edt172")
	path := filepath.Join(dir, "milestone.script")

	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	bs := newBrowserSession(t, multitest.Options{SystemVolume: true}, 80, 24)
	r := bs.run(t, path, string(src))

	if !r.OK() {
		t.Errorf("%v", r.Failures)
	}

	dump := os.Getenv("GOVAX_EDT172_DUMP")
	if dump != "" {
		_ = os.WriteFile(filepath.Join(dump, "browser.capture"), []byte(r.Capture), 0o644)
	}

	for _, f := range []struct{ name, want string }{
		{"SORT.FOR;2", edt172Sorted}, {"SORT.NEW", edt172New}, {"PART.FOR", edt172Part}, {"SORT.LIS", edt172Listing},
	} {
		if got := edt172Typed(t, r.Capture, f.name); got != f.want {
			t.Errorf("%s:\n%s\nwant\n%s", f.name, got, f.want)
		}
	}

	vax, err := os.ReadFile(filepath.Join(dir, "vax", "edt172.capture"))
	if err != nil {
		t.Fatal(err)
	}

	edt172Compare(t, string(vax), r.Capture, dump, edt172Cases{
		text: edt172Text, theirs: edt172Theirs, pictures: edt172PicturesTheirs,
	})

	browsertest.NoErrors(t, bs.b)
}

// TestBrowserEDT172Sizes: the milestone's keypad session at 132 by 50
// and at 100 by 30 (testdata/edt172/edt172s.script) through the browser,
// each SET SIZE the browser's window resized until the page's screen is
// that size, and the EXPECT lines, worked out by hand, the test's
// checks, as TestEDT172Sizes holds them at the console.
func TestBrowserEDT172Sizes(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	path := filepath.Join("..", "..", "testdata", "edt172", "edt172s.script")

	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	bs := newBrowserSession(t, multitest.Options{SystemVolume: true}, 80, 24)
	bs.login(t, "SYSTEM")

	r := bs.run(t, path, string(src))
	if !r.OK() {
		t.Errorf("%v", r.Failures)
	}

	if dump := os.Getenv("GOVAX_EDT172_DUMP"); dump != "" {
		_ = os.WriteFile(filepath.Join(dump, "browser-sizes.capture"), []byte(r.Capture), 0o644)
	}

	for _, name := range []string{"SORT.FOR;2", "SORT.FOR;3"} {
		if got := edt172Typed(t, r.Capture, name); got != edt172Sorted {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, edt172Sorted)
		}
	}

	// The page's screen at the end is the script's model of it.
	page, err := bs.term.Picture()
	if err != nil {
		t.Fatal(err)
	}

	if model := r.Screen.Picture(); page != model {
		t.Errorf("the page's screen:\n%s\nthe script's model:\n%s", page, model)
	}

	browsertest.NoErrors(t, bs.b)
}
