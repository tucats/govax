package termscript

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Probes (docs/planning/PHASE-178 - running probes.md, Decisions 1 and
// 2): a probe is a directory holding a script, the files the script
// works on, and a small file of the script language, NAME.probe, that
// says what to send to VMS, what to run there, and what to bring back.
// It names no host, simulator, or password: those are the run's
// connection's (connection.go). The file holds one block:
//
//	! exit175.probe: Phase 175's exit probe.
//	PROBE exit175
//	    SCRIPT "exit175.script"           (any number; NAME.script if none)
//	    SEND "exit175.com"                (a host file to VMS, its name there the file's)
//	    SEND "ex175.mar" AS "EX175.MAR"   (or a name of its own)
//	    FETCH "EX175.EXE" AS "vax/ex175.exe" BINARY
//	    FETCH "*.TXT" AS "vax/"           (a wildcard: every match, into a directory)
//	    CAPTURE "vax/exit175.capture"     (vax/NAME.capture if none)
//	    ACCOUNT SYSTEM                    (the exchange's account; SYSTEM if none)
//	END PROBE
//
// The probe's name is its directory's, as a connection's is its file's.
// Host paths are from the probe's directory. A SEND or FETCH marked
// BINARY needs an exchange that carries a file's bytes, a container
// (Decision 3): a typed exchange carries text alone.
//
// LoadProbe loads the file with its scripts and the run's connection, as
// a run would, so that `govax probe --check` finds every error before
// anything starts (Decision 5).

// ProbeSuffix is a probe file's type.
const ProbeSuffix = ".probe"

// A ProbeFile is a probe's file as a run gives it to LoadProbe: its name,
// a host path (the directory its paths are from), and its text.
type ProbeFile struct {
	Name string
	Src  string
}

// A Probe is a loaded probe file.
type Probe struct {
	Name string // the PROBE's name, as written
	File string // the file's name, as the ProbeFile gave it

	// Scripts are the scripts' host paths, from the probe's directory, in
	// the order they run.
	Scripts []string

	Sends   []ProbeSend
	Fetches []ProbeFetch

	Capture string // the capture's host path, from the probe's directory
	Account string // the account the exchange is mounted and emptied as, in capitals
}

// A ProbeSend is one SEND: a host file, from the probe's directory, the
// name it has at VMS, and whether it is sent as bytes (BINARY) or as
// text.
type ProbeSend struct {
	Host, VMS string
	Binary    bool
	Line      int
}

// A ProbeFetch is one FETCH: a file at VMS (a wildcard brings back every
// match), the host path it comes back to (a directory for a wildcard),
// and whether it comes back as bytes.
type ProbeFetch struct {
	VMS, Host string
	Binary    bool
	Line      int
}

// NeedsContainer says whether the probe sends or fetches a file as bytes,
// which only a container exchange carries (Decision 3).
func (p *Probe) NeedsContainer() bool {
	return slices.ContainsFunc(p.Sends, func(s ProbeSend) bool { return s.Binary }) ||
		slices.ContainsFunc(p.Fetches, func(f ProbeFetch) bool { return f.Binary })
}

// Wildcard says whether a FETCH's VMS name has a wildcard.
func (f ProbeFetch) Wildcard() bool { return strings.ContainsAny(f.VMS, "*%") }

// Fetched are the host files there now for the probe's fetches by a
// typed exchange, each FETCH's host path from dir (the probe's directory,
// or LoadOptions.FetchDir): a name's file, and a wildcard's matches in
// its directory, which RECEIVE FILE names in lower case (a wildcard's %
// one character, as Glob's ?).
func (p *Probe) Fetched(dir string) []string {
	var found []string

	for _, f := range p.Fetches {
		host := filepath.FromSlash(f.Host)
		if !filepath.IsAbs(host) {
			host = filepath.Join(dir, host)
		}

		if !f.Wildcard() {
			if _, err := os.Stat(host); err == nil {
				found = append(found, host)
			}

			continue
		}

		pattern := strings.ReplaceAll(strings.ToLower(f.VMS), "%", "?")
		matches, _ := filepath.Glob(filepath.Join(host, pattern))
		found = append(found, matches...)
	}

	return found
}

// probeWords are the lines a PROBE block may hold, for its error.
const probeWords = "SCRIPT, SEND, FETCH, CAPTURE, and ACCOUNT"

// ParseProbe reads a probe file. An error is a SyntaxError at the line it
// was found on.
func ParseProbe(pf ProbeFile) (*Probe, error) {
	p, err := parseProbe(pf)
	if err != nil {
		if le, ok := err.(*loadError); ok {
			return nil, &SyntaxError{Script: le.file, Line: le.line, Reason: le.reason}
		}

		return nil, err
	}

	return p, nil
}

func parseProbe(pf ProbeFile) (*Probe, error) {
	lines := splitLines(pf.Name, pf.Src)

	var (
		p          *Probe
		begin, end = -1, -1
	)

	for i, ln := range lines {
		toks, _, err := lexLine(ln.text)
		if err != nil {
			return nil, errAt(ln, "%v", err)
		}

		switch word := firstWord(toks); {
		case len(toks) == 0:
			continue

		case begin < 0 && word == "PROBE":
			begin = i

		case begin >= 0 && end < 0 && isEnd(toks, "PROBE"):
			end = i

		case begin >= 0 && end < 0:
			continue // the block's own lines, read below

		case word == "PROBE":
			return nil, errAt(ln, "a probe file holds one PROBE block, and this one's begins at line %d", lines[begin].line)

		default:
			return nil, errAt(ln, "a probe file holds a PROBE block and comments, not %q", tokText(toks, 0))
		}
	}

	switch {
	case begin < 0:
		return nil, &loadError{file: pf.Name, line: 1, reason: "a probe file holds a PROBE block, and this one has none"}
	case end < 0:
		return nil, errAt(lines[begin], "the PROBE block has no END PROBE")
	}

	p, err := readProbe(pf, lines[begin:end+1])
	if err != nil {
		return nil, err
	}

	return p, nil
}

// readProbe reads a PROBE block, block[0] being its first line and the
// last its END PROBE.
func readProbe(pf ProbeFile, block []srcLine) (*Probe, error) {
	head, _, _ := lexLine(block[0].text)
	if len(head) != 2 || head[1].string || !isConnectionName(head[1].text) {
		return nil, errAt(block[0], "PROBE is written PROBE name, the name letters, digits, _, $, and -")
	}

	if len(head[1].text) > 39 {
		return nil, errAt(block[0], "a probe's name is its directory's at VMS too, and has at most 39 characters")
	}

	p := &Probe{Name: head[1].text, File: pf.Name}

	// The probe's name is its directory's.
	if dir := path.Base(path.Dir(toSlash(pf.Name))); dir != "." && dir != "/" && !strings.EqualFold(dir, p.Name) {
		return nil, errAt(block[0], "the PROBE in the directory %s is named %s, as its directory is, not %s", dir, dir, p.Name)
	}

	var captureAt, accountAt int

	for _, ln := range block[1 : len(block)-1] {
		toks, _, _ := lexLine(ln.text) // parseProbe has lexed every line
		if len(toks) == 0 {
			continue
		}

		switch word := firstWord(toks); word {
		case "SCRIPT":
			if len(toks) != 2 || !toks[1].string || strings.TrimSpace(toks[1].text) == "" {
				return nil, errAt(ln, `SCRIPT is written SCRIPT "file", the script's host path from the probe's directory`)
			}

			p.Scripts = append(p.Scripts, toks[1].text)

		case "SEND":
			s, err := readSend(ln, toks)
			if err != nil {
				return nil, err
			}

			if i := slices.IndexFunc(p.Sends, func(o ProbeSend) bool { return o.VMS == s.VMS }); i >= 0 {
				return nil, errAt(ln, "the file %s is sent already, at line %d", s.VMS, p.Sends[i].Line)
			}

			p.Sends = append(p.Sends, s)

		case "FETCH":
			f, err := readFetch(ln, toks)
			if err != nil {
				return nil, err
			}

			p.Fetches = append(p.Fetches, f)

		case "CAPTURE":
			if captureAt != 0 {
				return nil, errAt(ln, "the PROBE has a CAPTURE already, at line %d", captureAt)
			}

			if len(toks) != 2 || !toks[1].string || strings.TrimSpace(toks[1].text) == "" {
				return nil, errAt(ln, `CAPTURE is written CAPTURE "file", the capture's host path from the probe's directory`)
			}

			captureAt, p.Capture = ln.line, toks[1].text

		case "ACCOUNT":
			if accountAt != 0 {
				return nil, errAt(ln, "the PROBE has an ACCOUNT already, at line %d", accountAt)
			}

			if len(toks) != 2 || toks[1].string || !isUserName(toks[1].text) {
				return nil, errAt(ln, "ACCOUNT is followed by a VMS user name: 1 to 12 letters, digits, _, and $")
			}

			accountAt, p.Account = ln.line, strings.ToUpper(toks[1].text)

		default:
			return nil, errAt(ln, "a PROBE holds %s, not %q", probeWords, tokText(toks, 0))
		}
	}

	if len(p.Scripts) == 0 {
		p.Scripts = []string{p.Name + ".script"}
	}

	if p.Capture == "" {
		p.Capture = "vax/" + p.Name + ".capture"
	}

	if p.Account == "" {
		p.Account = "SYSTEM"
	}

	return p, nil
}

// readSend reads SEND "host" [AS "VMSNAME"] [BINARY].
func readSend(ln srcLine, toks []lexeme) (ProbeSend, error) {
	const form = `SEND is written SEND "host" [AS "NAME.TYPE"] [BINARY]`

	if len(toks) < 2 || !toks[1].string || strings.TrimSpace(toks[1].text) == "" {
		return ProbeSend{}, errAt(ln, form)
	}

	s := ProbeSend{Host: toks[1].text, Line: ln.line}
	rest := toks[2:]

	if len(rest) >= 2 && isWord(rest[0], "AS") {
		if !rest[1].string {
			return ProbeSend{}, errAt(ln, form)
		}

		s.VMS, rest = rest[1].text, rest[2:]
	}

	if len(rest) == 1 && isWord(rest[0], "BINARY") {
		s.Binary, rest = true, nil
	}

	if len(rest) != 0 {
		return ProbeSend{}, errAt(ln, form)
	}

	if s.VMS == "" {
		s.VMS = path.Base(toSlash(s.Host))
	}

	s.VMS = strings.ToUpper(s.VMS)
	if !isVMSFileName(s.VMS, false) {
		return ProbeSend{}, errAt(ln, "a file sent is named at VMS NAME.TYPE, each part up to 39 letters, digits, _, $, and -, not %s", s.VMS)
	}

	return s, nil
}

// readFetch reads FETCH "VMSNAME" AS "host" [BINARY].
func readFetch(ln srcLine, toks []lexeme) (ProbeFetch, error) {
	const form = `FETCH is written FETCH "NAME.TYPE" AS "host" [BINARY]`

	if len(toks) < 4 || !toks[1].string || !isWord(toks[2], "AS") || !toks[3].string ||
		strings.TrimSpace(toks[3].text) == "" {
		return ProbeFetch{}, errAt(ln, form)
	}

	f := ProbeFetch{VMS: strings.ToUpper(toks[1].text), Host: toks[3].text, Line: ln.line}

	switch rest := toks[4:]; {
	case len(rest) == 1 && isWord(rest[0], "BINARY"):
		f.Binary = true
	case len(rest) != 0:
		return ProbeFetch{}, errAt(ln, form)
	}

	if !isVMSFileName(f.VMS, true) {
		return ProbeFetch{}, errAt(ln, "a file fetched is named at VMS NAME.TYPE, each part up to 39 letters, digits, _, $, -, and the wildcards * and %%, not %s", f.VMS)
	}

	if f.Wildcard() && !strings.HasSuffix(f.Host, "/") {
		return ProbeFetch{}, errAt(ln, `a FETCH with a wildcard brings back every match into a directory: its host path ends with "/", as "vax/" does`)
	}

	return f, nil
}

// isWord says whether a token is the word w, in any case.
func isWord(t lexeme, w string) bool { return !t.string && strings.EqualFold(t.text, w) }

// isVMSFileName says whether s, in capitals, is a file's name at VMS as a
// probe names one: NAME.TYPE, with no device, directory, or version, each
// part up to 39 letters, digits, "_", "$", and "-" (and "*" and "%" when
// wild). The name may be empty, the type not.
func isVMSFileName(s string, wild bool) bool {
	name, typ, ok := strings.Cut(s, ".")
	if !ok || typ == "" || len(name) > 39 || len(typ) > 39 || strings.Contains(typ, ".") {
		return false
	}

	for _, c := range name + typ {
		switch {
		case c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_', c == '$', c == '-':
		case wild && (c == '*' || c == '%'):
		default:
			return false
		}
	}

	return true
}

// toSlash is a host path with its separators "/", for path's functions.
func toSlash(p string) string { return strings.ReplaceAll(p, `\`, "/") }

// A LoadedProbe is a probe file loaded with its scripts and the run's
// connection: each script as ParseWith loads it, in order, and the
// probe's own steps around them (Decision 2).
type LoadedProbe struct {
	Probe   *Probe
	Scripts []*Script

	// Connection is the run's connection, nil for none: its CONNECT
	// runs before probe in, its DISCONNECT after probe out.
	Connection *Connection

	// Mount, In, Out, and Dismount are the probe's own steps, labelled
	// with the probe file's name ("exit175.probe:2"), each logging in as
	// the probe's account first. Mount mounts a container exchange; In
	// makes the probe's directory the scripts' default (and, typed, sends
	// its files), before the first script; Out (typed, fetching its
	// files) puts the directory away, however the scripts ended; Dismount
	// dismounts the container. Mount and Dismount are empty for a typed
	// exchange, and every list but In for a run with none. A run of
	// several probes with one exchange (--keep-connected, ProbeRun) runs
	// the first's Mount and the last's Dismount only.
	Mount, In, Out, Dismount []*Statement

	passwords []string
}

// Passwords are the accounts whose passwords the probe's run types, each
// once: its connection's, its steps', and its scripts'.
func (lp *LoadedProbe) Passwords() []string { return slices.Clone(lp.passwords) }

// ExchangeLabel is the volume label of a container exchange: the volume
// govax builds and the label VMS mounts it by.
const ExchangeLabel = "PROBES"

// The procedures probe.inc defines, which a probe's steps call
// (library/probe.inc).
const (
	probeInc         = "probe.inc"
	exchangeMount    = "EXCHANGE_MOUNT"
	exchangeDismount = "EXCHANGE_DISMOUNT"
	probeDirectory   = "PROBE_DIRECTORY"
	probeDone        = "PROBE_DONE"
	typedDirectory   = "TYPED_DIRECTORY"
	typedSend        = "TYPED_SEND"
	typedDone        = "TYPED_DONE"
)

// The procedures each exchange's steps call, in the order probe.inc
// defines them: a connection that replaces them replaces all of its
// exchange's.
var (
	containerProcedures = []string{exchangeMount, probeDirectory, probeDone, exchangeDismount}
	typedProcedures     = []string{typedDirectory, typedSend, typedDone}
)

// stepColumns is the screen's width TYPE FILE checks a probe's sent
// lines against: none to speak of. A line typed into CREATE becomes one
// record however the terminal's echo wraps it (testdata/xch178's L01, a
// line of 300 at a width of 80), so a file's long lines are sent as they
// are.
const stepColumns = 1 << 16

// The probe's lists, in the order they run: probeSteps.lists' and
// Script.probeSteps' indexes.
const (
	probeMount = iota
	probeIn
	probeOut
	probeDismount
	probeLists // how many there are
)

// probeSteps are a probe's steps as text for the expander: its lists,
// each as lines of the script language, read as a connection's CONNECT
// and DISCONNECT are, their labels and Source the probe file's.
type probeSteps struct {
	file  string   // the probe file's name
	line  int      // its PROBE line, where an error in a step is reported
	procs []string // the procedures the steps call, which probe.inc defines
	lists [probeLists][]srcLine
}

// LoadProbe loads a probe file, then each of its scripts, read by opts'
// ReadFile from the probe's directory, with opts (the run's connection,
// its target, its console, its exchange), then the probe's own steps
// (Decision 2). Every error is a SyntaxError (or a RequirementError)
// naming the file it was found in; one in the steps, or a probe that
// needs an exchange the connection hasn't got, is the probe file's.
func LoadProbe(pf ProbeFile, opts LoadOptions) (*LoadedProbe, error) {
	p, err := ParseProbe(pf)
	if err != nil {
		return nil, err
	}

	read := opts.ReadFile
	if read == nil {
		read = HostFile
	}

	lp := &LoadedProbe{Probe: p}

	// Each file sent is there to send, so --check finds one that isn't.
	for _, s := range p.Sends {
		if _, _, err := read(s.Host, pf.Name); err != nil {
			return nil, &SyntaxError{Script: pf.Name, Line: s.Line, Reason: fmt.Sprintf("the file %s can't be read", s.Host)}
		}
	}

	for _, name := range p.Scripts {
		file, src, err := read(name, pf.Name)
		if err != nil {
			return nil, &SyntaxError{Script: pf.Name, Line: scriptLine(pf, name), Reason: fmt.Sprintf("the script %s can't be read", name)}
		}

		o := opts
		o.ReadFile = read

		sc, err := ParseWith(file, src, o)
		if err != nil {
			return nil, err
		}

		lp.Scripts = append(lp.Scripts, sc)

		if lp.Connection == nil {
			lp.Connection = sc.Connection
		}
	}

	steps, err := probeText(pf, p, lp.Connection, opts.FetchDir)
	if err != nil {
		return nil, err
	}

	// The steps are loaded as a script of nothing would be, with the
	// connection, so that its procedures (a probe.inc of its own) are
	// theirs.
	o := opts
	o.ReadFile, o.probe = read, steps

	sc, err := ParseWith(pf.Name, "", o)
	if err != nil {
		return nil, err
	}

	lp.Mount, lp.In = sc.probeSteps[probeMount], sc.probeSteps[probeIn]
	lp.Out, lp.Dismount = sc.probeSteps[probeOut], sc.probeSteps[probeDismount]

	lists := [][]*Statement{lp.Mount, lp.In}
	if c := lp.Connection; c != nil {
		lists = [][]*Statement{c.Connect, lp.Mount, lp.In}
	}

	for _, s := range lp.Scripts {
		lists = append(lists, s.Statements)
	}

	lists = append(lists, lp.Out, lp.Dismount)
	if c := lp.Connection; c != nil {
		lists = append(lists, c.Disconnect)
	}

	lp.passwords = passwordAccounts(lists...)

	return lp, nil
}

// probeText writes a probe's steps for its connection's exchange. A
// container's:
//
//	LOGIN SYSTEM                                         (mount)
//	EXCHANGE_MOUNT "DUA1:" "PROBES" "<$EXCHANGE>"
//
//	LOGIN SYSTEM                                         (probe in)
//	PROBE_DIRECTORY "DUA1:[EXIT175]"
//
//	LOGIN SYSTEM                                         (probe out)
//	PROBE_DONE
//
//	LOGIN SYSTEM                                         (dismount)
//	EXCHANGE_DISMOUNT "DUA1:"
//
// A LOGIN of the account the session is logged in as already does
// nothing, so in a run of one probe only the first types anything.
//
// A typed one's, each file sent typed into CREATE in the probe's
// directory under the account's login directory, and each one fetched
// typed back:
//
//	LOGIN SYSTEM                                         (probe in)
//	TYPED_DIRECTORY "EXIT175"
//	TYPED_SEND "EXIT175.COM" "exit175.com"
//
//	LOGIN SYSTEM                                         (probe out)
//	RECEIVE FILE "EX175.MAP" INTO "testdata/exit175/vax/ex175.map"
//	TYPED_DONE
//
// With no exchange, probe in is the LOGIN alone and probe out nothing; a
// probe that sends or fetches a file then can't run. A BINARY file
// can't travel by a typed exchange. A FETCH's host path is from fetchDir,
// or the probe file's directory when it is "".
func probeText(pf ProbeFile, p *Probe, c *Connection, fetchDir string) (*probeSteps, error) {
	at := probeLine(pf)
	fail := func(line int, format string, args ...any) error {
		return &SyntaxError{Script: pf.Name, Line: line, Reason: fmt.Sprintf(format, args...)}
	}

	exchange, conn := "", "the run"
	if c != nil {
		exchange, conn = c.Exchange, "the connection "+c.Name
	}

	files := len(p.Sends) > 0 || len(p.Fetches) > 0

	switch {
	case exchange == "" && files:
		return nil, fail(at, "the probe sends or fetches files, and %s has no exchange (an EXCHANGE line) to move them", conn)

	case exchange == ExchangeTyped && p.NeedsContainer():
		line := at

		for _, s := range p.Sends {
			if s.Binary {
				line = s.Line

				break
			}
		}

		for _, f := range p.Fetches {
			if f.Binary && (line == at || f.Line < line) {
				line = f.Line
			}
		}

		return nil, fail(line, "a BINARY file travels in a container exchange, and %s's is typed", conn)
	}

	login := "LOGIN " + p.Account
	in := []string{login}

	var (
		mount, out, dismount []string
		procs                []string
	)

	switch exchange {
	case ExchangeContainer:
		dir := c.ExchangeDevice + "[" + strings.ToUpper(p.Name) + "]"

		mount = []string{login,
			fmt.Sprintf("%s %s %s \"<$EXCHANGE>\"", exchangeMount, quote(c.ExchangeDevice), quote(ExchangeLabel))}
		in = append(in, fmt.Sprintf("%s %s", probeDirectory, quote(dir)))
		out = []string{login, probeDone}
		dismount = []string{login, fmt.Sprintf("%s %s", exchangeDismount, quote(c.ExchangeDevice))}
		procs = containerProcedures

	case ExchangeTyped:
		if fetchDir == "" {
			fetchDir = filepath.Dir(pf.Name)
		}

		in = append(in, fmt.Sprintf("%s %s", typedDirectory, quote(strings.ToUpper(p.Name))))
		for _, s := range p.Sends {
			in = append(in, fmt.Sprintf("%s %s %s", typedSend, quote(s.VMS), quote(s.Host)))
		}

		out = []string{login}
		for _, f := range p.Fetches {
			host := f.Host
			if !filepath.IsAbs(host) {
				host = filepath.Join(fetchDir, filepath.FromSlash(host))
			}

			out = append(out, fmt.Sprintf("RECEIVE FILE %s INTO %s", quote(f.VMS), quote(host)))
		}

		out = append(out, typedDone)
		procs = typedProcedures
	}

	prefix := path.Base(toSlash(pf.Name)) + ":"
	steps := &probeSteps{file: pf.Name, line: at, procs: procs}
	line := 0

	// The lists are numbered on from one another, so each step's label
	// is its own.
	for i, text := range [probeLists][]string{mount, in, out, dismount} {
		for _, t := range text {
			line++
			steps.lists[i] = append(steps.lists[i], srcLine{file: pf.Name, line: line, text: t, conn: prefix})
		}
	}

	return steps, nil
}

// probeLine is the line of a probe file's PROBE.
func probeLine(pf ProbeFile) int {
	for _, ln := range splitLines(pf.Name, pf.Src) {
		if toks, _, _ := lexLine(ln.text); firstWord(toks) == "PROBE" {
			return ln.line
		}
	}

	return 1
}

// expandProbe expands one of a probe's steps as a connection's block is
// expanded, probe.inc's procedures defined first unless the connection
// or the script defines them. An error in a step is the probe file's, at
// its PROBE line, since the step's lines are govax's, not the file's.
func (x *expander) expandProbe(steps *probeSteps, lines []srcLine) ([]*Statement, error) {
	if len(lines) == 0 {
		return nil, nil
	}

	if err := x.loadProbeInc(lines[0], steps.procs); err != nil {
		return nil, err
	}

	saved, columns := x.out, x.columns
	x.out, x.columns = nil, stepColumns
	x.inConn = steps.file

	err := x.expandLines(lines, nil, nil)

	list := x.out
	x.out, x.columns = saved, columns
	x.inConn = ""

	var le *loadError
	if errors.As(err, &le) && le.file == steps.file {
		le.line = steps.line
		le.reason = "the probe's own steps: " + le.reason
	}

	return list, err
}

// loadProbeInc makes the procedures a probe's steps call (procs, its
// exchange's) defined: by the connection or the script, all of them, or
// else by the library's probe.inc.
func (x *expander) loadProbeInc(ln srcLine, procs []string) error {
	var have, missing []string

	for _, name := range procs {
		if x.procs[name] != nil {
			have = append(have, name)
		} else {
			missing = append(missing, name)
		}
	}

	switch {
	case len(missing) == 0:
		return nil
	case len(have) > 0:
		p := x.procs[have[0]]

		return errAt(ln, "%s is defined at line %d of %s, but not %s: a connection or a script that replaces %s's procedures defines all of them",
			p.name, p.line, p.file, andWords(missing), probeInc)
	}

	file := libraryPrefix + probeInc
	if x.included[file] {
		return nil
	}

	src, ok := LibraryFile(probeInc)
	if !ok {
		return errAt(ln, "govax's library has no %s", probeInc)
	}

	x.included[file] = true

	_, err := x.collect(file, src, true)

	return err
}

// scriptLine is the line of a probe file's SCRIPT that names a script, 1
// when none does (the default NAME.script).
func scriptLine(pf ProbeFile, name string) int {
	for _, ln := range splitLines(pf.Name, pf.Src) {
		toks, _, _ := lexLine(ln.text)
		if len(toks) == 2 && firstWord(toks) == "SCRIPT" && toks[1].text == name {
			return ln.line
		}
	}

	return 1
}
