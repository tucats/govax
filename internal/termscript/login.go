package termscript

import (
	"fmt"
	"slices"
	"strings"
)

// Logging in and out (docs/planning/PHASE-177 - connections.md,
// Decisions 6 and 7): LOGIN and LOGOUT as statements, a password typed
// only by a login dialog, and the session's knowledge of whether it is
// logged in, and as whom.
//
//	LOGIN SYSTEM          ! the login dialog, SYSTEM's password typed
//	DCL "SHOW DEFAULT"
//	LOGIN TESTER          ! logged in as SYSTEM: LOGOUT first, then TESTER's login
//	LOGOUT
//
// Both are carried out when loading, as procedure calls: LOGIN to
// LOGIN_DIALOG account, LOGOUT to LOGOUT_DIALOG, procedures the library's
// vms.inc defines unless the run's connection, or the script, defines
// both. What runs depends on the session at the time, so the expanded
// list holds every part, and the LOGIN or LOGOUT statement says at the
// run which of them run:
//
//	12      LOGIN TESTER                 (the statement: which parts run)
//	12.1    LOGOUT_DIALOG INTERRUPT YES  (when logged in as another account)
//	12.2    LOGIN_DIALOG TESTER          (unless logged in as TESTER already)
//
// and LOGOUT's part runs only when the session is logged in. Each part
// ends with a statement, noted nowhere, that records the session's new
// state, so a dialog that fails leaves it as it was.
//
// A connection that logs in itself (LOGGED IN: govax's console, which
// the boot logs in, or ssh) is logged in from its start as one account:
// the console's (LoadOptions.Console, SYSTEM if not given) on TRANSPORT
// GOVAX, or the connection's first ACCOUNT on a host program. There a
// LOGIN of that account is a SYNC on DCL's prompt (on a terminal that
// knows when DCL reads; on one that can't, CONNECT has waited for the
// prompt already, and LOGIN does nothing), a LOGIN of any other account
// is refused when loading, and LOGOUT types LOGOUT and waits for the
// session to end, since logging out ends the connection (and, at govax's
// console, govax); neither needs vms.inc's dialogs.
//
// TYPE PASSWORD account types the account's password and a Return. It is
// allowed only in a connection file and in the library's vms.inc, the
// files that hold login dialogs, and is a syntax error anywhere else.
// The capture notes the statement, never the keys; the password comes
// from Options.Passwords, which the run fills before it starts
// (internal/credential), and Script.Passwords says which accounts' it
// needs.

// vmsInc is the library file whose procedures LOGIN and LOGOUT call.
const vmsInc = "vms.inc"

// The procedures LOGIN and LOGOUT call.
const (
	loginDialog  = "LOGIN_DIALOG"
	logoutDialog = "LOGOUT_DIALOG"
)

// defaultConsole is the account govax's console is logged in as when
// LoadOptions.Console doesn't say.
const defaultConsole = "SYSTEM"

// A Passwords holds the passwords TYPE PASSWORD types: internal/
// credential's Store is one. Use calls fn with the account's password,
// which fn mustn't keep, and clears it afterwards.
type Passwords interface {
	Use(account string, fn func(plain []byte)) error
}

// A loginPart is a LOGIN's or LOGOUT's statement's parts in the expanded
// list: the account it logs in as ("" for LOGOUT), and the indexes where
// its login dialog begins and where its last part ends. For LOGOUT, and
// for a LOGIN on a connection that logs in itself, dialog is end.
type loginPart struct {
	account     string
	dialog, end int
	itself      bool // the connection logs in itself (LOGGED IN)
}

// The rows LOGIN's and LOGOUT's statements run, and the unnoted ones
// that end their parts.
var (
	loginDef = &stmtDef{words: []string{"LOGIN"}, run: func(s *Session, st *Statement) error {
		return s.login(st.login)
	}}
	logoutDef = &stmtDef{words: []string{"LOGOUT"}, run: func(s *Session, st *Statement) error {
		return s.logout(st.login)
	}}

	// loggedInDef ends a login dialog: the session is logged in as the
	// statement's account (Words[0]).
	loggedInDef = &stmtDef{run: func(s *Session, st *Statement) error {
		s.loggedIn = st.Words[0]

		return nil
	}}

	// loggedOutDef ends a logout dialog.
	loggedOutDef = &stmtDef{run: func(s *Session, _ *Statement) error {
		s.loggedIn = ""

		return nil
	}}
)

// typePasswordDef is TYPE PASSWORD's row, which the statement table
// holds; the expander checks where it stands.
var typePasswordDef = &stmtDef{words: []string{"TYPE", "PASSWORD"}, args: []argKind{argUser},
	run: func(s *Session, st *Statement) error {
		return s.typePassword(st.Words[0])
	}}

// failDef is FAIL "reason": a failure of its own, for a WAIT FIRST's arm
// that is the wrong outcome (a login dialog's refused password).
var failDef = &stmtDef{words: []string{"FAIL"}, args: []argKind{argString}, run: func(s *Session, st *Statement) error {
	s.begin(nil)

	reason, err := s.decode(st.Strings[0])
	if err != nil {
		return err
	}

	return s.fail(string(reason))
}}

// --- Loading ---

// loggedInAs is the account a run's session is logged in as from its
// start: the console's on govax's console, the connection's first
// ACCOUNT on one that logs in itself, and "" when a LOGIN logs in. ok is
// false for a connection that logs in itself and names no ACCOUNT.
func (x *expander) loggedInAs() (account string, ok bool) {
	console := strings.ToUpper(x.opts.Console)
	if console == "" {
		console = defaultConsole
	}

	switch c := x.conn; {
	case c == nil && x.opts.Console != "":
		return console, true
	case c == nil || !c.LoggedIn:
		return "", true
	case c.Transport == TransportGovax:
		return console, true
	case len(c.Accounts) > 0:
		return c.Accounts[0], true
	}

	return "", false
}

// whereLoggedIn says, for an error, what logs the session in by itself.
func (x *expander) whereLoggedIn(account string) string {
	if x.conn == nil || x.conn.Transport == TransportGovax {
		return "govax's console is logged in as " + account + " when it boots"
	}

	return "the connection " + x.conn.Name + " logs in itself, as " + account
}

// checkAccount refuses an account the connection doesn't name, when it
// names any.
func (x *expander) checkAccount(account string) error {
	c := x.conn
	if c == nil || len(c.Accounts) == 0 || slices.Contains(c.Accounts, account) {
		return nil
	}

	return fmt.Errorf("the connection %s may log in as %s (its ACCOUNT lines), not %s",
		c.Name, andWords(c.Accounts), account)
}

// andWords joins words as prose: "A", "A and B", "A, B, and C".
func andWords(words []string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	case 2:
		return words[0] + " and " + words[1]
	}

	return strings.Join(words[:len(words)-1], ", ") + ", and " + words[len(words)-1]
}

// loginLine expands a LOGIN or LOGOUT line, toks its tokens (its names
// substituted).
func (x *expander) loginLine(ln srcLine, text string, toks []lexeme, sc *scope, fr *frame) error {
	fail := func(format string, args ...any) error {
		return inFrame(errAt(ln, format, args...), fr)
	}

	word := firstWord(toks)
	_, noted, _ := lexLine(text)

	var account string

	if word == "LOGIN" {
		if len(toks) != 2 || toks[1].string || !isUserName(toks[1].text) {
			return fail("LOGIN is followed by a VMS user name: 1 to 12 letters, digits, _, and $")
		}

		account = strings.ToUpper(toks[1].text)

		if err := x.checkAccount(account); err != nil {
			return fail("%v", err)
		}
	} else if len(toks) != 1 {
		return fail("LOGOUT stands alone on its line")
	}

	itself, ok := x.loggedInAs()

	switch {
	case !ok:
		return fail("the connection %s logs in itself (LOGGED IN) and names no ACCOUNT it logs in as, so %s can't be used with it", x.conn.Name, word)
	case itself != "" && word == "LOGIN" && account != itself:
		return fail("%s, and a script can't log in as %s there", x.whereLoggedIn(itself), account)
	}

	// On a connection that logs in itself, LOGIN of its account needs no
	// dialog.
	if itself != "" && word == "LOGIN" {
		st := &Statement{Text: noted, def: loginDef, Quals: map[string]float64{},
			login: &loginPart{account: account, itself: true}}
		if err := x.emit(ln, fr, st); err != nil {
			return err
		}

		st.login.dialog, st.login.end = len(x.out), len(x.out)

		return nil
	}

	if itself == "" {
		if err := x.loadDialogs(ln, fr); err != nil {
			return err
		}
	}

	def := loginDef
	if word == "LOGOUT" {
		def = logoutDef
	}

	st := &Statement{Text: noted, def: def, Quals: map[string]float64{},
		login: &loginPart{account: account, itself: itself != ""}}
	if err := x.emit(ln, fr, st); err != nil {
		return err
	}

	// The parts are calls in a frame of the statement's own, so their
	// labels are 12.1 and 12.2, and their procedures' statements 12.1.n.
	inner := &frame{proc: &procedure{name: word, file: ln.file}, label: st.Label, from: ln,
		outer: outerLine(ln, fr), parent: fr}

	part := func(n int, line string) error {
		at := srcLine{file: ln.file, line: n, text: line, conn: ln.conn}

		toks, _, err := lexLine(line)
		if err != nil {
			return err
		}

		return x.call(at, line, toks, x.procs[firstWord(toks)], sc, inner)
	}

	// The statement that records the new state is noted nowhere; its
	// text, a comment, is for --expand's listing.
	ending := func(def *stmtDef, account string) error {
		end := &Statement{Text: "! logged out", def: def, Quals: map[string]float64{}}
		if account != "" {
			end.Text, end.Words = "! logged in as "+account, []string{account}
		}

		return x.emit(srcLine{file: ln.file, line: ln.line, conn: ln.conn}, fr, end)
	}

	// Logging out ends a connection that logged in itself: LOGOUT is
	// typed, and the end waited for, with no dialog, since what is
	// written as it ends differs (govax's console writes LOGOUT's line
	// only as govax exits, after the session has ended).
	if word == "LOGOUT" && itself != "" {
		for i, line := range []string{`TYPE "LOGOUT"`, "WAIT END TIMEOUT 60"} {
			step, _ := parseLine(line)
			if err := x.emit(srcLine{file: ln.file, line: i + 1, conn: ln.conn}, inner, step); err != nil {
				return err
			}
		}

		if err := ending(loggedOutDef, ""); err != nil {
			return err
		}

		st.login.dialog, st.login.end = len(x.out), len(x.out)

		return nil
	}

	if word == "LOGOUT" {
		if err := part(1, logoutDialog); err != nil {
			return err
		}

		if err := ending(loggedOutDef, ""); err != nil {
			return err
		}

		st.login.dialog, st.login.end = len(x.out), len(x.out)

		return nil
	}

	// LOGIN: from wherever the session stands when it is logged in as
	// another account, back to DCL and out, then the login.
	if err := part(1, logoutDialog+" INTERRUPT YES"); err != nil {
		return err
	}

	if err := ending(loggedOutDef, ""); err != nil {
		return err
	}

	st.login.dialog = len(x.out)

	if err := part(2, loginDialog+" "+account); err != nil {
		return err
	}

	if err := ending(loggedInDef, account); err != nil {
		return err
	}

	st.login.end = len(x.out)

	return nil
}

// loadDialogs makes LOGIN_DIALOG and LOGOUT_DIALOG defined: by the
// connection or the script, both, or else by the library's vms.inc.
func (x *expander) loadDialogs(ln srcLine, fr *frame) error {
	in, out := x.procs[loginDialog], x.procs[logoutDialog]

	switch {
	case in != nil && out != nil:
		return nil
	case in != nil || out != nil:
		have, want := in, logoutDialog
		if have == nil {
			have, want = out, loginDialog
		}

		return inFrame(errAt(ln, "%s is defined at line %d of %s, but not %s: a connection or a script that replaces the login dialogs defines both",
			have.name, have.line, have.file, want), fr)
	}

	file := libraryPrefix + vmsInc

	src, ok := LibraryFile(vmsInc)
	if !ok {
		return inFrame(errAt(ln, "govax's library has no %s", vmsInc), fr)
	}

	x.included[file] = true

	_, err := x.collect(file, src, true)

	return err
}

// mayTypePassword says whether a line may hold TYPE PASSWORD: one of the
// run's connection file, or of the library's vms.inc.
func (x *expander) mayTypePassword(ln srcLine) bool {
	return ln.file == libraryPrefix+vmsInc || x.opts.Connection != nil && ln.file == x.opts.Connection.Name
}

// passwordAccounts are the accounts the lists' TYPE PASSWORDs name, in
// the order they come, each once: the passwords a run asks for.
func passwordAccounts(lists ...[]*Statement) []string {
	var out []string

	for _, list := range lists {
		for _, st := range list {
			if st.def == typePasswordDef && !slices.Contains(out, st.Words[0]) {
				out = append(out, st.Words[0])
			}
		}
	}

	return out
}

// --- Running ---

// login carries out a LOGIN statement: it notes it, and leaves in s.jump
// where the run goes on, past the parts that don't run.
func (s *Session) login(p *loginPart) error {
	if p.itself {
		if s.loggedIn != p.account {
			s.begin(nil)

			return s.fail("the session isn't logged in as " + p.account + " any more")
		}

		// govax's console: the first prompt, once DCL reads. A terminal
		// that can't know has had the prompt waited for by CONNECT.
		if s.knowsInput() {
			return s.syncInput(func() string { return "LOGIN " + p.account }, s.timeout)
		}

		s.begin(nil)

		return nil
	}

	s.begin(nil)

	switch s.loggedIn {
	case p.account:
		s.event("logged in as " + p.account + " already")

		s.jump = p.end
	case "":
		s.jump = p.dialog
	}

	return nil
}

// logout carries out a LOGOUT statement: when the session isn't logged
// in, its part doesn't run.
func (s *Session) logout(p *loginPart) error {
	s.begin(nil)

	if s.loggedIn == "" {
		s.event("not logged in")

		s.jump = p.end
	}

	return nil
}

// LoggedIn is the account the session is logged in as, as its LOGINs and
// LOGOUTs leave it, or "".
func (s *Session) LoggedIn() string { return s.loggedIn }

// typePassword types an account's password and a Return: TYPE PASSWORD.
func (s *Session) typePassword(account string) error {
	s.begin(func() string { return "TYPE PASSWORD " + account })

	if s.opts.Passwords == nil {
		return s.fail("the run holds no password for " + account)
	}

	var ferr error

	if err := s.opts.Passwords.Use(account, func(plain []byte) { ferr = s.feedSecret(plain) }); err != nil {
		return s.fail(fmt.Sprintf("%s's password can't be typed, %v", account, err))
	}

	return ferr
}
