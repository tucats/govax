// Command look runs a short session at govax's web terminal in a real
// browser and leaves screenshots to look at
// (docs/planning/PHASE-182 - web browser under test.md, subtask 5).
//
//	go run ./tools/look [options] [SCRIPT]
//
// It builds govax (or takes -govax), makes a fresh system for it in a
// scratch directory (HOME there, so nothing of the user's own govax is
// touched), gives SYSTEM a password, and starts it headless with a web
// listener at a free loopback port. Then it starts the browser
// (internal/browsertest: headless Chrome, or Safari with
// GOVAX_BROWSER=safari), opens the page, and runs the script. Each SHOT
// leaves NN-name.png, the browser's window, and NN-name.txt, the
// emulator's screen as text (vtscreen's picture form), in the output
// directory; session.txt there has govax's log, the bytes the page
// received, and the page's errors. Claude reads the PNG files with its
// file reader to see what a person would.
//
// Options:
//
//	-out DIR       where the files go (default: a new directory in the
//	               system's temporary directory, named when done)
//	-govax PATH    the govax to run, rather than one built from this tree
//	-width W       the window's inside width in pixels (default 1024)
//	-height H      its height (default 768)
//	-visible       show Chrome's window rather than running it headless
//	-keep          keep the scratch system's directory afterwards
//	-script FILE   run FILE, a terminal script (docs/SCRIPTING.md), by
//	               the library's web-govax connection, rather than a
//	               look script: its keys key events at the page, its
//	               capture FILE's name with .capture in the output
//	               directory, with a last screenshot, NN-end.png
//
// A terminal script's LOGIN SYSTEM types the password look gave SYSTEM;
// LOGIN of another account (one the script made) types
// GOVAX_LOOK_PASSWORD's. With no host to ask, its SYNCs wait for their
// text, as at VMS.
//
// The script has a statement a line; # begins a comment. Strings are in
// double quotes, with Go's escapes ("\r" a carriage return). With no
// script, the session is LOGIN, SHOT login, DCL "SHOW TERMINAL", SHOT
// show-terminal.
//
//	LOGIN [user]        Return, the username, the password; waits for
//	                    DCL's prompt. SYSTEM, the only account with a
//	                    password, unless another is named (an account
//	                    the script made), whose password is then
//	                    GOVAX_LOOK_PASSWORD's
//	TYPE "text"         types text, a key a character
//	KEY name ...        presses named keys (RETURN, PF1, KP7, CTRL/Z, ...)
//	DCL "command"       types command and Return, and waits for DCL's
//	                    next "$ " prompt
//	WAIT "text" [secs]  waits until text is on the screen (10 seconds)
//	PAUSE ms            waits ms milliseconds
//	SIZE width height   resizes the window, and waits for the screen to
//	                    follow
//	SHOT name           a screenshot and the screen's text
//	LOGOUT              types LOGOUT and waits for the session's end
//	CLICK "selector"    clicks the page's element a CSS selector finds:
//	                    "#keypad-button" shows the on-screen keypad,
//	                    "#settings-button" opens the settings
//	SCROLL lines        turns the wheel over the screen: lines back
//	                    through the scrollback, or forward if negative
package main

import (
	"bufio"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/tucats/govax/internal/browsertest"
	"github.com/tucats/govax/internal/termscript"
)

// defaultScript is the session when no script is given.
const defaultScript = `LOGIN
SHOT login
DCL "SHOW TERMINAL"
SHOT show-terminal
`

func main() {
	out := flag.String("out", "", "the directory for the screenshots (default: a new temporary one)")
	govax := flag.String("govax", "", "the govax to run (default: built from this tree)")
	width := flag.Int("width", 1024, "the window's inside width in pixels")
	height := flag.Int("height", 768, "the window's inside height in pixels")
	visible := flag.Bool("visible", false, "show Chrome's window")
	keep := flag.Bool("keep", false, "keep the scratch system's directory")
	terminalScript := flag.String("script", "", "a terminal script to run by the web-govax connection")

	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools/look [options] [SCRIPT]")
		flag.PrintDefaults()
	}

	flag.Parse()

	if flag.NArg() > 1 || (flag.NArg() > 0 && *terminalScript != "") {
		flag.Usage()
		os.Exit(2)
	}

	text := defaultScript

	if flag.NArg() == 1 {
		data, err := os.ReadFile(flag.Arg(0))
		if err != nil {
			fatal(err)
		}

		text = string(data)
	}

	var (
		script []statement
		ts     *termscript.Script
		err    error
	)

	if *terminalScript != "" {
		ts, err = loadTerminalScript(*terminalScript)
	} else {
		script, err = parseScript(text)
	}

	if err != nil {
		fatal(err)
	}

	if *out == "" {
		if *out, err = os.MkdirTemp("", "govax-look-"); err != nil {
			fatal(err)
		}
	} else if err := os.MkdirAll(*out, 0o755); err != nil {
		fatal(err)
	}

	err = run(script, config{
		out: *out, govax: *govax, width: *width, height: *height, visible: *visible, keep: *keep,
		terminalScript: ts, scriptName: filepath.Base(*terminalScript),
	})

	fmt.Printf("look: the files are in %s\n", *out)

	if err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "look: %v\n", err)
	os.Exit(1)
}

// config is the command's options.
type config struct {
	out, govax    string
	width, height int
	visible, keep bool

	// terminalScript, when not nil, is run instead of the look script;
	// scriptName is its file's name.
	terminalScript *termscript.Script
	scriptName     string
}

// statement is one line of a script: its verb, upper case, and its
// arguments, strings unquoted.
type statement struct {
	line int
	verb string
	args []string
}

// argCounts are each verb's least and most arguments.
var argCounts = map[string][2]int{
	"LOGIN":  {0, 1},
	"TYPE":   {1, 1},
	"KEY":    {1, 100},
	"DCL":    {1, 1},
	"WAIT":   {1, 2},
	"PAUSE":  {1, 1},
	"SIZE":   {2, 2},
	"SHOT":   {1, 1},
	"LOGOUT": {0, 0},
	"CLICK":  {1, 1},
	"SCROLL": {1, 1},
}

// parseScript reads a script's statements.
func parseScript(text string) ([]statement, error) {
	var script []statement

	for i, line := range strings.Split(text, "\n") {
		words, err := splitWords(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}

		if len(words) == 0 {
			continue
		}

		s := statement{line: i + 1, verb: strings.ToUpper(words[0]), args: words[1:]}

		counts, ok := argCounts[s.verb]
		if !ok {
			return nil, fmt.Errorf("line %d: %s isn't a statement", s.line, words[0])
		}

		if len(s.args) < counts[0] || len(s.args) > counts[1] {
			return nil, fmt.Errorf("line %d: %s takes %s", s.line, s.verb, argCount(counts))
		}

		script = append(script, s)
	}

	return script, nil
}

// argCount says how many arguments a verb takes.
func argCount(c [2]int) string {
	switch {
	case c[0] == c[1] && c[0] == 0:
		return "no arguments"
	case c[0] == c[1] && c[0] == 1:
		return "one argument"
	case c[0] == c[1]:
		return fmt.Sprintf("%d arguments", c[0])
	case c[1] >= 100:
		return fmt.Sprintf("%d or more arguments", c[0])
	}

	return fmt.Sprintf("%d to %d arguments", c[0], c[1])
}

// splitWords splits a line into words: runs of non-blanks, or strings
// in double quotes with Go's escapes. A # outside a string ends the line.
func splitWords(line string) ([]string, error) {
	var words []string

	for {
		line = strings.TrimLeft(line, " \t\r")
		if line == "" || line[0] == '#' {
			return words, nil
		}

		if line[0] == '"' {
			quoted, err := strconv.QuotedPrefix(line)
			if err != nil {
				return nil, fmt.Errorf("a string with no end: %s", line)
			}

			s, _ := strconv.Unquote(quoted)
			words = append(words, s)
			line = line[len(quoted):]

			continue
		}

		end := strings.IndexAny(line, " \t\r")
		if end < 0 {
			end = len(line)
		}

		words = append(words, line[:end])
		line = line[end:]
	}
}

// run makes the system, starts it and the browser, and runs the script.
func run(script []statement, cfg config) error {
	work, err := os.MkdirTemp("", "govax-look-system-")
	if err != nil {
		return err
	}

	if !cfg.keep {
		defer os.RemoveAll(work)
	} else {
		fmt.Printf("look: the system is in %s\n", work)
	}

	log := &logBuffer{}

	defer func() {
		_ = os.WriteFile(filepath.Join(cfg.out, "session.txt"), []byte(log.String()), 0o644)
	}()

	program := cfg.govax
	if program == "" {
		program = filepath.Join(work, "govax")
		fmt.Println("look: building govax")

		build := exec.Command("go", "build", "-o", program, "github.com/tucats/govax/cmd/govax")
		build.Stdout, build.Stderr = os.Stdout, os.Stderr

		if err := build.Run(); err != nil {
			return fmt.Errorf("building govax: %w", err)
		}
	}

	home := filepath.Join(work, "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}

	password, err := newPassword()
	if err != nil {
		return err
	}

	fmt.Println("look: making the system")

	if err := makeSystem(program, home, password, log); err != nil {
		return err
	}

	sys, err := startSystem(program, home, log)
	if err != nil {
		return err
	}

	defer sys.stop()

	b, err := browsertest.Start(browsertest.Options{Width: cfg.width, Height: cfg.height, Visible: cfg.visible})
	if err != nil {
		return err
	}

	defer func() { _ = b.Close() }()

	s := &session{b: b, out: cfg.out, password: password, log: log}

	defer s.report()

	fmt.Printf("look: %s at %s\n", b.Name(), sys.url)

	if err := b.Open(sys.url); err != nil {
		return err
	}

	if err := s.waitConnected(); err != nil {
		return err
	}

	if cfg.terminalScript != nil {
		return s.runTerminalScript(cfg.terminalScript, cfg.scriptName)
	}

	for _, st := range script {
		if err := s.do(st); err != nil {
			return fmt.Errorf("line %d, %s: %w", st.line, st.verb, err)
		}
	}

	return nil
}

// logBuffer collects the session's record, from several goroutines.
type logBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.b.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.b.String()
}

func (l *logBuffer) printf(format string, args ...any) {
	_, _ = fmt.Fprintf(l, format, args...)
}

// newPassword is a password for SYSTEM: LOOK and eight random digits,
// within VMS's rules (8 to 32 letters, digits, $, and _).
func newPassword() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(100_000_000))
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("LOOK%08d", n.Int64()), nil
}

// makeSystem runs govax once, single-user, its console a pipe, to make
// the system and give SYSTEM a password that isn't expired. A multiuser
// govax's console must be a terminal, and a headless one has none.
func makeSystem(program, home, password string, log *logBuffer) error {
	cmd := exec.Command(program)
	cmd.Env = append(os.Environ(), "HOME="+home)
	cmd.Stdin = strings.NewReader("RUN SYS$SYSTEM:AUTHORIZE\nMODIFY SYSTEM/PASSWORD=" + password +
		"/NOPWDEXPIRED\nEXIT\nLOGOUT\n")
	cmd.Stdout, cmd.Stderr = log, log

	log.printf("--- making the system\n")

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("making the system: %w (session.txt has its output)", err)
	}

	if !strings.Contains(log.String(), "%UAF-I-MDFYMSG") {
		return errors.New("making the system: AUTHORIZE didn't give SYSTEM a password (session.txt has its output)")
	}

	return nil
}

// system is the govax under the browser.
type system struct {
	cmd    *exec.Cmd
	url    string
	exited chan struct{}
}

// listening is govax's line naming its web listener's URL.
var listening = regexp.MustCompile(`listening for web logins at (\S+)`)

// startSystem starts govax headless with a web listener at a free port
// on the loopback, and waits for it to listen.
func startSystem(program, home string, log *logBuffer) (*system, error) {
	port, err := freePort()
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(program, "--multiuser", "--web", fmt.Sprintf("127.0.0.1:%d", port), "--headless")
	cmd.Env = append(os.Environ(), "HOME="+home)
	cmd.Stderr = log

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}

	log.printf("--- the system\n")

	if err := cmd.Start(); err != nil {
		return nil, err
	}

	sys := &system{cmd: cmd, exited: make(chan struct{})}
	found := make(chan string, 1)

	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			log.printf("%s\n", sc.Text())

			if m := listening.FindStringSubmatch(sc.Text()); m != nil {
				select {
				case found <- m[1]:
				default:
				}
			}
		}

		_, _ = io.Copy(log, stdout)
		_ = cmd.Wait()
		close(sys.exited)
	}()

	select {
	case sys.url = <-found:
		return sys, nil
	case <-sys.exited:
		return nil, errors.New("govax ended as it started (session.txt has its output)")
	case <-time.After(2 * time.Minute):
		sys.stop()

		return nil, errors.New("govax didn't start listening in 2 minutes")
	}
}

// freePort is a port nothing on the loopback listens at just now.
func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}

	defer l.Close()

	return l.Addr().(*net.TCPAddr).Port, nil
}

// stop shuts govax down as a signal does, and kills it if it doesn't go.
func (sys *system) stop() {
	// Windows has no SIGTERM to send: a kill there.
	if err := sys.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		_ = sys.cmd.Process.Kill()
	}

	select {
	case <-sys.exited:
	case <-time.After(30 * time.Second):
		_ = sys.cmd.Process.Kill()
		<-sys.exited
	}
}

// session is the script's run at the browser.
type session struct {
	b        browsertest.Browser
	out      string
	password string
	log      *logBuffer
	shots    int

	// received is everything the page has received so far.
	received []byte
}

// defaultWait is how long WAIT, LOGIN, and DCL wait.
const defaultWait = 10 * time.Second

// do runs one statement.
func (s *session) do(st statement) error {
	switch st.verb {
	case "LOGIN":
		user := "SYSTEM"
		if len(st.args) > 0 {
			user = st.args[0]
		}

		return s.login(user)

	case "TYPE":
		return s.b.Type(st.args[0])

	case "KEY":
		for _, name := range st.args {
			if err := s.b.Key(name); err != nil {
				return err
			}
		}

		return nil

	case "DCL":
		prompts := s.count("$ ")

		if err := s.b.Type(st.args[0] + "\r"); err != nil {
			return err
		}

		return s.waitReceived("$ ", prompts+1, defaultWait)

	case "WAIT":
		wait := defaultWait

		if len(st.args) > 1 {
			secs, err := strconv.ParseFloat(st.args[1], 64)
			if err != nil {
				return err
			}

			wait = time.Duration(secs * float64(time.Second))
		}

		return s.waitScreen(st.args[0], wait)

	case "PAUSE":
		ms, err := strconv.Atoi(st.args[0])
		if err != nil {
			return err
		}

		time.Sleep(time.Duration(ms) * time.Millisecond)

		return nil

	case "SIZE":
		w, err1 := strconv.Atoi(st.args[0])
		h, err2 := strconv.Atoi(st.args[1])

		if err := errors.Join(err1, err2); err != nil {
			return err
		}

		return s.resize(w, h)

	case "SHOT":
		return s.shot(st.args[0])

	case "CLICK":
		js := fmt.Sprintf(`(() => { const e = document.querySelector(%q); if (e === null) { throw new Error("no element " + %q); } e.click(); })()`,
			st.args[0], st.args[0])

		return s.b.Evaluate(js, nil)

	case "SCROLL":
		lines, err := strconv.Atoi(st.args[0])
		if err != nil {
			return err
		}

		// A wheel turned toward the person (deltaY negative) is back.
		js := fmt.Sprintf(`document.querySelector("#area").dispatchEvent(
			new WheelEvent("wheel", {deltaY: %d, deltaMode: 1, bubbles: true, cancelable: true}))`, -lines)

		return s.b.Evaluate(js, nil)

	case "LOGOUT":
		if err := s.b.Type("LOGOUT\r"); err != nil {
			return err
		}

		return s.waitFor(defaultWait, "the session's end", func() (bool, error) {
			state, err := s.connection()

			return state == "loggedout" || state == "closed", err
		})
	}

	return fmt.Errorf("no statement %s", st.verb)
}

// login answers the login dialog.
func (s *session) login(user string) error {
	usernames, passwords, prompts := s.count("Username: "), s.count("Password: "), s.count("$ ")

	if err := s.b.Key("RETURN"); err != nil {
		return err
	}

	if err := s.waitReceived("Username: ", usernames+1, defaultWait); err != nil {
		return err
	}

	if err := s.b.Type(user + "\r"); err != nil {
		return err
	}

	if err := s.waitReceived("Password: ", passwords+1, defaultWait); err != nil {
		return err
	}

	password := s.password
	if !strings.EqualFold(user, "SYSTEM") {
		password = os.Getenv("GOVAX_LOOK_PASSWORD")
	}

	if err := s.b.Type(password + "\r"); err != nil {
		return err
	}

	return s.waitReceived("$ ", prompts+1, 30*time.Second)
}

// pull adds what the page has received since the last pull.
func (s *session) pull() error {
	var r struct {
		Data string `json:"data"`
		End  int    `json:"end"`
	}

	if err := s.b.Evaluate(fmt.Sprintf("govaxTerminal.received(%d)", len(s.received)), &r); err != nil {
		return err
	}

	for _, c := range r.Data {
		s.received = append(s.received, byte(c))
	}

	return nil
}

// count is how many times text is in what the page has received.
func (s *session) count(text string) int {
	_ = s.pull()

	return strings.Count(string(s.received), text)
}

// waitFor waits for cond, polling.
func (s *session) waitFor(timeout time.Duration, what string, cond func() (bool, error)) error {
	deadline := time.Now().Add(timeout)

	for {
		ok, err := cond()
		if err != nil || ok {
			return err
		}

		if time.Now().After(deadline) {
			return fmt.Errorf("no %s in %s", what, timeout)
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// waitReceived waits until text has been received n times.
func (s *session) waitReceived(text string, n int, timeout time.Duration) error {
	return s.waitFor(timeout, strconv.Quote(text), func() (bool, error) {
		if err := s.pull(); err != nil {
			return false, err
		}

		return strings.Count(string(s.received), text) >= n, nil
	})
}

// waitScreen waits until text is on the screen.
func (s *session) waitScreen(text string, timeout time.Duration) error {
	return s.waitFor(timeout, strconv.Quote(text)+" on the screen", func() (bool, error) {
		var p string
		err := s.b.Evaluate("govaxTerminal.picture()", &p)

		return strings.Contains(p, text), err
	})
}

// waitConnected waits for the page's WebSocket to open.
func (s *session) waitConnected() error {
	return s.waitFor(defaultWait, "connection", func() (bool, error) {
		state, err := s.connection()

		return state == "connected", err
	})
}

func (s *session) connection() (string, error) {
	var state string
	err := s.b.Evaluate("govaxTerminal.connection()", &state)

	return state, err
}

// resize resizes the window and waits for the screen to follow.
func (s *session) resize(width, height int) error {
	var before [2]int
	if err := s.b.Evaluate("govaxTerminal.size()", &before); err != nil {
		return err
	}

	if err := s.b.Resize(width, height); err != nil {
		return err
	}

	// The page follows the window after a moment's quiet (main.js's
	// RESIZE_DELAY_MS); a window that fits as many cells as before
	// leaves the screen as it is, so no change in a second is no error.
	err := s.waitFor(time.Second, "new screen size", func() (bool, error) {
		var now [2]int
		err := s.b.Evaluate("govaxTerminal.size()", &now)

		return now != before, err
	})
	if err != nil && strings.HasPrefix(err.Error(), "no new screen size") {
		return nil
	}

	return err
}

// shot saves a screenshot and the screen's text.
func (s *session) shot(name string) error {
	if err := s.b.Evaluate("govaxTerminal.drawn()", nil); err != nil {
		return err
	}

	png, err := s.b.Screenshot()
	if err != nil {
		return err
	}

	var picture string
	if err := s.b.Evaluate("govaxTerminal.picture()", &picture); err != nil {
		return err
	}

	s.shots++
	base := filepath.Join(s.out, fmt.Sprintf("%02d-%s", s.shots, name))

	if err := os.WriteFile(base+".png", png, 0o644); err != nil {
		return err
	}

	if err := os.WriteFile(base+".txt", []byte(picture+"\n"), 0o644); err != nil {
		return err
	}

	fmt.Printf("look: %s.png\n", base)

	return nil
}

// report adds the bytes received and the page's errors to the log.
func (s *session) report() {
	_ = s.pull()

	s.log.printf("--- the bytes the page received\n%s\n", strconv.Quote(string(s.received)))

	errs := s.b.Errors()
	s.log.printf("--- the page's errors: %d\n", len(errs))

	for _, e := range errs {
		s.log.printf("%s\n", e)
		fmt.Printf("look: the page's error: %s\n", e)
	}
}

// loadTerminalScript loads the terminal script at path by the library's
// web-govax connection: its INCLUDEs found beside it and in the library,
// its LOGIN the connection's login dialog.
func loadTerminalScript(path string) (*termscript.Script, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	cf, ok := termscript.LibraryConnection("web-govax")
	if !ok {
		return nil, errors.New("the script library has no web-govax connection")
	}

	sc, err := termscript.ParseWith(path, string(src), termscript.LoadOptions{Connection: cf})
	if err != nil {
		var se *termscript.SyntaxError
		if errors.As(err, &se) && se.Reason != "" {
			return nil, fmt.Errorf("%w: %s", err, se.Reason)
		}

		return nil, err
	}

	return sc, nil
}

// lookPasswords are the passwords a terminal script's TYPE PASSWORD
// types: SYSTEM's the one look gave it, any other account's
// GOVAX_LOOK_PASSWORD's.
type lookPasswords struct{ system string }

func (p lookPasswords) Use(account string, fn func(plain []byte)) error {
	pw := p.system
	if !strings.EqualFold(account, "SYSTEM") {
		pw = os.Getenv("GOVAX_LOOK_PASSWORD")
		if pw == "" {
			return fmt.Errorf("no password for %s: set GOVAX_LOOK_PASSWORD", account)
		}
	}

	plain := []byte(pw)
	fn(plain)
	clear(plain)

	return nil
}

// runTerminalScript runs a terminal script at the page, by
// browsertest's Terminal, and leaves its capture and a last screenshot.
func (s *session) runTerminalScript(sc *termscript.Script, name string) error {
	term, err := browsertest.NewTerminal(s.b, nil)
	if err != nil {
		return err
	}

	var size [2]int
	if err := s.b.Evaluate("govaxTerminal.size()", &size); err != nil {
		return err
	}

	sess := termscript.NewSession(term, termscript.Options{
		Name: name, Columns: size[0], Rows: size[1], Passwords: lookPasswords{system: s.password},
	})

	sc.Run(sess)

	r := sess.Finish()

	capture := filepath.Join(s.out, strings.TrimSuffix(name, filepath.Ext(name))+".capture")
	if err := os.WriteFile(capture, []byte(r.Capture), 0o644); err != nil {
		return err
	}

	fmt.Printf("look: %s\n", capture)

	if err := s.shot("end"); err != nil {
		return err
	}

	if err := term.Err(); err != nil {
		return fmt.Errorf("the browser: %w", err)
	}

	if !r.OK() {
		return fmt.Errorf("the script failed: %d failures, the first at line %d: %s",
			len(r.Failures), r.Failures[0].Line, r.Failures[0].Reason)
	}

	return nil
}
