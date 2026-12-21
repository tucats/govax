package termscript

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tucats/govax/internal/vtscreen"
)

// This file is the engine: a Session drives one Terminal. Each script
// statement is one of its methods, so a Go test can call them directly
// as well as through Script.Run.
//
// How a byte travels: the session's program sends output to the line;
// the Terminal keeps it all (Output). Whenever the engine looks at the
// session (pump), it takes the bytes it hasn't yet seen and gives each
// to the screen model (vtscreen), to the capture (CaptureWriter), and to
// the operator's terminal, if one is watching. Any reply the screen makes
// (a DA or DSR answer) is typed back at the line at once, as a real
// VT100's would be. The bytes are also kept, whole, for WAIT and EXPECT
// to search.

// DefaultTimeout is how long a WAIT waits before SET TIMEOUT changes it.
const DefaultTimeout = 30 * time.Second

// PollInterval is how often a wait looks at the Terminal again even when
// it hasn't signalled a change.
const PollInterval = 10 * time.Millisecond

// An Operator is the person watching a script run, if there is one. All
// its methods may be left as no-ops for a run with no one watching.
type Operator interface {
	// Say shows a SAY statement's text.
	Say(text string)

	// Pause shows a PAUSE statement's text and waits for the operator to
	// press Return. It returns false at once when there is no one to
	// answer, so the pause is only noted.
	Pause(text string) bool

	// Fail shows a failure.
	Fail(f Failure)
}

// An Interactor is an Operator who can type at the session: INTERACT
// hands them the keyboard. Interact shows text and returns a channel of
// the operator's keys, closed when they hand the keyboard back (Ctrl/\
// under govax); ok is false when there is no one at a keyboard. The keys
// are fed to the session as they come and aren't kept in the capture,
// since they may be a password; their echo is.
type Interactor interface {
	Interact(text string) (keys <-chan []byte, ok bool)
}

// InteractEnder is an Interactor told when the session ends while the
// operator has the keyboard (a VAX shut down, a host program gone): it
// takes the keyboard back, as Ctrl/\ would, and may say so. Without it
// the operator must still hand the keyboard back themselves.
type InteractEnder interface {
	EndInteract()
}

// Options set up a Session. The zero value is a VT100's 80 × 24 screen,
// with the capture kept only in the Result.
type Options struct {
	// Name is the script's name, for the capture's first and last events
	// and the failures' text.
	Name string

	// Columns and Rows are the screen's size (80 and 24 when zero).
	Columns, Rows int

	// Capture, if set, receives the capture as it is written, as well as
	// the Result.
	Capture io.Writer

	// Watch, if set, receives the session's output unchanged, as it
	// arrives: the operator's terminal.
	Watch io.Writer

	// Operator, if set, is shown SAY, PAUSE, and failures.
	Operator Operator

	// Context, if set, stops the script when it is done (Ctrl/C at the
	// operator's terminal): the statement running fails as stopped by the
	// operator, and the script's statements end. CLEANUP and the
	// connection's DISCONNECT still run (ends.go).
	Context context.Context

	// Abort, if set, stops CLEANUP and DISCONNECT when it is done too:
	// the operator's second stop, after which the run hangs up.
	Abort context.Context

	// Passwords, if set, holds the passwords TYPE PASSWORD types
	// (login.go): the accounts Script.Passwords names.
	Passwords Passwords
}

// A Failure is a WAIT or EXPECT that wasn't met, or a statement that
// couldn't be carried out. Line is the script's line, or 0 for a step a
// Go test called directly. Label is set only for a statement in a
// procedure, whose label isn't its line ("40.3", Statement.Label).
type Failure struct {
	Line   int
	Label  string
	Reason string

	// File is the connection file a failed statement of its CONNECT or
	// DISCONNECT block comes from, Line being a line of it; "" for the
	// script's own statements (connection.go).
	File string
}

func (f *Failure) Error() string {
	switch {
	case f.Label != "":
		return fmt.Sprintf("line %s: %s", f.Label, f.Reason)
	case f.Line == 0:
		return f.Reason
	}

	return fmt.Sprintf("line %d: %s", f.Line, f.Reason)
}

// where names a failure's statement for the capture: its label, or line.
func (f *Failure) where() string {
	if f.Label != "" {
		return f.Label
	}

	return strconv.Itoa(f.Line)
}

// stmtLabel is a statement's label, or its line when it has none (a
// Statement a test made itself).
func stmtLabel(st *Statement) string {
	if st.Label != "" {
		return st.Label
	}

	return strconv.Itoa(st.Line)
}

// A Result is what a run leaves behind.
type Result struct {
	Script   string
	Failures []Failure
	Cases    []CaseResult     // the script's cases, in order, with their outcomes (cases.go)
	Stopped  bool             // the operator stopped the script (also among the Failures)
	Capture  string           // the capture's text
	Output   []byte           // every byte the session sent
	Screen   *vtscreen.Screen // the screen at the end
}

// OK reports that nothing failed (a stop by the operator is a failure).
func (r *Result) OK() bool { return len(r.Failures) == 0 }

// A Session drives a Terminal: the state of one run (Decision 8). It is
// used from one goroutine; only Options.Context may be cancelled from
// another.
type Session struct {
	term    Terminal
	opts    Options
	ctx     context.Context
	screen  *vtscreen.Screen
	capture *CaptureWriter
	text    strings.Builder // the capture's text, for the Result

	raw      []byte // every byte of output seen so far
	mark     int    // where the next WAIT "text" or WAIT MATCH starts looking
	typedAt  int    // where output stood when keys were last typed (EXPECT "text")
	groups   [][]byte
	lastOut  time.Time // when output last arrived, or keys were last typed (WAIT QUIET)
	capOn    bool
	capSkip  int    // bytes left out of the capture since CAPTURE OFF
	written  int    // how much of raw the capture has been given (flushTo)
	notes    []note // replies' notes not yet written
	metAt    int    // where in raw the WAIT being tested was met, or -1 (wait)
	finished bool

	timeout     time.Duration
	keyDelay    time.Duration
	failureStop bool

	// traceCalls says the capture notes a call but not the statements of
	// its procedure (SET TRACE CALLS).
	traceCalls bool

	// cases are the outcomes of the script's cases, filled in as Run
	// reaches them.
	cases []CaseResult

	// edtKeyNames says KEY takes EDT's names for the keypad's functions
	// (SET KEYNAMES EDT, edtkeys.go).
	edtKeyNames bool

	// The run-time control flow's state (flow.go): the matches WAIT
	// MATCH's INTO has kept, by name; the watches; a watch whose text has
	// been seen and not yet acted on (pending), and one whose failure has
	// been recorded for the runner to act on (tripped); what runs when
	// the wait in progress isn't met ("" when nothing does, and its
	// failure is a failure); and the arm a WAIT FIRST chose.
	vars    map[string][][]byte
	watches []*watch
	// connWatches are the connection's watches (Connection.Watches),
	// armed when its CONNECT ends and kept until its DISCONNECT starts;
	// dropWatches puts them back among the watches.
	connWatches []*watch
	pending     *watchHit
	tripped     *watch
	otherwise   string
	chosen      int

	failures []Failure
	stopped  bool

	// halted says a connection's WATCH ... HALTED was seen: the target
	// no longer runs, so nothing more is typed at it but the
	// connection's HALTED block (set where the watch trips, cases.go's
	// step).
	halted bool

	// connection is the connection the script runs by (Script.Run), nil
	// when it has none: its forbidden keys are refused (feed).
	connection *Connection

	// loggedIn is the account the session is logged in as, "" when it
	// isn't (login.go); jump, when not -1, is the index a LOGIN or LOGOUT
	// statement has the runner go on at, past its parts that don't run.
	loggedIn string
	jump     int

	// stmt is the statement Run is carrying out, so that the methods can
	// put its line and text in the capture and its failures; nil when a
	// Go test calls the methods directly.
	stmt *Statement
}

// NewSession starts a session on term. Output the Terminal already holds
// is taken at the first statement.
func NewSession(term Terminal, opts Options) *Session {
	if opts.Columns == 0 {
		opts.Columns = 80
	}

	if opts.Rows == 0 {
		opts.Rows = 24
	}

	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}

	s := &Session{
		term:        term,
		opts:        opts,
		ctx:         ctx,
		screen:      vtscreen.New(opts.Columns, opts.Rows),
		lastOut:     time.Now(),
		capOn:       true,
		timeout:     DefaultTimeout,
		failureStop: true,
		vars:        map[string][][]byte{},
		jump:        -1,
	}

	var w io.Writer = &s.text
	if opts.Capture != nil {
		w = io.MultiWriter(&s.text, opts.Capture)
	}

	s.capture = NewCaptureWriter(w)

	return s
}

// ScreenModel is the screen as the session's output has drawn it, for a
// test to read. Call a method that looks at the session first (any
// statement does) to bring it up to date, or Pump.
func (s *Session) ScreenModel() *vtscreen.Screen { return s.screen }

// Raw is every byte of output the session has seen.
func (s *Session) Raw() []byte { return s.raw }

// Failures are the failures so far.
func (s *Session) Failures() []Failure { return s.failures }

// Pump takes the output the Terminal holds that the session hasn't yet
// seen, as every statement does before it acts.
func (s *Session) Pump() {
	out := s.term.Output()
	if len(out) <= len(s.raw) {
		return
	}

	fresh := out[len(s.raw):]
	s.raw = append(s.raw, fresh...)
	s.lastOut = time.Now()

	if s.opts.Watch != nil {
		_, _ = s.opts.Watch.Write(fresh)
	}

	// A byte at a time, so that a reply's note stands in the capture
	// right after the sequence that asked for it. A far end that answers
	// itself (SelfAnswerer) has answered already.
	base := len(s.raw) - len(fresh)
	answered := false

	if a, ok := s.term.(SelfAnswerer); ok {
		answered = a.AnswersItself()
	}

	for i := range fresh {
		_, _ = s.screen.Write(fresh[i : i+1])

		if reply := s.screen.TakeReplies(); len(reply) > 0 {
			s.notes = append(s.notes, note{at: base + i + 1, text: "the terminal answers " + EncodeString(reply)})

			if !answered {
				s.term.Feed(reply)
			}
		}
	}
}

// A note is an event tied to a point in the output: a reply's, written
// in the capture once the output up to at has been.
type note struct {
	at   int
	text string
}

// flushTo writes the output up to raw[n] into the capture (or counts it
// as left out, while CAPTURE OFF holds), with the notes it reaches.
func (s *Session) flushTo(n int) {
	for s.written < n {
		end := n
		if len(s.notes) > 0 && s.notes[0].at < end {
			end = s.notes[0].at
		}

		if s.capOn {
			_, _ = s.capture.Write(s.raw[s.written:end])
		} else {
			s.capSkip += end - s.written
		}

		s.written = end

		for len(s.notes) > 0 && s.notes[0].at <= s.written {
			_ = s.capture.Event(s.notes[0].text)
			s.notes = s.notes[1:]
		}
	}
}

// event writes a "#" line to the capture, after all the output taken.
func (s *Session) event(text string) { s.eventAt(len(s.raw), text) }

// eventAt writes a "#" line to the capture after the output up to
// raw[n]: the rest is written before the next event.
func (s *Session) eventAt(n int, text string) {
	s.flushTo(n)
	_ = s.capture.Event(text)
}

// begin starts a statement: the output so far is taken, and the
// statement is written to the capture after it.
func (s *Session) begin(describe func() string) {
	s.Pump()
	s.noteStatement(len(s.raw), describe)
}

// noteStatement writes the statement in progress into the capture after
// the output up to raw[n]: its line number and text when Run is carrying
// it out, and otherwise as the method describes itself.
func (s *Session) noteStatement(n int, describe func() string) {
	if s.stmt != nil {
		if s.traceCalls && inProcedure(s.stmt.Label) {
			return // a statement in a procedure, under SET TRACE CALLS
		}

		s.eventAt(n, stmtLabel(s.stmt)+" "+s.stmt.Text)
	} else {
		s.eventAt(n, describe())
	}
}

// inProcedure says whether a label is a statement's in a procedure: one
// with a dot after the connection file's name, if it has one
// ("40.3", "simh.connection:12.3"; not "simh.connection:12").
func inProcedure(label string) bool {
	_, after, found := strings.Cut(label, ":")
	if !found {
		after = label
	}

	return strings.Contains(after, ".")
}

// fail records a failure of the statement in progress and returns it.
func (s *Session) fail(reason string) error {
	f := Failure{Reason: reason}
	if s.stmt != nil {
		f.Line, f.Label = stmtPlace(s.stmt)
		f.File = s.stmt.Source
	}

	return s.record(f, len(s.raw))
}

// stmtPlace is a statement's Line and, when its label isn't its line, its
// Label, for a Failure.
func stmtPlace(st *Statement) (line int, label string) {
	if l := stmtLabel(st); l != strconv.Itoa(st.Line) {
		label = l
	}

	return st.Line, label
}

// record records a failure, noting it in the capture after the output up
// to raw[at], and returns it.
func (s *Session) record(f Failure, at int) error {
	s.failures = append(s.failures, f)

	if f.Line != 0 {
		s.eventAt(at, fmt.Sprintf("FAILED at line %s: %s", f.where(), f.Reason))
	} else {
		s.eventAt(at, "FAILED: "+f.Reason)
	}

	if s.opts.Operator != nil {
		s.opts.Operator.Fail(f)
	}

	return &f
}

// Fail records a failure of a check a Go test made itself, with reason,
// as a WAIT's or EXPECT's is recorded: in the Result, the capture, and to
// the operator. It returns the Failure, as an error.
func (s *Session) Fail(reason string) error {
	s.Pump()

	return s.fail(reason)
}

// stop records that the operator stopped the script, as a failure of
// the statement in progress.
func (s *Session) stop() error {
	if !s.stopped {
		s.stopped = true
		_ = s.fail("stopped by the operator")
	}

	return errStopped
}

// errStopped is the error a statement returns when the operator stopped
// the script.
var errStopped = errors.New("stopped by the operator")

// decode reads a string in the notation with the groups, and the matches
// INTO kept, as they stand.
func (s *Session) decode(text string) ([]byte, error) {
	b, err := decode(text, values{groups: s.groups, named: s.vars}, false)
	if err != nil {
		return nil, s.fail(err.Error())
	}

	return b, nil
}

// --- Typing ---

// Send types keys, given as bytes: SEND. An escape sequence is one key,
// so with a key delay it goes in whole.
func (s *Session) Send(keys []byte) error {
	s.begin(func() string { return "SEND \"" + EncodeString(keys) + "\"" })

	return s.feed(splitKeys(keys))
}

// sendNotation is SEND from a script: the string decoded with the
// groups as they stand when it runs.
func (s *Session) sendNotation(text string) error {
	s.begin(nil)

	keys, err := s.decode(text)
	if err != nil {
		return err
	}

	return s.feed(splitKeys(keys))
}

// Type types a line of text and RETURN: TYPE.
func (s *Session) Type(text string) error {
	s.begin(func() string { return "TYPE \"" + EncodeString([]byte(text)) + "\"" })

	return s.typeLine([]byte(text))
}

// typeNotation is TYPE from a script.
func (s *Session) typeNotation(text string) error {
	s.begin(nil)

	line, err := s.decode(text)
	if err != nil {
		return err
	}

	return s.typeLine(line)
}

// typeLine types text, then RETURN as the screen's modes have it.
func (s *Session) typeLine(text []byte) error {
	ret, _ := s.screen.Key("RETURN")

	return s.feed(append(splitKeys(text), ret))
}

// Key types named keys, each as a VT100 in the screen's present modes
// sends it: KEY. A key's modes are looked up when it is pressed, so a
// key that makes the program change modes affects the keys after it once
// the program's output has been taken.
func (s *Session) Key(keys ...KeyPress) error {
	s.begin(func() string {
		words := make([]string, len(keys))
		for i, k := range keys {
			words[i] = k.Name
			if k.Count > 1 {
				words[i] += "*" + strconv.Itoa(k.Count)
			}
		}

		return "KEY " + strings.Join(words, " ")
	})

	var codes [][]byte

	for _, k := range keys {
		for range max(k.Count, 1) {
			for _, name := range s.keyNames(k.Name) {
				if err := s.keyCode(name, &codes); err != nil {
					return err
				}
			}
		}
	}

	return s.feed(codes)
}

// keyCode adds the named VT100 key's code to codes, as the screen's
// modes have it now. BREAK feeds the codes so far, empties them, and
// breaks the line. An EDT name under SET KEYNAMES VT100 says so.
func (s *Session) keyCode(name string, codes *[][]byte) error {
	code, err := s.screen.Key(name)

	switch {
	case errors.Is(err, vtscreen.ErrBreak):
		if err := s.feed(*codes); err != nil {
			return err
		}

		*codes = nil

		b, ok := s.term.(Breaker)
		if !ok {
			return s.fail("the terminal has no BREAK")
		}

		b.Break()

	case err != nil && isEDTKey(name):
		return s.fail(fmt.Sprintf("%s is EDT's name for a key; SET KEYNAMES EDT first", name))

	case err != nil:
		return s.fail(err.Error())

	default:
		*codes = append(*codes, code)
	}

	return nil
}

// SetEDTKeyNames makes KEY take EDT's names for the keypad's functions,
// or not: SET KEYNAMES EDT and SET KEYNAMES VT100 (edtkeys.go).
func (s *Session) SetEDTKeyNames(on bool) {
	s.begin(func() string {
		if on {
			return "SET KEYNAMES EDT"
		}

		return "SET KEYNAMES VT100"
	})
	s.edtKeyNames = on
}

// feed types keys at the line, with the key delay between them, after
// taking the output so far; where output stands then becomes the mark.
func (s *Session) feed(keys [][]byte) error {
	s.Pump()

	if s.term.Ended() {
		return s.fail("the session has ended")
	}

	if fk, ok := s.forbidden(keys); ok {
		return s.fail(fmt.Sprintf("the keys hold %s, which the connection %s forbids (FORBID KEY %s)",
			fk.Name, s.connection.Name, fk.Name))
	}

	return s.feedKeys(keys, false)
}

// feedKeys types keys that feed has checked. With secret, the joined
// copy it makes is cleared once typed (feedSecret).
func (s *Session) feedKeys(keys [][]byte, secret bool) error {
	s.mark = len(s.raw)
	s.typedAt = len(s.raw)
	s.lastOut = time.Now()

	if s.keyDelay == 0 {
		joined := bytes.Join(keys, nil)
		s.term.Feed(joined)

		if secret {
			clear(joined)
		}

		return nil
	}

	for i, k := range keys {
		if i > 0 {
			if err := s.sleep(s.keyDelay); err != nil {
				return err
			}
		}

		s.term.Feed(k)
	}

	return nil
}

// feedSecret types a password and a Return (TYPE PASSWORD, login.go):
// as feed types keys, but not checked against the connection's forbidden
// keys (the password isn't the script's to choose), and with the copy it
// makes cleared. The keys are slices of plain, which the caller clears.
func (s *Session) feedSecret(plain []byte) error {
	s.Pump()

	if s.term.Ended() {
		return s.fail("the session has ended")
	}

	ret, _ := s.screen.Key("RETURN")

	return s.feedKeys(append(splitKeys(plain), ret), true)
}

// forbidden says which key the connection forbids, if any, keys hold.
// The connection's own statements may type any key.
func (s *Session) forbidden(keys [][]byte) (ForbiddenKey, bool) {
	if s.connection == nil || s.stmt != nil && (s.stmt.Source != "" || s.stmt.fromConn) {
		return ForbiddenKey{}, false
	}

	return s.connection.forbids(bytes.Join(keys, nil))
}

// splitKeys cuts bytes into keys: an escape sequence (ESC or the 8-bit
// CSI, to its final character) is one key, and each other byte another.
// The keypad's single-shift forms, ESC O x (and the 8-bit SS3 x) in ANSI
// mode and ESC ? x in VT52 mode, are one key with the character after
// them, as a VT100 sends them.
func splitKeys(b []byte) [][]byte {
	var keys [][]byte

	for i := 0; i < len(b); {
		switch {
		case b[i] == byteESC && i+2 < len(b) && (b[i+1] == 'O' || b[i+1] == '?'):
			keys = append(keys, b[i:i+3])
			i += 3

			continue

		case b[i] == byteSS3 && i+1 < len(b):
			keys = append(keys, b[i:i+2])
			i += 2

			continue
		}

		if b[i] != byteESC && b[i] != byteCSI {
			keys = append(keys, b[i:i+1])
			i++

			continue
		}

		j := i + 1

		for j < len(b) {
			step := escapeNext(b[i:j], b[j])
			if step == escBroken {
				break
			}

			j++

			if step == escDone {
				break
			}
		}

		keys = append(keys, b[i:j])
		i = j
	}

	return keys
}

// --- Waiting ---

// wait carries out a WAIT: it waits until done holds, taking output as it
// comes. It fails with timedOut's text when the timeout passes, and with
// ended's when the session ends with done still false (if ended is empty,
// the end isn't a reason to stop waiting early).
//
// A WAIT is noted in the capture where it was met, not where it began:
// after the output up to the end of its match for WAIT "text" and WAIT
// MATCH (done sets s.metAt), and after all the output taken for the
// others. A WAIT INPUT is met only once the output has stopped, so the
// note's place is the same from run to run; a note made where the WAIT
// began would fall before or after the echo of the keys just typed, as
// the host's goroutines ran.
func (s *Session) wait(describe func() string, timeout time.Duration, done func() bool, timedOut, ended string) error {
	s.Pump()

	met := func() bool {
		s.metAt = -1

		if !done() {
			return false
		}

		// What done saw may be newer than the output last taken (WAIT
		// INPUT's output drained just before it looked): take it now, so
		// the note follows it and the screen shows it.
		s.Pump()

		at := s.metAt
		if at < 0 {
			at = len(s.raw)
		}

		s.noteStatement(at, describe)

		return true
	}

	failed := func(reason string) error {
		s.noteStatement(len(s.raw), describe)

		return s.unmet(reason)
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	tick := time.NewTicker(PollInterval)
	defer tick.Stop()

	for {
		changed := s.term.Changed()
		s.Pump()

		// A watched text seen ends the wait at once, met or not (flow.go).
		if h := s.watchSeen(); h != nil {
			s.noteStatement(h.at, describe)

			return s.watchFailure()
		}

		if met() {
			return nil
		}

		if ended != "" && s.term.Ended() {
			s.Pump()

			if met() {
				return nil
			}

			return failed(ended)
		}

		select {
		case <-changed:
		case <-tick.C:
		case <-timer.C:
			s.Pump()

			if met() {
				return nil
			}

			return failed(timedOut + " within " + secondsText(timeout))
		case <-s.ctx.Done():
			s.noteStatement(len(s.raw), describe)

			return s.stop()
		}
	}
}

// WaitFor waits for text in the output after the mark: WAIT "text". The
// match moves the mark to its end.
func (s *Session) WaitFor(text string, timeout time.Duration) error {
	return s.waitFor(func() string { return "WAIT \"" + EncodeString([]byte(text)) + "\"" }, text, timeout)
}

// waitFor is WAIT "text"'s wait, described as describe says.
func (s *Session) waitFor(describe func() string, text string, timeout time.Duration) error {
	quoted := "\"" + EncodeString([]byte(text)) + "\""

	return s.wait(describe, timeout, func() bool {
		i := bytes.Index(s.raw[s.mark:], []byte(text))
		if i < 0 {
			return false
		}

		s.mark += i + len(text)
		s.metAt = s.mark

		return true
	}, quoted+" not seen", quoted+" not seen before the session ended")
}

// WaitMatch waits for a match of a Go regular expression in the output
// after the mark: WAIT MATCH. Its groups become <$1> to <$9>, and are
// returned (the whole match first, as regexp gives them).
func (s *Session) WaitMatch(expr string, timeout time.Duration) ([][]byte, error) {
	describe := func() string { return "WAIT MATCH \"" + EncodeString([]byte(expr)) + "\"" }

	re, err := regexp.Compile(expr)
	if err != nil {
		s.begin(describe)

		return nil, s.fail("the regular expression is not valid, " + regexpReason(err))
	}

	var found [][]byte

	quoted := "a match of \"" + EncodeString([]byte(expr)) + "\""
	err = s.wait(describe, timeout, func() bool {
		loc := re.FindSubmatchIndex(s.raw[s.mark:])
		if loc == nil {
			return false
		}

		found = nil

		for i := 0; i < len(loc); i += 2 {
			if loc[i] < 0 {
				found = append(found, nil)
			} else {
				found = append(found, bytes.Clone(s.raw[s.mark+loc[i]:s.mark+loc[i+1]]))
			}
		}

		s.mark += loc[1]
		s.metAt = s.mark

		return true
	}, quoted+" not seen", quoted+" not seen before the session ended")
	if err != nil {
		return nil, err
	}

	s.groups = found[1:]

	return found, nil
}

// WaitScreen waits until the text is on the screen, on row if it isn't
// zero: WAIT SCREEN. When it fails, the screen's picture goes into the
// capture.
func (s *Session) WaitScreen(text string, row int, timeout time.Duration) error {
	describe := func() string { return "WAIT SCREEN \"" + EncodeString([]byte(text)) + "\"" + rowText(row) }

	if _, rows := s.screen.Size(); row > rows {
		s.begin(describe)

		return s.checkRow(row)
	}

	where := "on the screen"
	if row != 0 {
		where = "on row " + strconv.Itoa(row)
	}

	// Once the session has ended, the screen can't change: the wait
	// fails then, rather than at its timeout.
	quoted := "\"" + EncodeString([]byte(text)) + "\""
	err := s.wait(describe, timeout, func() bool { return s.onScreen(text, row) },
		quoted+" not seen "+where, quoted+" not seen "+where+" before the session ended")
	if err != nil && !s.stopped && !errors.Is(err, errUnmet) {
		s.event(s.screen.Picture())
	}

	return err
}

// WaitInput waits until the session is waiting for keys (Decision 9):
// WAIT INPUT.
func (s *Session) WaitInput(timeout time.Duration) error {
	// A Terminal that says it can't know (a host program's pseudo-
	// terminal) fails at once, not at the timeout.
	if !s.knowsInput() {
		s.begin(func() string { return "WAIT INPUT" })

		return s.fail("this terminal can't tell when the session waits for input: wait for text, or use WAIT QUIET")
	}

	return s.waitInput(func() string { return "WAIT INPUT" }, timeout)
}

// waitInput is WAIT INPUT's wait, described as describe says.
func (s *Session) waitInput(describe func() string, timeout time.Duration) error {
	return s.wait(describe, timeout, s.term.WaitingForInput, "the session was not waiting for input", "the session ended")
}

// knowsInput says whether the Terminal can tell when the session waits
// for input: one that isn't an InputKnower is taken to know.
func (s *Session) knowsInput() bool {
	k, ok := s.term.(InputKnower)

	return !ok || k.KnowsInput()
}

// WaitQuiet waits until nothing has been sent for quiet, counted from the
// later of the last output and the last keys typed: WAIT QUIET.
func (s *Session) WaitQuiet(quiet, timeout time.Duration) error {
	return s.waitQuiet(func() string { return "WAIT QUIET " + secondsNumber(quiet) }, quiet, timeout)
}

// waitQuiet is WAIT QUIET's wait, described as describe says.
func (s *Session) waitQuiet(describe func() string, quiet, timeout time.Duration) error {
	return s.wait(describe, timeout, func() bool { return time.Since(s.lastOut) >= quiet },
		"the output did not stop for "+secondsText(quiet), "")
}

// Sync waits for the end of a step, the session at its prompt (Decision
// 7): SYNC "text". On a Terminal that knows when the session waits for
// input, it is WAIT INPUT, the text not looked for, and the mark then
// moves to the end of the output, as a wait for the prompt would move it
// past the prompt. On one that can't know, it is WAIT "text".
func (s *Session) Sync(text string, timeout time.Duration) error {
	describe := func() string { return "SYNC \"" + EncodeString([]byte(text)) + "\"" }

	if !s.knowsInput() {
		return s.waitFor(describe, text, timeout)
	}

	return s.syncInput(describe, timeout)
}

// SyncQuiet is Sync for a step whose end has no text to wait for: SYNC
// QUIET. On a Terminal that knows, it is WAIT INPUT; on one that can't
// know, WAIT QUIET.
func (s *Session) SyncQuiet(quiet, timeout time.Duration) error {
	describe := func() string { return "SYNC QUIET " + secondsNumber(quiet) }

	if !s.knowsInput() {
		return s.waitQuiet(describe, quiet, timeout)
	}

	return s.syncInput(describe, timeout)
}

// syncInput is SYNC's wait on a Terminal that knows: WAIT INPUT, then the
// mark at the end of the output.
func (s *Session) syncInput(describe func() string, timeout time.Duration) error {
	if err := s.waitInput(describe, timeout); err != nil {
		return err
	}

	s.mark = len(s.raw)

	return nil
}

// WaitEnd waits until the session ends: WAIT END.
func (s *Session) WaitEnd(timeout time.Duration) error {
	return s.wait(func() string { return "WAIT END" }, timeout, s.term.Ended, "the session did not end", "")
}

// --- Checking ---

// Expect checks, without waiting, that the output since keys were last
// typed contains the text: EXPECT "text".
func (s *Session) Expect(text string) error {
	s.begin(func() string { return "EXPECT \"" + EncodeString([]byte(text)) + "\"" })

	if !bytes.Contains(s.raw[s.typedAt:], []byte(text)) {
		return s.fail("\"" + EncodeString([]byte(text)) + "\" not in the output")
	}

	return nil
}

// ExpectScreen checks, without waiting, that the text is on the screen,
// or on row if it isn't zero: EXPECT SCREEN.
func (s *Session) ExpectScreen(text string, row int) error {
	s.begin(func() string { return "EXPECT SCREEN \"" + EncodeString([]byte(text)) + "\"" + rowText(row) })

	if err := s.checkRow(row); err != nil {
		return err
	}

	if s.onScreen(text, row) {
		return nil
	}

	where := "on the screen"
	if row != 0 {
		where = "on row " + strconv.Itoa(row)
	}

	err := s.fail("\"" + EncodeString([]byte(text)) + "\" not " + where)
	s.event(s.screen.Picture())

	return err
}

// ExpectCursor checks the cursor's position, counted from 1: EXPECT
// CURSOR.
func (s *Session) ExpectCursor(row, col int) error {
	s.begin(func() string { return fmt.Sprintf("EXPECT CURSOR %d %d", row, col) })

	if r, c := s.screen.Cursor(); r != row || c != col {
		return s.fail(fmt.Sprintf("the cursor is at %d,%d, not %d,%d", r, c, row, col))
	}

	return nil
}

// onScreen reports whether text is on the screen, or on row.
func (s *Session) onScreen(text string, row int) bool {
	if row == 0 {
		return s.screen.Contains(text)
	}

	return strings.Contains(s.screen.Row(row), text)
}

// checkRow fails a ROW beyond the screen.
func (s *Session) checkRow(row int) error {
	if _, rows := s.screen.Size(); row > rows {
		return s.fail(fmt.Sprintf("row %d is not on the screen, which has %d rows", row, rows))
	}

	return nil
}

// rowText is a ROW qualifier for a statement's description.
func rowText(row int) string {
	if row == 0 {
		return ""
	}

	return " ROW " + strconv.Itoa(row)
}

// --- The capture and the operator ---

// Screen writes the screen's picture into the capture: SCREEN.
func (s *Session) Screen() {
	s.begin(func() string { return "SCREEN" })
	s.event(s.screen.Picture())
}

// Say shows text to the operator and notes it in the capture: SAY.
func (s *Session) Say(text string) {
	s.begin(func() string { return "SAY \"" + EncodeString([]byte(text)) + "\"" })

	if s.opts.Operator != nil {
		s.opts.Operator.Say(text)
	}
}

// Note notes text in the capture only: NOTE.
func (s *Session) Note(text string) {
	s.begin(func() string { return "NOTE \"" + EncodeString([]byte(text)) + "\"" })
}

// Pause shows text and waits for the operator to press Return: PAUSE.
// With no operator to answer, the pause is only noted.
func (s *Session) Pause(text string) {
	s.begin(func() string { return "PAUSE \"" + EncodeString([]byte(text)) + "\"" })

	if s.opts.Operator == nil || !s.opts.Operator.Pause(text) {
		s.event("no operator to answer the pause")
	}
}

// messageNotation is SAY, NOTE, or PAUSE from a script: the string
// decoded, then shown by show. The statement's own line in the capture
// already shows the text, so begin isn't called twice.
func (s *Session) messageNotation(text string, show func(string)) error {
	b, err := decode(text, values{groups: s.groups, named: s.vars}, false)
	if err != nil {
		s.begin(nil)

		return s.fail(err.Error())
	}

	show(string(b))

	return nil
}

// Interact hands the keyboard to the operator until they hand it back:
// INTERACT. Meanwhile the output is taken as it comes, so the operator
// watches the session as usual. Afterwards, the mark is where the output
// stands, as after keys a script types. With no operator who can type
// (an Operator that isn't an Interactor, or one with no keyboard), it is
// a failure: the script can't go on as its author meant.
func (s *Session) Interact(text string) error {
	s.begin(func() string { return "INTERACT \"" + EncodeString([]byte(text)) + "\"" })

	handed, err := s.interact(text, "")
	if err == nil && !handed {
		return s.fail("no operator at a keyboard to hand it to")
	}

	return err
}

// interact hands the keyboard to the operator, showing text, until they
// hand it back. handing, if not "", is noted in the capture once they
// have it. handed is false, with nothing done, when no one can take it;
// the error is the operator's stop.
func (s *Session) interact(text, handing string) (handed bool, err error) {
	var keys <-chan []byte

	if in, ok := s.opts.Operator.(Interactor); ok {
		keys, ok = in.Interact(text)
		if !ok {
			keys = nil
		}
	}

	if keys == nil {
		return false, nil
	}

	if handing != "" {
		s.event(handing)
	}

	tick := time.NewTicker(PollInterval)
	defer tick.Stop()

	for {
		changed := s.term.Changed()
		s.Pump()

		// The session gone, no key can reach it: the keyboard comes back
		// without waiting for Ctrl/\.
		if s.term.Ended() {
			if e, ok := s.opts.Operator.(InteractEnder); ok {
				e.EndInteract()
			}

			s.mark = len(s.raw)
			s.typedAt = len(s.raw)
			s.event("the session ended while the operator had the keyboard")

			return true, nil
		}

		select {
		case k, open := <-keys:
			if !open {
				s.Pump()
				s.mark = len(s.raw)
				s.typedAt = len(s.raw)
				s.skipWatches() // what came while the operator typed isn't watched
				s.event("the operator handed the keyboard back")

				return true, nil
			}

			s.term.Feed(k)
			s.lastOut = time.Now()
		case <-changed:
		case <-tick.C:
		case <-s.ctx.Done():
			s.Pump()

			return true, s.stop()
		}
	}
}

// Sleep waits for d of host time: SLEEP.
func (s *Session) Sleep(d time.Duration) error {
	s.begin(func() string { return "SLEEP " + secondsNumber(d) })

	return s.sleep(d)
}

// sleep waits for d, unless the operator stops the script. While a WATCH
// holds, the output is taken as it comes, and a watched text seen ends
// the sleep as a failure (flow.go).
func (s *Session) sleep(d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()

	var changed <-chan struct{}

	for {
		if len(s.watches) > 0 {
			changed = s.term.Changed()
			s.Pump()

			if h := s.watchSeen(); h != nil {
				return s.watchFailure()
			}
		}

		select {
		case <-t.C:
			return nil
		case <-s.ctx.Done():
			return s.stop()
		case <-changed: // nil, and so never ready, with no watch
		}
	}
}

// Capture turns the capture of output off or on: CAPTURE OFF and
// CAPTURE ON. Turning it on notes how many bytes were left out.
//
// CAPTURE OFF doesn't take the output first, as other statements do:
// whatever hasn't been taken yet is left out. As a script's first
// statement it therefore leaves out all of a boot, however far the boot
// has got by then, and the capture is the same from run to run. After a
// WAIT INPUT, everything has been taken, so it makes no difference
// there. CAPTURE ON does take the output first, so that what came while
// the capture was off is counted as left out.
func (s *Session) Capture(on bool) {
	describe := func() string {
		if on {
			return "CAPTURE ON"
		}

		return "CAPTURE OFF"
	}

	if on {
		s.begin(describe)
	} else {
		s.noteStatement(len(s.raw), describe)
	}

	if on && !s.capOn {
		s.event(fmt.Sprintf("%d bytes of output left out", s.capSkip))
		s.capSkip = 0
	}

	s.capOn = on
}

// --- Settings ---

// SetTimeout sets the timeout of the WAITs after it: SET TIMEOUT.
func (s *Session) SetTimeout(d time.Duration) {
	s.begin(func() string { return "SET TIMEOUT " + secondsNumber(d) })
	s.timeout = d
}

// SetKeyDelay sets the gap between two keys a statement types: SET
// KEYDELAY.
func (s *Session) SetKeyDelay(d time.Duration) {
	s.begin(func() string { return "SET KEYDELAY " + strconv.FormatInt(d.Milliseconds(), 10) })
	s.keyDelay = d
}

// SetSize makes the screen columns wide and rows long: SET SIZE. The
// Terminal is told first (a Resizer), so that the program behind it
// sees the new size; the screen model then takes it, keeping what fits.
// A Terminal that can't be resized fails the statement, the size kept.
func (s *Session) SetSize(columns, rows int) error {
	s.begin(func() string { return fmt.Sprintf("SET SIZE %d %d", columns, rows) })

	if columns < 2 || rows < 2 {
		return s.fail(fmt.Sprintf("a screen of %d by %d is too small", columns, rows))
	}

	r, ok := s.term.(Resizer)
	if !ok {
		return s.fail("this terminal can't be resized")
	}

	if err := r.Resize(columns, rows); err != nil {
		return s.fail("the terminal can't be resized, " + err.Error())
	}

	s.opts.Columns, s.opts.Rows = columns, rows
	s.screen.Resize(columns, rows)

	return nil
}

// SetFailureStop sets whether a failure ends the script: SET FAILURE
// STOP and SET FAILURE CONTINUE.
func (s *Session) SetFailureStop(stop bool) {
	s.begin(func() string {
		if stop {
			return "SET FAILURE STOP"
		}

		return "SET FAILURE CONTINUE"
	})
	s.failureStop = stop
}

// SetTraceCalls sets whether the capture notes the statements of a
// procedure or only its call: SET TRACE CALLS and SET TRACE STATEMENTS
// (Decision 12). A failure is noted either way, with its label.
func (s *Session) SetTraceCalls(calls bool) {
	s.begin(func() string {
		if calls {
			return "SET TRACE CALLS"
		}

		return "SET TRACE STATEMENTS"
	})
	s.traceCalls = calls
}

// HangUp hangs up the line: HANGUP. A session that has ended already is
// left alone.
func (s *Session) HangUp() {
	s.begin(func() string { return "HANGUP" })

	if !s.term.Ended() {
		s.term.HangUp()
	}
}

// Finish ends the run: the output so far is taken, the last event is
// written, and the capture is flushed. It returns the Result. The session
// is left as it stands: hanging it up is the caller's choice.
func (s *Session) Finish() *Result {
	if !s.finished {
		s.finished = true
		s.Pump()

		if !s.capOn && s.capSkip > 0 {
			s.event(fmt.Sprintf("%d bytes of output left out", s.capSkip))
		}

		s.event(EndText(s.opts.Name, len(s.failures)))

		if counts := CaseCounts(s.cases); counts != "" {
			s.event(counts)
		}

		_ = s.capture.Flush()
	}

	return &Result{
		Script:   s.opts.Name,
		Failures: s.failures,
		Cases:    s.cases,
		Stopped:  s.stopped,
		Capture:  s.text.String(),
		Output:   s.raw,
		Screen:   s.screen,
	}
}

// EndText is the SCRIPTEND message's text: "script NAME ended, N
// failures".
func EndText(name string, failures int) string {
	plural := "s"
	if failures == 1 {
		plural = ""
	}

	return fmt.Sprintf("script %s ended, %d failure%s", name, failures, plural)
}

// Run carries out the script's statements in turn on s, and returns the
// Result. Outside a case, a failure ends the run unless SET FAILURE
// CONTINUE is in effect; in a case, it ends the case, and what follows is
// the runner's (cases.go). The operator's stop and EXIT always end it.
func (sc *Script) Run(s *Session) *Result {
	if s.opts.Name == "" {
		s.opts.Name = sc.Name
	}

	s.cases = make([]CaseResult, len(sc.cases))
	for i, sp := range sc.cases {
		s.cases[i] = CaseResult{Case: sp.c, Outcome: NotRun}
	}

	// The first event comes before any output is taken, so a capture
	// always opens with it; the output so far is taken by the first
	// statement.
	s.event("script " + s.opts.Name + " started")

	s.connection = sc.Connection

	started := s.connect()
	if started {
		s.loggedIn = sc.loggedIn
		(&runner{sc: sc, s: s}).all()
	}

	s.end(sc, started)

	return s.Finish()
}

// connect runs the connection's CONNECT block, if there is one, and
// reports whether the script may go on. Any failure in it ends it.
func (s *Session) connect() bool {
	c := s.connection
	if c == nil {
		return true
	}

	if len(c.Connect) == 0 || runList(s, c.Connect) == goOn {
		s.armConnectionWatches()

		return true
	}

	if !s.stopped {
		s.event("the connection " + c.Name + "'s CONNECT failed, so the script's statements don't run")
	}

	return false
}

// disconnect runs the connection's DISCONNECT block, if there is one,
// once the script and its CLEANUP have ended (Session.end), unless the
// session has ended or the operator's second stop came (s.ctx is then
// Options.Abort). Every watch is dropped first, the connection's too:
// what DISCONNECT expects (a console's prompt, say) may be what the
// script watched for, and a shutdown goes on whatever it meets. When a
// WATCH ... HALTED was seen, the target no longer runs, and the HALTED
// block runs in DISCONNECT's place.
func (s *Session) disconnect() {
	c := s.connection
	if c == nil || s.ctx.Err() != nil || s.term.Ended() {
		return
	}

	list, word := c.Disconnect, "DISCONNECT"
	if s.halted {
		list, word = c.Halted, "HALTED"
	}

	if len(list) == 0 {
		return
	}

	s.disarmConnectionWatches()

	if runList(s, list) != goOn && !s.stopped {
		s.event("the connection " + c.Name + "'s " + word + " failed")
	}
}

// armConnectionWatches arms the connection's watches, from the output
// taken so far on: what came before (a simulator's start) isn't
// watched.
func (s *Session) armConnectionWatches() {
	s.connWatches = nil

	for _, cw := range s.connection.Watches {
		s.connWatches = append(s.connWatches, &watch{text: cw.Text, stop: cw.Stop, halted: cw.Halted,
			line: cw.Line, label: cw.Label, from: len(s.raw)})
	}

	s.dropWatches()
}

// disarmConnectionWatches drops every watch, the connection's too.
func (s *Session) disarmConnectionWatches() {
	s.connWatches = nil
	s.dropWatches()
}

// dropWatches drops the script's watches, and any seen and not acted on,
// leaving the connection's: the watches are what they were at the
// script's start. A connection's watch keeps where it looks from, so
// nothing that came meanwhile is missed.
func (s *Session) dropWatches() {
	s.watches, s.pending, s.tripped = slices.Clone(s.connWatches), nil, nil
}

// runList runs one of a connection's lists on s, any failure ending it.
func runList(s *Session, list []*Statement) control {
	r := &runner{sc: &Script{Name: s.opts.Name, Statements: list}, s: s}

	return r.run(0, len(list), inRecover)
}

// --- Times ---

// seconds turns a script's number of seconds into a Duration.
func seconds(v float64) time.Duration {
	return time.Duration(v * float64(time.Second))
}

// milliseconds turns a number of milliseconds into a Duration.
func milliseconds(v float64) time.Duration {
	return time.Duration(v * float64(time.Millisecond))
}

// secondsNumber writes a Duration as a script's number of seconds.
func secondsNumber(d time.Duration) string {
	return strconv.FormatFloat(d.Seconds(), 'f', -1, 64)
}

// secondsText writes a Duration for a failure's text: "30 seconds", "1
// second", "0.5 seconds".
func secondsText(d time.Duration) string {
	if d == time.Second {
		return "1 second"
	}

	return secondsNumber(d) + " seconds"
}
