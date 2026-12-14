package termscript

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// RECEIVE FILE (docs/planning/PHASE-178 - running probes.md, Decision 3):
// a typed exchange's way of bringing a file back from VMS. It types the
// file at DCL and writes what comes between the command's echo and DCL's
// next prompt to a host file, a line for each record:
//
//	RECEIVE FILE "EX175.MAP" INTO "/path/to/probe/vax/ex175.map"
//	RECEIVE FILE "*.TXT" INTO "/path/to/probe/vax/"    (each match, into a directory)
//
// What the terminal driver does to a file's bytes depends on the
// terminal's settings: a tab expanded unless /TAB, a long record wrapped
// unless /NOWRAP, a form feed turned into line feeds unless /FORM. So
// RECEIVE FILE first reads the settings with SHOW TERMINAL, sets
// /TAB/NOWRAP/FORM/WIDTH=255 (under which VMS 7.1 gave a file's bytes
// back exactly, each record ended by CR LF: testdata/xch178's T02), types
// each file and asks $STATUS of it, and puts the settings back. A
// wildcard is listed first, with DIRECTORY/NOHEADING/NOTRAILING, and
// each match comes back as NAME.TYPE in lower case.
//
// Each command waits for DCL's prompt, "$ " with the NUL before it that
// DCL writes (dcl.inc): a probe's steps run at DCL's own prompt, so SET
// PROMPT in a probe's script must be undone by its CLEANUP. A file that
// can't be typed doesn't stop the others; the statement fails at the
// end, naming each one that didn't come back.
//
// Like TYPE PASSWORD, RECEIVE FILE stands only where govax writes it: in
// a probe's own steps (probe.go) and in the library's files, since it
// writes host files. Its host path is the one the probe loader worked
// out, from the probe's directory (or LoadOptions.FetchDir).

// receivePrompt is DCL's prompt as VMS's DCL writes it, and govax's at a
// driven terminal: a carriage return, a NUL, then "$ ".
const receivePrompt = "\r\x00$ "

// receiveSettings is what RECEIVE FILE sets the terminal to while files
// come back.
const receiveSettings = "SET TERMINAL/TAB/NOWRAP/FORM/WIDTH=255"

// receiveFileDef is RECEIVE FILE's row.
var receiveFileDef = &stmtDef{words: []string{"RECEIVE", "FILE"}, args: []argKind{argString, argWord, argString},
	choices: []string{"INTO"}, quals: timeoutQual, run: func(s *Session, st *Statement) error {
		return s.receiveFile(st.Strings[0], st.Strings[1], st.timeout(s))
	}}

// mayReceive says whether a line may hold RECEIVE FILE: one of a probe's
// own steps, or of a library file.
func (x *expander) mayReceive(ln srcLine) bool {
	return x.opts.probe != nil && ln.file == x.opts.probe.file && x.inConn == x.opts.probe.file ||
		strings.HasPrefix(ln.file, libraryPrefix)
}

// terminalSettings are the settings SHOW TERMINAL showed that RECEIVE
// FILE changes, to be put back.
type terminalSettings struct {
	width          int
	tab, wrap, frm bool
}

// command puts the settings back: SET TERMINAL with each one.
func (t terminalSettings) command() string {
	no := func(on bool) string {
		if on {
			return ""
		}

		return "NO"
	}

	return fmt.Sprintf("SET TERMINAL/WIDTH=%d/%sTAB/%sWRAP/%sFORM", t.width, no(t.tab), no(t.wrap), no(t.frm))
}

// The parts of SHOW TERMINAL's display RECEIVE FILE reads.
var (
	showWidth = regexp.MustCompile(`Width:\s*(\d+)`)
	showWord  = regexp.MustCompile(`(No )?\b(Tab|Wrap|Form)\b`)
)

// readSettings reads SHOW TERMINAL's display.
func readSettings(display []byte) (terminalSettings, bool) {
	m := showWidth.FindSubmatch(display)
	if m == nil {
		return terminalSettings{}, false
	}

	t := terminalSettings{}
	t.width, _ = strconv.Atoi(string(m[1]))

	seen := 0

	for _, w := range showWord.FindAllSubmatch(display, -1) {
		on := len(w[1]) == 0

		switch string(w[2]) {
		case "Tab":
			t.tab = on
		case "Wrap":
			t.wrap = on
		case "Form":
			t.frm = on
		}

		seen++
	}

	return t, seen >= 3
}

// statusValue reads SHOW SYMBOL $STATUS's display, `$STATUS == "%X00000001"`.
var statusValue = regexp.MustCompile(`\$STATUS == "%X([0-9A-Fa-f]{8})"`)

// receiveFile carries out RECEIVE FILE name INTO host.
func (s *Session) receiveFile(name, host string, timeout time.Duration) error {
	s.begin(nil)

	display, err := s.dclCommand("SHOW TERMINAL", timeout)
	if err != nil {
		return err
	}

	saved, ok := readSettings(display)
	if !ok {
		return s.fail("SHOW TERMINAL's display can't be read, so the terminal's settings can't be kept")
	}

	if _, err := s.dclCommand(receiveSettings, timeout); err != nil {
		return err
	}

	names, targets := []string{name}, []string{host}

	var missing []string

	if strings.ContainsAny(name, "*%") {
		names, targets = nil, nil

		listing, err := s.dclCommand("DIRECTORY/NOHEADING/NOTRAILING "+name, timeout)
		if err != nil {
			return err
		}

		for _, found := range listedFiles(listing) {
			names = append(names, found)
			targets = append(targets, filepath.Join(host, strings.ToLower(found)))
		}

		if len(names) == 0 {
			missing = append(missing, name+" (no file matches it)")
		}
	}

	for i, n := range names {
		why, err := s.receiveOne(n, targets[i], timeout)
		if err != nil {
			return err
		}

		if why != "" {
			missing = append(missing, n+" ("+why+")")
		}
	}

	if _, err := s.dclCommand(saved.command(), timeout); err != nil {
		return err
	}

	if len(missing) > 0 {
		return s.fail("not received: " + strings.Join(missing, ", "))
	}

	return nil
}

// receiveOne types one file and writes it to host. It returns why the
// file didn't come back, "" when it did, and an error when the session
// failed (a wait not met).
func (s *Session) receiveOne(name, host string, timeout time.Duration) (string, error) {
	out, err := s.dclCommand("TYPE "+name, timeout)
	if err != nil {
		return "", err
	}

	status, err := s.dclCommand("SHOW SYMBOL $STATUS", timeout)
	if err != nil {
		return "", err
	}

	m := statusValue.FindSubmatch(status)
	if m == nil {
		return "SHOW SYMBOL $STATUS can't be read", nil
	}

	if v, _ := strconv.ParseUint(string(m[1]), 16, 32); v&1 == 0 {
		return "TYPE's status was %X" + strings.ToUpper(string(m[1])), nil
	}

	if err := os.MkdirAll(filepath.Dir(host), 0o700); err != nil {
		return "its host directory can't be made", nil
	}

	if err := os.WriteFile(host, typedRecords(out), 0o600); err != nil {
		return "its host file can't be written", nil
	}

	return "", nil
}

// typedRecords turns what TYPE sent into a host text file: each record,
// ended by CR LF at the terminal, a line ended by LF. VMS starts the
// first record with a CR after the command's echo; govax doesn't.
func typedRecords(out []byte) []byte {
	out = bytes.TrimPrefix(out, []byte("\r"))

	return bytes.ReplaceAll(out, []byte("\r\n"), []byte("\n"))
}

// listedFiles are the files DIRECTORY/NOHEADING/NOTRAILING listed, one
// to a line, each as NAME.TYPE with no device, directory, or version.
func listedFiles(listing []byte) []string {
	var out []string

	for line := range strings.SplitSeq(string(listing), "\n") {
		line = strings.TrimSpace(strings.Trim(line, "\r"))
		if line == "" || strings.HasPrefix(line, "%") || strings.HasPrefix(line, "-") {
			continue
		}

		if i := strings.LastIndexAny(line, "]>"); i >= 0 {
			line = line[i+1:]
		}

		line, _, _ = strings.Cut(line, ";")
		if line != "" {
			out = append(out, line)
		}
	}

	return out
}

// dclCommand types a DCL command once DCL reads (on a terminal that
// knows), waits for DCL's prompt after it, and returns what came between
// the command's echo and the prompt.
func (s *Session) dclCommand(command string, timeout time.Duration) ([]byte, error) {
	describe := func() string { return "RECEIVE FILE's " + command }

	if s.knowsInput() {
		if err := s.waitInput(describe, timeout); err != nil {
			return nil, err
		}
	}

	s.Pump()
	start := len(s.raw)
	s.mark = max(s.mark, start)

	if err := s.typeLine([]byte(command)); err != nil {
		return nil, err
	}

	if err := s.waitFor(describe, receivePrompt, timeout); err != nil {
		return nil, err
	}

	out := s.raw[start : s.mark-len(receivePrompt)]

	// The echo: the command, then the CR LF that ends its line.
	if i := bytes.Index(out, []byte(command)); i >= 0 {
		out = out[i+len(command):]
	}

	return bytes.Clone(bytes.TrimPrefix(out, []byte("\r\n"))), nil
}
