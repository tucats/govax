package termscript

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/vtscreen"
)

// Connections (docs/planning/PHASE-177 - connections.md, Decisions 1 to
// 4): how a script reaches a VMS and leaves it, said once by each
// developer in a file of the script language, so that a script says only
// what it does at VMS. A connection file, NAME.connection, holds one
// block:
//
//	CONNECTION simh
//	    TRANSPORT COMMAND "vax vax.ini"   (or TRANSPORT GOVAX, or TRANSPORT BROWSER)
//	    TARGET VMS                        (what IF TARGET tests)
//	    LOGINS 1                          (logins at once)
//	    ACCOUNT SYSTEM                    (an account a run may log in as)
//	    FORBID KEY CTRL/E                 (a key the script may not type)
//	    WATCH "%SIM-ERROR:" HALTED        (a text watched for all the run)
//	    LOGGED IN                         (the transport logs in itself)
//	    EXCHANGE CONTAINER "DUA1:"        (or EXCHANGE TYPED: how a probe's files travel)
//	    CONNECT
//	        ...                           (from the transport's start to Username:)
//	    END CONNECT
//	    DISCONNECT
//	        ...                           (from wherever the session stands, out)
//	    END DISCONNECT
//	    HALTED
//	        ...                           (out, the target halted: from the simulator's prompt)
//	    END HALTED
//	END CONNECTION
//
// and, outside it, PROCEDURE blocks and INCLUDEs, which its CONNECT and
// DISCONNECT, and the script, may call.
//
// The connection is loaded with the script (ParseWith, given
// LoadOptions.Connection): the file first, its procedures defined, then
// its CONNECT block expanded, then the script, then its DISCONNECT block,
// in the order they run. CONNECT's and DISCONNECT's statements are lists
// of their own (Connection.Connect, .Disconnect), not in
// Script.Statements, and their labels name the file:
// "simh.connection:12", or "simh.connection:12.3" in a procedure called
// at its line 12. So a capture shows the boot and the shutdown, each
// statement where it came from.
//
// Script.Run runs CONNECT before the script's first statement, and
// DISCONNECT after its last, however the script ended, unless the
// session has ended or the operator stopped it; any failure in either
// ends it at once, whatever SET FAILURE says, and a failed CONNECT means
// the script's own statements don't run.
//
// EXCHANGE says how `govax probe` moves a probe's files to VMS and back
// (docs/planning/PHASE-178 - running probes.md, Decision 3): CONTAINER
// "device" is a volume govax builds, which the connection attaches (its
// host path is <$EXCHANGE>) and VMS sees as the device named; BLOCKS n
// after it gives the volume's size, an RD53's if not. TYPED types the
// files in and back. A connection with no EXCHANGE line has none.
//
// <$EXCHANGE> is the run's exchange volume's host path
// (LoadOptions.Exchange), "" when the run has none, wherever a name is
// substituted: in the connection's blocks and procedures, in the script.
// In TRANSPORT COMMAND's command it is quoted for the shell, and
// nothing at all when there is none, so that `vax vax.ini <$EXCHANGE>`
// gives simh's startup file its %1 only when there is a volume.
//
// FORBID KEY names a key, as KEY names it, that no statement outside the
// connection's own blocks may type: a KEY of it, or a TYPE or SEND whose
// text holds its code, is refused when loading, and a key typed at the
// run whose text came from a match (<$1>, <$name>) is refused then, as a
// failure. INTERACT's keys are the operator's, and aren't checked.
//
// WATCH "text" STOP (or FAIL) is a watch the connection keeps from the
// end of its CONNECT to the start of its DISCONNECT, as if each script
// began with it: a simulator's own error message, say. The session
// drops a script's watches when the script's statements end (what
// follows may expect what it watched for), but not the connection's,
// which are armed again whenever the script's are dropped; a script's
// WATCH of the same text takes its place until then. Its failure names
// the connection's line ("simh.connection:53").
//
// WATCH "text" HALTED is a STOP that says the target no longer runs: a
// simulator's internal error has halted the VAX at its own prompt, say.
// Once it is seen, nothing more is typed at the target: the script stops
// (handing the keyboard to the operator first, as STOP does), and its
// CLEANUP, a probe's steps after its scripts (probe out and the
// exchange's dismount), the scripts and probes after it, and DISCONNECT
// don't run. The connection's HALTED block runs in DISCONNECT's place,
// from the simulator's prompt out (simh's EXIT). A connection with a
// WATCH ... HALTED has a HALTED block, and one with a HALTED block has
// such a WATCH.

// The transports a connection names (Decision 1).
const (
	// TransportGovax is govax's own console, booted in-process as
	// --script boots it: a terminal that knows when the session reads.
	TransportGovax = "GOVAX"

	// TransportCommand is a host program on a pseudo-terminal, run by
	// /bin/sh -c: a terminal that can't know.
	TransportCommand = "COMMAND"

	// TransportBrowser is govax's web terminal in a browser the test
	// harness drives (internal/browsertest's Terminal; docs/planning/
	// PHASE-184 - web terminal milestone.md, subtask 6): the script's keys
	// are the browser's key events, and its output the bytes the page
	// received. Its optional "url" is the page's; without one, the
	// harness's own govax. govax script and govax probe can't drive a
	// browser, so only the harness (its tests, tools/look) runs one.
	TransportBrowser = "BROWSER"
)

// The exchanges a connection's EXCHANGE line names (Decision 3).
const (
	ExchangeContainer = "CONTAINER"
	ExchangeTyped     = "TYPED"
)

// ConnectionSuffix is a connection file's type.
const ConnectionSuffix = ".connection"

// A ConnectionFile is a connection's file as a run gives it to ParseWith:
// its name (for messages and labels, and the directory its INCLUDEs are
// found from) and its text.
type ConnectionFile struct {
	Name string
	Src  string
}

// A Connection is a loaded connection file.
type Connection struct {
	Name string // the CONNECTION's name, as written
	File string // the file's name, as the ConnectionFile gave it

	Transport string // TransportGovax, TransportCommand, or TransportBrowser
	Command   string // TRANSPORT COMMAND's command, for /bin/sh -c, <$EXCHANGE> replaced
	URL       string // TRANSPORT BROWSER's page, "" for the harness's own govax
	Written   string // the command as the file writes it, <$EXCHANGE> and all
	Target    string // TargetVMS or TargetGovax
	Logins    int    // how many logins it allows at once; 1 unless LOGINS says
	Accounts  []string
	LoggedIn  bool // the transport logs in itself: CONNECT ends at DCL's prompt

	Forbid []ForbiddenKey

	// Watches are the connection's WATCH lines, in order.
	Watches []ConnectionWatch

	// Exchange is how a probe's files travel (ExchangeContainer,
	// ExchangeTyped), "" for no way. A container's device is the one
	// VMS sees it as, in capitals with its colon ("DUA1:"), and its
	// blocks its size (0: an RD53's).
	Exchange       string
	ExchangeDevice string
	ExchangeBlocks int

	// Halted is the HALTED block's statements: DISCONNECT's place when
	// a WATCH ... HALTED has been seen.
	Halted []*Statement

	// Connect and Disconnect are the CONNECT and DISCONNECT blocks'
	// statements, each list indexed on its own; empty when the file has
	// no such block.
	Connect, Disconnect []*Statement
}

// A ForbiddenKey is one FORBID KEY: the key's name in capitals, and the
// code a VT100 sends for it.
type ForbiddenKey struct {
	Name string
	code []byte
}

// A ConnectionWatch is one of a connection's WATCH lines: the text,
// decoded; whether seeing it stops the script (STOP, HALTED) or fails
// the case (FAIL), and whether it says the target has halted (HALTED);
// and the line, labelled with the file's name, for its failure.
type ConnectionWatch struct {
	Text   []byte
	Stop   bool
	Halted bool
	Line   int
	Label  string
}

// connLoad is a connection file between ParseWith's passes: what its
// CONNECTION block said, and its CONNECT and DISCONNECT blocks' lines,
// to be expanded in turn.
type connLoad struct {
	c                           *Connection
	connect, disconnect, halted []srcLine
}

// transportForm is TRANSPORT's error.
const transportForm = `TRANSPORT is written TRANSPORT GOVAX, TRANSPORT COMMAND "command", or TRANSPORT BROWSER ["url"]`

// connectionWords are the lines a CONNECTION block may hold, for its
// error.
const connectionWords = "TRANSPORT, TARGET, LOGINS, ACCOUNT, FORBID KEY, WATCH, LOGGED IN, EXCHANGE, CONNECT, DISCONNECT, and HALTED"

// loadConnection is pass 1 over a connection file: its procedures and
// INCLUDEs are collected as an included file's are, and its CONNECTION
// block is read.
func (x *expander) loadConnection(cf *ConnectionFile) (*connLoad, error) {
	lines := splitLines(cf.Name, cf.Src)

	begin, end := -1, -1

	for i, ln := range lines {
		toks, _, err := lexLine(ln.text)
		if err != nil || len(toks) == 0 || toks[0].string {
			continue // a PROCEDURE line the lexer doesn't take, or no word: collectLines judges
		}

		switch {
		case strings.EqualFold(toks[0].text, "CONNECTION"):
			if begin >= 0 {
				return nil, errAt(ln, "a connection file holds one CONNECTION block, and this one's begins at line %d", lines[begin].line)
			}

			begin = i

		case begin >= 0 && end < 0 && isEnd(toks, "CONNECTION"):
			end = i
		}
	}

	switch {
	case begin < 0:
		return nil, &loadError{file: cf.Name, line: 1, reason: "a connection file holds a CONNECTION block, and this one has none"}
	case end < 0:
		return nil, errAt(lines[begin], "the CONNECTION block has no END CONNECTION")
	}

	ld, err := readConnection(cf, lines[begin:end+1])
	if err != nil {
		return nil, err
	}

	ld.c.Written = ld.c.Command
	ld.c.Command = exchangeCommand(ld.c.Command, x.opts.Exchange)

	// The rest of the file is read as an included file is, the block's
	// lines blanked so the others keep their numbers.
	rest := slices.Clone(lines)
	for i := begin; i <= end; i++ {
		rest[i].text = ""
	}

	x.included[cf.Name] = true

	if _, err := x.collectLines(rest, "a connection file holds, outside its CONNECTION block,"); err != nil {
		return nil, err
	}

	return ld, nil
}

// isEnd says whether a line's tokens are END and word.
func isEnd(toks []lexeme, word string) bool {
	return len(toks) == 2 && !toks[0].string && !toks[1].string &&
		strings.EqualFold(toks[0].text, "END") && strings.EqualFold(toks[1].text, word)
}

// readConnection reads a CONNECTION block, block[0] being its first line
// and the last its END CONNECTION.
func readConnection(cf *ConnectionFile, block []srcLine) (*connLoad, error) {
	head, _, _ := lexLine(block[0].text)
	if len(head) != 2 || head[1].string || !isConnectionName(head[1].text) {
		return nil, errAt(block[0], "CONNECTION is written CONNECTION name, the name letters, digits, _, $, and -")
	}

	c := &Connection{Name: head[1].text, File: cf.Name}

	// A file named NAME.connection holds the connection NAME.
	if base := path.Base(strings.TrimPrefix(cf.Name, libraryPrefix)); strings.HasSuffix(strings.ToLower(base), ConnectionSuffix) {
		if want := base[:len(base)-len(ConnectionSuffix)]; !strings.EqualFold(want, c.Name) {
			return nil, errAt(block[0], "the CONNECTION in %s is named %s, as its file is, not %s", base, want, c.Name)
		}
	}

	ld := &connLoad{c: c}
	prefix := path.Base(strings.TrimPrefix(cf.Name, libraryPrefix)) + ":"

	var transportAt, targetAt, loginsAt, exchangeAt, connectAt, disconnectAt, haltedAt int

	// haltedWatch is the first WATCH ... HALTED's line, and haltedBlock
	// the HALTED block's (each's line 0 when there is none).
	var haltedWatch, haltedBlock srcLine

	body := block[1 : len(block)-1]

	for i := 0; i < len(body); i++ {
		ln := body[i]

		toks, _, err := lexLine(ln.text)
		if err != nil {
			return nil, errAt(ln, "%v", err)
		}

		if len(toks) == 0 {
			continue
		}

		word := firstWord(toks)

		once := func(at *int, what string) error {
			if *at != 0 {
				article := "a"
				if strings.ContainsRune("AEIOU", rune(what[0])) {
					article = "an"
				}

				return errAt(ln, "the CONNECTION has %s %s already, at line %d", article, what, *at)
			}

			*at = ln.line

			return nil
		}

		switch word {
		case "TRANSPORT":
			if err := once(&transportAt, "TRANSPORT"); err != nil {
				return nil, err
			}

			switch {
			case len(toks) == 2 && !toks[1].string && strings.EqualFold(toks[1].text, TransportGovax):
				c.Transport = TransportGovax
			case len(toks) == 3 && !toks[1].string && strings.EqualFold(toks[1].text, TransportCommand) &&
				toks[2].string && strings.TrimSpace(toks[2].text) != "":
				c.Transport, c.Command = TransportCommand, toks[2].text
			case len(toks) == 2 && !toks[1].string && strings.EqualFold(toks[1].text, TransportBrowser):
				c.Transport = TransportBrowser
			case len(toks) == 3 && !toks[1].string && strings.EqualFold(toks[1].text, TransportBrowser) &&
				toks[2].string && strings.TrimSpace(toks[2].text) != "":
				c.Transport, c.URL = TransportBrowser, strings.TrimSpace(toks[2].text)
			default:
				return nil, errAt(ln, "%s", transportForm)
			}

		case "TARGET":
			if err := once(&targetAt, "TARGET"); err != nil {
				return nil, err
			}

			if len(toks) != 2 || toks[1].string ||
				!strings.EqualFold(toks[1].text, TargetVMS) && !strings.EqualFold(toks[1].text, TargetGovax) {
				return nil, errAt(ln, "TARGET is followed by VMS or GOVAX")
			}

			c.Target = strings.ToUpper(toks[1].text)

		case "LOGINS":
			if err := once(&loginsAt, "LOGINS"); err != nil {
				return nil, err
			}

			n, err := strconv.Atoi(tokText(toks, 1))
			if len(toks) != 2 || toks[1].string || err != nil || n < 1 || n > 99 {
				return nil, errAt(ln, "LOGINS is followed by how many logins the connection allows at once, from 1 to 99")
			}

			c.Logins = n

		case "ACCOUNT":
			if len(toks) != 2 || toks[1].string || !isUserName(toks[1].text) {
				return nil, errAt(ln, "ACCOUNT is followed by a VMS user name: 1 to 12 letters, digits, _, and $")
			}

			name := strings.ToUpper(toks[1].text)
			if slices.Contains(c.Accounts, name) {
				return nil, errAt(ln, "the account %s is named already", name)
			}

			c.Accounts = append(c.Accounts, name)

		case "FORBID":
			if len(toks) != 3 || toks[1].string || toks[2].string || !strings.EqualFold(toks[1].text, "KEY") {
				return nil, errAt(ln, "FORBID is written FORBID KEY name, the name as KEY takes it")
			}

			fk, err := forbiddenKey(toks[2].text)
			if err != nil {
				return nil, errAt(ln, "%v", err)
			}

			c.Forbid = append(c.Forbid, fk)

		case "WATCH":
			w, err := connectionWatch(toks)
			if err != nil {
				return nil, errAt(ln, "%v", err)
			}

			w.Line, w.Label = ln.line, prefix+strconv.Itoa(ln.line)
			c.Watches = append(c.Watches, w)

			if w.Halted && haltedWatch.line == 0 {
				haltedWatch = ln
			}

		case "LOGGED":
			if len(toks) != 2 || toks[1].string || !strings.EqualFold(toks[1].text, "IN") {
				return nil, errAt(ln, "LOGGED IN stands alone on its line")
			}

			c.LoggedIn = true

		case "EXCHANGE":
			if err := once(&exchangeAt, "EXCHANGE"); err != nil {
				return nil, err
			}

			if err := readExchange(c, ln, toks); err != nil {
				return nil, err
			}

		case "CONNECT", "DISCONNECT", "HALTED":
			at := &connectAt
			switch word {
			case "DISCONNECT":
				at = &disconnectAt
			case "HALTED":
				at = &haltedAt
				haltedBlock = ln
			}

			if err := once(at, word); err != nil {
				return nil, err
			}

			if len(toks) != 1 {
				return nil, errAt(ln, "%s stands alone on its line", word)
			}

			end := -1

			for j := i + 1; j < len(body); j++ {
				if t, _, _ := lexLine(body[j].text); isEnd(t, word) {
					end = j

					break
				}
			}

			if end < 0 {
				return nil, errAt(ln, "the %s block has no END %s", word, word)
			}

			lines := slices.Clone(body[i+1 : end])
			for k := range lines {
				lines[k].conn = prefix
			}

			if err := checkConnBlock(word, lines); err != nil {
				return nil, err
			}

			switch word {
			case "CONNECT":
				ld.connect = lines
			case "DISCONNECT":
				ld.disconnect = lines
			default:
				ld.halted = lines
			}

			i = end

		case "END":
			return nil, errAt(ln, "%s, but no CONNECT, DISCONNECT, or HALTED block is open in the CONNECTION", strings.Join(tokWords(toks), " "))

		default:
			return nil, errAt(ln, "a CONNECTION holds %s, not %q", connectionWords, tokText(toks, 0))
		}
	}

	switch {
	case haltedWatch.line != 0 && haltedAt == 0:
		return nil, errAt(haltedWatch, "a WATCH ... HALTED needs a HALTED block in the CONNECTION, to leave the halted target by")
	case haltedAt != 0 && haltedWatch.line == 0:
		return nil, errAt(haltedBlock, "a HALTED block runs only after a WATCH ... HALTED, and the CONNECTION has none")
	}

	if c.Transport == "" {
		return nil, errAt(block[0], "the CONNECTION has no TRANSPORT: %s", strings.TrimPrefix(transportForm, "TRANSPORT is written "))
	}

	// govax itself, and its web terminal, are govax.
	if c.Target == "" {
		c.Target = TargetVMS
		if c.Transport != TransportCommand {
			c.Target = TargetGovax
		}
	}

	if c.Transport != TransportCommand && c.Target != TargetGovax {
		return nil, errAt(block[0], "a connection by TRANSPORT %s is to govax: its TARGET is GOVAX", c.Transport)
	}

	if c.Logins == 0 {
		c.Logins = 1
	}

	return ld, nil
}

// readExchange reads an EXCHANGE line: EXCHANGE CONTAINER "device"
// [BLOCKS n], or EXCHANGE TYPED.
func readExchange(c *Connection, ln srcLine, toks []lexeme) error {
	const form = `EXCHANGE is written EXCHANGE CONTAINER "device" [BLOCKS n] or EXCHANGE TYPED`

	switch {
	case len(toks) == 2 && isWord(toks[1], ExchangeTyped):
		c.Exchange = ExchangeTyped

		return nil

	case len(toks) != 3 && len(toks) != 5, !isWord(toks[1], ExchangeContainer), !toks[2].string:
		return errAt(ln, form)
	}

	device := strings.ToUpper(strings.TrimSpace(toks[2].text))
	if !strings.HasSuffix(device, ":") {
		device += ":"
	}

	if !isDeviceName(device) {
		return errAt(ln, "a container exchange's device is a VMS device's name, such as \"DUA1:\", not %q", toks[2].text)
	}

	c.Exchange, c.ExchangeDevice = ExchangeContainer, device

	if len(toks) == 5 {
		n, err := strconv.Atoi(toks[4].text)
		if !isWord(toks[3], "BLOCKS") || toks[4].string || err != nil || n < minExchangeBlocks || n > maxExchangeBlocks {
			return errAt(ln, "BLOCKS is followed by the exchange volume's size, from %d to %d blocks", minExchangeBlocks, maxExchangeBlocks)
		}

		c.ExchangeBlocks = n
	}

	return nil
}

// The sizes an exchange volume may have: big enough for a volume's
// structure and a file or two, and no bigger than an RA92.
const (
	minExchangeBlocks = 1000
	maxExchangeBlocks = 2940951
)

// isDeviceName says whether s, in capitals, is a device's name as an
// EXCHANGE gives one: letters, digits, "$", and "_", ending in a colon,
// with no directory.
func isDeviceName(s string) bool {
	name := strings.TrimSuffix(s, ":")
	if name == "" || strings.Contains(name, ":") {
		return false
	}

	for _, ch := range name {
		if !(ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '$' || ch == '_') {
			return false
		}
	}

	return true
}

// exchangeName finds <$EXCHANGE> in a TRANSPORT COMMAND, in any case.
var exchangeName = regexp.MustCompile(`(?i)<\$EXCHANGE>`)

// exchangeCommand is a TRANSPORT COMMAND with <$EXCHANGE> replaced by
// the exchange volume's host path, quoted for /bin/sh, or by nothing when
// the run has none.
func exchangeCommand(command, exchange string) string {
	quoted := ""
	if exchange != "" {
		quoted = "'" + strings.ReplaceAll(exchange, "'", `'\''`) + "'"
	}

	return exchangeName.ReplaceAllLiteralString(command, quoted)
}

// checkConnBlock checks a CONNECT, DISCONNECT, or HALTED block's lines as a
// file's are (checkBlocks), and refuses what only a script's top level,
// or a file's, may hold.
func checkConnBlock(word string, lines []srcLine) error {
	for _, ln := range lines {
		switch w := lineWord(ln.text); w {
		case "PROCEDURE", "INCLUDE", "SETUP", "RECOVER", "CLEANUP", "CASE", "CONNECTION", "CONNECT", "DISCONNECT", "HALTED", "REQUIRES":
			return errAt(ln, "a %s block can't hold %s", word, w)
		}
	}

	return checkBlocks(lines)
}

// tokText is the text of toks[i], or "" when there are fewer tokens.
func tokText(toks []lexeme, i int) string {
	if i < len(toks) {
		return toks[i].text
	}

	return ""
}

// tokWords is each token's text, a string in quotes again.
func tokWords(toks []lexeme) []string {
	words := make([]string, len(toks))
	for i, t := range toks {
		words[i] = t.text
		if t.string {
			words[i] = quote(t.text)
		}
	}

	return words
}

// isConnectionName says whether s can name a connection: a name as a
// procedure's is, or with "-" in it too (ssh-govax), since it is a
// file's name as well.
func isConnectionName(s string) bool {
	return s != "" && s[0] != '-' && isName(strings.ReplaceAll(s, "-", "_"))
}

// isUserName says whether s can be a VMS user name: 1 to 12 letters,
// digits, "_", and "$".
func isUserName(s string) bool {
	if len(s) < 1 || len(s) > 12 {
		return false
	}

	for i := range len(s) {
		c := s[i]
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '$') {
			return false
		}
	}

	return true
}

// connectionWatch reads a connection's WATCH line: WATCH "text" STOP,
// FAIL, or HALTED, the text in the key notation (no <$name>, since
// nothing is substituted in it).
func connectionWatch(toks []lexeme) (ConnectionWatch, error) {
	const form = `WATCH is written WATCH "text" STOP, WATCH "text" FAIL, or WATCH "text" HALTED`

	if len(toks) != 3 || !toks[1].string || toks[2].string {
		return ConnectionWatch{}, errors.New(form)
	}

	var stop, halted bool

	switch strings.ToUpper(toks[2].text) {
	case "STOP":
		stop = true
	case "HALTED":
		stop, halted = true, true
	case "FAIL":
	default:
		return ConnectionWatch{}, errors.New(form)
	}

	text, err := DecodeString(toks[1].text, nil)
	if err != nil {
		return ConnectionWatch{}, fmt.Errorf("the WATCH's text: %w", err)
	}

	if len(text) == 0 {
		return ConnectionWatch{}, errors.New("WATCH needs some text to watch for")
	}

	return ConnectionWatch{Text: text, Stop: stop, Halted: halted}, nil
}

// forbiddenKey reads FORBID KEY's name: any name KEY takes, its code a
// VT100's in the modes a session starts in (CTRL/x and the main
// keyboard's keys have one code in every mode).
func forbiddenKey(name string) (ForbiddenKey, error) {
	code, err := vtscreen.New(80, 24).Key(name)
	if err != nil || len(code) == 0 {
		return ForbiddenKey{}, fmt.Errorf("FORBID KEY names a key as KEY does, not %q", name)
	}

	return ForbiddenKey{Name: strings.ToUpper(name), code: code}, nil
}

// expandConnection is pass 2 over one of a connection's blocks: its lines
// expanded into a list of their own, each statement's Source the
// connection file.
func (x *expander) expandConnection(c *Connection, lines []srcLine) ([]*Statement, error) {
	saved := x.out
	x.out = nil
	x.inConn = c.File

	err := x.expandLines(lines, nil, nil)

	list := x.out
	x.out = saved
	x.inConn = ""

	return list, err
}

// checkForbidden refuses, when loading, a script statement that types a
// key its connection forbids: a KEY of it, or a TYPE or SEND whose text
// (the parts known before the run) holds its code. A statement of a
// procedure the connection file defines is the connection's, and may. A key typed from a
// match is checked when it is typed (Session.feed).
func checkForbidden(c *Connection, script string, sts []*Statement) error {
	if len(c.Forbid) == 0 {
		return nil
	}

	screen := vtscreen.New(80, 24)

	for _, st := range sts {
		if len(st.def.words) == 0 || st.fromConn {
			continue // a call's own statement, or one the connection's lines typed
		}

		var typed [][]byte

		switch st.def.words[0] {
		case "KEY":
			for _, k := range st.Keys {
				if code, err := screen.Key(k.Name); err == nil {
					typed = append(typed, code)
				}
			}

		case "TYPE", "SEND":
			if len(st.Strings) > 0 {
				if b, err := decode(st.Strings[0], values{}, true); err == nil {
					typed = append(typed, b)
				}
			}
		}

		for _, b := range typed {
			if fk, ok := c.forbids(b); ok {
				return &loadError{file: script, line: st.Line, reason: fmt.Sprintf(
					"%s types %s, which the connection %s forbids (FORBID KEY %s)", stmtLabel(st), fk.Name, c.Name, fk.Name)}
			}
		}
	}

	return nil
}

// forbids says which forbidden key, if any, keys holds.
func (c *Connection) forbids(keys []byte) (ForbiddenKey, bool) {
	if c == nil {
		return ForbiddenKey{}, false
	}

	for _, fk := range c.Forbid {
		if bytes.Contains(keys, fk.code) {
			return fk, true
		}
	}

	return ForbiddenKey{}, false
}
