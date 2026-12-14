package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/tucats/gopackages/app-cli/cli"
	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/credential"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/vmserrors"
	"golang.org/x/term"
)

// Terminal scripts on the command line (docs/planning/PHASE-165 -
// terminal scripts.md, Decision 11). `govax --script DEMO.script` boots
// govax as usual, but the console's line is a virtual VT100
// (corevms.DrivenVirtualLine), not the host's terminal, and the script
// is typed at it by internal/termscript's engine, on a goroutine of its
// own, while process 1's reading loop runs the session as it would for
// someone at a terminal. Every byte the line is sent, from the boot's
// first, goes to the capture, --script-output (DEMO.out by default).
//
// The operator's view: when standard output is a terminal, the session's
// output is copied to it unchanged, and the SAY and PAUSE texts and the
// failures go to standard error, each on a line of its own; at a terminal
// standard input is raw, Ctrl/C stops the script and Return answers a
// PAUSE. When standard output isn't a terminal, only the SAY texts, the
// failures, and the closing SCRIPTEND line are written, there.
//
// govax exits with status 0 when nothing in the script failed, and 1
// otherwise (a syntax error included, before anything boots).

// scriptOptions are --script and --script-output, and the cases chosen:
// --script-case, --script-from, and --script-rerun (docs/planning/
// PHASE-176 - script language.md, Decision 6).
var scriptOptions struct {
	file, output string
	choice       caseChoice

	// connection is the script subcommand's connection when it is one by
	// TRANSPORT GOVAX (hostscript.go), which boots govax as --script
	// does; nil for --script itself, the built-in govax connection.
	connection *termscript.ConnectionFile

	// prepared is a run made ready already, which the boot runs as
	// --script's: `govax probe`'s through a connection by TRANSPORT
	// GOVAX (proberun.go).
	prepared *scriptRun
}

// A caseChoice is a script's cases as the command line chooses them:
// --case, --from, and --rerun (the script subcommand's), or their
// --script-... forms.
type caseChoice struct {
	cases, from, rerun string
}

// scriptCaseOption, scriptFromOption, and scriptRerunOption are
// --script's choice of cases.
var (
	scriptCaseOption = cli.Option{
		LongName:             "script-case",
		Description:          "Run only these cases of --script's script: ids and ranges, such as R01,R07,P01-P03",
		ParameterDescription: "cases",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			scriptOptions.choice.cases, _ = c.String("script-case")

			return nil
		},
	}
	scriptFromOption = cli.Option{
		LongName:             "script-from",
		Description:          "Run --script's script from this case on",
		ParameterDescription: "case",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			scriptOptions.choice.from, _ = c.String("script-from")

			return nil
		},
	}
	scriptRerunOption = cli.Option{
		LongName:             "script-rerun",
		Description:          "Run the cases of --script's script that this earlier capture doesn't record as passed",
		ParameterDescription: "capture",
		OptionType:           cli.StringType,
		Action: func(c *cli.Context) error {
			scriptOptions.choice.rerun, _ = c.String("script-rerun")

			return nil
		},
	}
)

// given says whether any case is chosen.
func (ch caseChoice) given() bool { return ch != caseChoice{} }

// selection reads the choice into a termscript.Selection: --rerun's
// capture is read for the cases it records as passed.
func (ch caseChoice) selection() (termscript.Selection, error) {
	sel := termscript.Selection{Cases: ch.cases, From: ch.from}

	if ch.rerun != "" {
		data, err := os.ReadFile(ch.rerun)
		if err != nil {
			return sel, fmt.Errorf("the capture %s can't be read", rms.QuoteHost(ch.rerun))
		}

		sel.Passed = termscript.PassedCases(string(data))
	}

	return sel, nil
}

// choose applies the choice to sc, showing why when it can't be made.
func (ch caseChoice) choose(name string, sc *termscript.Script) error {
	if !ch.given() {
		return nil
	}

	sel, err := ch.selection()
	if err != nil {
		return scriptFailure(err)
	}

	if err := sc.Select(sel); err != nil {
		return scriptFailure(vmserrors.Wrap(vmserrors.GOVAX_SCRIPTSEL, vmserrors.Reason(err.Error()), name))
	}

	return nil
}

// scriptOption is --script's entry in the grammar.
var scriptOption = cli.Option{
	LongName:             "script",
	Description:          "Run a terminal script at the console, writing everything it is sent to a capture",
	ParameterDescription: "file",
	OptionType:           cli.StringType,
	Action: func(c *cli.Context) error {
		scriptOptions.file, _ = c.String("script")

		return nil
	},
}

// scriptOutputOption is --script-output's entry in the grammar.
var scriptOutputOption = cli.Option{
	LongName:             "script-output",
	Description:          "The capture of --script (default the script's name with the type .out)",
	ParameterDescription: "file",
	OptionType:           cli.StringType,
	Action: func(c *cli.Context) error {
		scriptOptions.output, _ = c.String("script-output")

		return nil
	},
}

// scriptMessages is where a script's messages before the boot go (a
// syntax error, an option it can't be used with): standard error, or a
// test's writer.
var scriptMessages io.Writer = os.Stderr

// scriptTerminalWidth and scriptTerminalRows are the virtual VT100's
// size.
const (
	scriptTerminalWidth = 80
	scriptTerminalRows  = 24
)

// scriptRun is one --script run: the script, the console's virtual line
// and the engine's view of it, the capture, and the operator.
type scriptRun struct {
	name   string
	script *termscript.Script
	line   *corevms.DrivenVirtualLine // --script's console line
	term   *corevms.ScriptTerminal
	out    *console.TerminalOutput
	host   *termscript.HostTerminal // the script subcommand's program

	captureFile *os.File
	capture     *bufio.Writer

	// runs, when set, carries out the run in place of the script's Run
	// (a probe run's, proberun.go); closeCapture, when set, closes the
	// capture in place of captureFile; and ended, when set, reports the
	// run's end in place of SCRIPTEND, once the session is over and the
	// operator's terminal put back.
	runs         func(*termscript.Session) *termscript.Result
	closeCapture func() error
	ended        func(*termscript.Result) error

	// report is where the operator's messages go, and watch, when set,
	// the copy of the session's output (standard output at a terminal).
	report io.Writer
	watch  io.Writer
	crlf   bool // report is a raw terminal: lines end with CR LF

	// ctx stops the script's statements (the operator's first stop), and
	// abort its CLEANUP and the connection's DISCONNECT too (the second);
	// stops counts the stops (stop).
	ctx         context.Context
	cancel      context.CancelFunc
	abort       context.Context
	cancelAbort context.CancelFunc
	stops       atomic.Int32

	// answers has a value for each Return the operator presses (a
	// PAUSE's answer); nil when no one can answer.
	answers chan struct{}

	// interact, while INTERACT holds, takes the operator's keys for the
	// session; Ctrl/\ closes it. interactMu guards it.
	interact   chan []byte
	interactMu sync.Mutex

	restoreInput func()
	result       chan *termscript.Result

	// passwords holds the passwords the script's login dialogs type,
	// asked for before the run (docs/planning/PHASE-177 - connections.md,
	// Decision 5); nil when it types none. sharedPasswords says they are
	// the caller's, which forgets them, not the run's (a probe run's
	// sessions share them).
	passwords       *credential.Store
	sharedPasswords bool

	// finished and finishErr make finish's work happen once: run calls it
	// at the session's end, and a deferred call covers an early return.
	finished  sync.Once
	finishErr error
}

// prepareScript reads and checks --script's file before anything boots,
// and makes the console's virtual line and the capture. hostOut is
// govax's standard output (or a test's writer). It returns nil when
// --script wasn't given, and an error whose message has been shown
// (vmserrors.MessageInhibited) when the script can't be run.
func prepareScript(args []string, hostOut io.Writer) (*scriptRun, error) {
	if r := scriptOptions.prepared; r != nil {
		r.line = corevms.NewDrivenVirtualLine("vt100", scriptTerminalWidth, scriptTerminalRows)
		r.term = corevms.NewScriptTerminal(nil, r.line)
		r.out = console.NewTerminalOutput(r.line)

		return r, nil
	}

	if scriptOptions.file == "" {
		switch {
		case scriptOptions.output != "":
			return nil, scriptFailure(errors.New("--script-output is for --script: give --script too"))
		case scriptOptions.choice.given():
			return nil, scriptFailure(errors.New("--script-case, --script-from, and --script-rerun are for --script: give --script too"))
		}

		return nil, nil
	}

	switch {
	case multiuser.set || multiuser.headless:
		return nil, scriptFailure(vmserrors.New(vmserrors.GOVAX_SCRIPTOPT, "--multiuser"))
	case len(args) > 0:
		return nil, scriptFailure(vmserrors.New(vmserrors.GOVAX_SCRIPTOPT, "a command or a subcommand"))
	}

	target := termscript.TargetGovax
	if scriptOptions.connection != nil {
		target = "" // the connection's
	}

	r, err := loadScript(scriptOptions.file, scriptOptions.output, target, scriptOptions.choice, scriptOptions.connection, hostOut)
	if err != nil {
		return nil, err
	}

	r.line = corevms.NewDrivenVirtualLine("vt100", scriptTerminalWidth, scriptTerminalRows)
	r.term = corevms.NewScriptTerminal(nil, r.line)
	r.out = console.NewTerminalOutput(r.line)

	return r, nil
}

// loadScript reads and parses the script, chooses its cases, creates its
// capture (output, or the script's name with the type .out), and sets up
// the operator's view. It is --script's and the script subcommand's.
// target is what IF TARGET tests (termscript.TargetGovax or TargetVMS,
// or "" for the connection's), and cf the connection, nil for none.
// hostOut is govax's standard output (or a test's writer).
func loadScript(name, output, target string, choice caseChoice, cf *termscript.ConnectionFile, hostOut io.Writer) (*scriptRun, error) {
	sc, err := parseScriptFile(name, target, cf)
	if err != nil {
		return nil, err
	}

	if err := choice.choose(name, sc); err != nil {
		return nil, err
	}

	// The passwords are asked for before anything starts, so a run no one
	// can give them to is refused with nothing done.
	passwords, err := askPasswords(name, sc)
	if err != nil {
		return nil, err
	}

	if output == "" {
		output = defaultCaptureName(name)
	}

	f, err := os.Create(output)
	if err != nil {
		if passwords != nil {
			passwords.Forget()
		}

		return nil, scriptFailure(fmt.Errorf("the capture %s can't be written", rms.QuoteHost(output)))
	}

	ctx, cancel := context.WithCancel(context.Background())
	abort, cancelAbort := context.WithCancel(context.Background())

	r := &scriptRun{
		name:        name,
		script:      sc,
		captureFile: f,
		capture:     bufio.NewWriter(f),
		report:      hostOut,
		ctx:         ctx,
		cancel:      cancel,
		abort:       abort,
		cancelAbort: cancelAbort,
		result:      make(chan *termscript.Result, 1),
		passwords:   passwords,
	}

	r.watchOperator()

	return r, nil
}

// watchOperator sets up the operator's view of a run reporting to
// standard output: at a terminal the operator watches the session, and
// the messages go to standard error.
func (r *scriptRun) watchOperator() {
	if report := operatorWriter(r.report); report != r.report {
		r.watch = os.Stdout
		r.report = report
		r.crlf = true
	}
}

// operatorWriter is where a run reporting to hostOut writes the
// operator's messages: standard error when hostOut is standard output at
// a terminal (which shows the session), and hostOut otherwise.
func operatorWriter(hostOut io.Writer) io.Writer {
	if hostOut == io.Writer(os.Stdout) && term.IsTerminal(int(os.Stdout.Fd())) {
		return os.Stderr
	}

	return hostOut
}

// parseScriptFile reads and loads a script for a run or --check, with its
// connection cf (nil for none), showing a syntax error as SCRIPTSYNTAX
// with its reason.
func parseScriptFile(name, target string, cf *termscript.ConnectionFile) (*termscript.Script, error) {
	src, err := os.ReadFile(name)
	if err != nil {
		return nil, scriptFailure(fmt.Errorf("the script %s can't be read", rms.QuoteHost(name)))
	}

	return parseScriptText(name, string(src), target, cf)
}

// parseScriptText is parseScriptFile for a script's text. A run at
// govax's console (target GOVAX with no connection, or a connection,
// which uses it only if it is by TRANSPORT GOVAX) has the console's
// account, which LOGIN finds logged in (docs/planning/PHASE-177 -
// connections.md, Decision 7).
func parseScriptText(name, src, target string, cf *termscript.ConnectionFile) (*termscript.Script, error) {
	console := ""
	if cf != nil || target == termscript.TargetGovax {
		console = loginAccount()
	}

	sc, err := termscript.ParseWith(name, src, termscript.LoadOptions{Target: target, Columns: scriptTerminalWidth,
		Connection: cf, Console: console})
	if err != nil {
		var se *termscript.SyntaxError
		if errors.As(err, &se) {
			return nil, scriptFailure(vmserrors.Wrap(vmserrors.GOVAX_SCRIPTSYNTAX, vmserrors.Reason(se.Reason), se.Script, se.Line))
		}

		var re *termscript.RequirementError
		if errors.As(err, &re) {
			return nil, scriptFailure(vmserrors.Wrap(vmserrors.GOVAX_SCRIPTREQ, vmserrors.Reason(re.Reason), re.Script, re.Line))
		}

		return nil, scriptFailure(err)
	}

	return sc, nil
}

// defaultCaptureName is --script-output's default: the script's name with
// its type replaced by .out, or .out added if it has none.
func defaultCaptureName(name string) string {
	ext := filepath.Ext(name)
	if ext == "" || strings.ContainsAny(ext, `/\`) {
		return name + ".out"
	}

	return strings.TrimSuffix(name, ext) + ".out"
}

// scriptFailure shows err's message on scriptMessages and returns it with
// its message marked as shown, for exit status 1.
func scriptFailure(err error) error {
	text := err.Error()
	if vmserrors.IsMessage(err) {
		text = "%" + text
	} else {
		text = "govax: " + text
	}

	fmt.Fprintln(scriptMessages, text)

	return vmserrors.InhibitMessage(err)
}

// bind gives c the virtual line as process 1's terminal, and its output.
func (r *scriptRun) bind(c *console.Console) {
	c.HostLine = r.line
	r.out.Bind(c)
}

// start begins the script, on a goroutine of its own, and, at a terminal,
// reads the operator's keys. The session's output is taken from the
// line's first byte, so the capture holds the boot.
func (r *scriptRun) start() { r.startWith(r.term) }

// startWith begins the script on t, as start describes.
func (r *scriptRun) startWith(t termscript.Terminal) {
	r.readOperator()

	opts := termscript.Options{
		Name:     r.name,
		Columns:  scriptTerminalWidth,
		Rows:     scriptTerminalRows,
		Capture:  r.capture,
		Watch:    r.watch,
		Operator: scriptOperator{r},
		Context:  r.ctx,
		Abort:    r.abort,
	}

	if r.passwords != nil {
		opts.Passwords = r.passwords
	}

	sess := termscript.NewSession(t, opts)

	run := r.runs
	if run == nil {
		run = r.script.Run
	}

	go func() {
		res := run(sess)

		// A session still going when the script ends is hung up, as a
		// modem's drop would end it, which ends the console's loop.
		if !t.Ended() {
			t.HangUp()
		}

		r.result <- res
	}()
}

// attach tells the engine which System and Terminal drive the line, once
// the console has booted (STARTUP.COM's INITIALIZE/MEMORY makes new
// ones), so WAIT INPUT can be met.
func (r *scriptRun) attach(c *console.Console) {
	if c.RTL != nil {
		r.term.Attach(c.RTL.System, c.RTL.Terminal())
	}
}

// finish waits for the script once the session is over, writes the
// capture and SCRIPTEND, and returns nil when nothing failed, or an error
// whose message has been shown, for exit status 1.
func (r *scriptRun) finish() error {
	r.finished.Do(func() { r.finishErr = r.end() })

	return r.finishErr
}

// end is finish's work.
func (r *scriptRun) end() error {
	if r.term != nil {
		r.term.End()
	}

	res := <-r.result

	if r.term != nil {
		r.term.Close()
	}

	// A host program, hung up when the script ended, has ended or been
	// killed: its pseudo-terminal is closed.
	if r.host != nil {
		_ = r.host.Close()
	}

	r.cancel()
	r.cancelAbort()

	if r.passwords != nil && !r.sharedPasswords {
		r.passwords.Forget()
	}

	if r.restoreInput != nil {
		r.restoreInput()
	}

	// The operator's terminal, which watched the session, is put back
	// in the modes a program may have left it in (Decision 9).
	if r.watch != nil {
		_, _ = io.WriteString(r.watch, terminalReset)
	}

	_ = r.capture.Flush()

	switch {
	case r.closeCapture != nil:
		_ = r.closeCapture()
	case r.captureFile != nil:
		if err := r.captureFile.Close(); err != nil {
			r.say("govax: the capture " + rms.QuoteHost(r.captureFile.Name()) + " can't be written")
		}
	}

	if r.ended != nil {
		return r.ended(res)
	}

	failures := "1 failure"
	if n := len(res.Failures); n != 1 {
		failures = fmt.Sprintf("%d failures", n)
	}

	end := vmserrors.New(vmserrors.GOVAX_SCRIPTEND, r.name, failures)

	// A script with cases says how they went on the line after.
	if counts := termscript.CaseCounts(res.Cases); counts != "" {
		end = vmserrors.Wrap(vmserrors.GOVAX_SCRIPTEND, vmserrors.New(vmserrors.GOVAX_SCRIPTCASES, counts), r.name, failures)
	}

	r.say("%" + end.Error())

	if !res.OK() {
		return vmserrors.InhibitMessage(errors.New("the script failed"))
	}

	return nil
}

// say writes text to the operator on a line of its own.
func (r *scriptRun) say(text string) {
	if r.crlf {
		text = "\r\n" + strings.ReplaceAll(text, "\n", "\r\n") + "\r\n"
	} else {
		text += "\n"
	}

	_, _ = io.WriteString(r.report, text)
}

// terminalReset puts a terminal back as a program may have left it:
// the keypad numeric (ESC >), the cursor keys' normal mode (ESC [?1l),
// the scrolling region the whole screen (ESC [r), and no character
// attributes (ESC [m).
const terminalReset = "\x1b>\x1b[?1l\x1b[r\x1b[m"

// stop is the operator's stop: Ctrl/C, or a signal the run takes as one.
// The first ends the script's statements, and its CLEANUP and the
// connection's DISCONNECT then run; the second stops them too, and the
// run hangs up (docs/planning/PHASE-177 - connections.md, Decision 9).
func (r *scriptRun) stop() {
	if r.stops.Add(1) == 1 {
		r.cancel()

		return
	}

	r.cancelAbort()
}

// readOperator reads the operator's keys when standard input is a
// terminal, raw: Ctrl/C stops the script (stop), Return answers a PAUSE. Other
// keys are ignored; the session gets none of them.
func (r *scriptRun) readOperator() {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return
	}

	state, err := term.MakeRaw(fd)
	if err != nil {
		return
	}

	var once sync.Once

	r.restoreInput = func() { once.Do(func() { _ = term.Restore(fd, state) }) }
	r.answers = make(chan struct{}, 1)

	go func() {
		buf := make([]byte, 64)

		for {
			n, err := os.Stdin.Read(buf)
			if err != nil {
				return
			}

			if r.forward(buf[:n]) {
				continue
			}

			for _, b := range buf[:n] {
				switch b {
				case 0x03:
					r.stop()
				case '\r', '\n':
					select {
					case r.answers <- struct{}{}:
					default:
					}
				}
			}
		}
	}()
}

// forward gives the operator's keys to the session while INTERACT
// holds, Ctrl/C among them, as at any terminal; Ctrl/\ hands the keyboard
// back, and the keys after it in the same read are dropped. It reports
// whether INTERACT held.
func (r *scriptRun) forward(keys []byte) bool {
	r.interactMu.Lock()
	ch := r.interact

	if ch == nil {
		r.interactMu.Unlock()

		return false
	}

	end := bytes.IndexByte(keys, 0x1c)
	if end >= 0 {
		keys = keys[:end]
		r.interact = nil
	}

	r.interactMu.Unlock()

	if len(keys) > 0 {
		ch <- bytes.Clone(keys)
	}

	if end >= 0 {
		close(ch)
	}

	return true
}

// scriptOperator is the engine's Operator: the person at govax's terminal,
// or the log of a run with no one there.
type scriptOperator struct{ r *scriptRun }

func (o scriptOperator) Say(text string) { o.r.say(text) }

// Pause shows text and waits for Return, when someone can answer.
func (o scriptOperator) Pause(text string) bool {
	if o.r.answers == nil {
		o.r.say(text)

		return false
	}

	o.r.say(text + " (press Return to go on)")

	// A Return pressed before the pause doesn't answer it.
	select {
	case <-o.r.answers:
	default:
	}

	select {
	case <-o.r.answers:
	case <-o.r.ctx.Done():
	}

	return true
}

// Interact hands the operator the keyboard (INTERACT), when someone is
// at one: their keys go to the session until they press Ctrl/\.
func (o scriptOperator) Interact(text string) (<-chan []byte, bool) {
	if o.r.answers == nil {
		return nil, false
	}

	o.r.say(text + " (the keyboard is the session's: press Ctrl/\\ to hand it back)")

	ch := make(chan []byte, 64)

	o.r.interactMu.Lock()
	o.r.interact = ch
	o.r.interactMu.Unlock()

	return ch, true
}

// EndInteract takes the keyboard back when the session ends during an
// INTERACT (termscript.InteractEnder): its keys would go nowhere, and the
// operator would otherwise have to press Ctrl/\ before Ctrl/C could stop
// the run. The channel isn't closed here: forward may be sending on it.
func (o scriptOperator) EndInteract() {
	o.r.interactMu.Lock()
	held := o.r.interact != nil
	o.r.interact = nil
	o.r.interactMu.Unlock()

	if held {
		o.r.say("the session has ended: the keyboard is govax's again")
	}
}

// Fail shows a failure as SCRIPTFAIL, its reason on a REASON line. A
// failure in the connection's CONNECT or DISCONNECT names its file.
func (o scriptOperator) Fail(f termscript.Failure) {
	name := o.r.name
	if f.File != "" {
		name = f.File
	}

	o.r.say("%" + vmserrors.Wrap(vmserrors.GOVAX_SCRIPTFAIL, vmserrors.Reason(f.Reason), name, f.Line).Error())
}
