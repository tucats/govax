package dclshell

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// DCL's file I/O (docs/planning/PHASE-50 - DCL command procedures.md, subtask 17):
// OPEN, READ, WRITE, CLOSE, and INQUIRE, as the DCL Dictionary describes
// them, with what VMS 7.3 showed in testdata/dcl50's probes.
//
//	$ OPEN/READ IN DATA.DAT
//	$ LOOP:
//	$ READ/END_OF_FILE=DONE IN RECORD
//	$ WRITE SYS$OUTPUT "Read: ", RECORD
//	$ GOTO LOOP
//	$ DONE:
//	$ CLOSE IN
//
// OPEN opens a file (rms.Session.OpenDCLFile: on a mounted volume, or on
// the host) as a process-permanent file (docs/planning/PHASE-71 - process-permanent
// files.md, subtask 7), and defines a logical name for it in the process
// table, in supervisor mode, CONFINE, TERMINAL, as the file's
// process-permanent string: ESC, 0, its IFI word, and the volume's
// physical device name with the node's, without a colon ("_GOVAX$DUA0",
// as VMS 7.1's was "_SIMVAX$DUA1", testdata/ppf71; a host file's is its
// path), which SHOW LOGICAL shows. The word carries the record attributes
// of DCL's open: none for OPEN/READ (%X8005), PRN for an open that writes
// (%X8106). The logical name is the way to the file: READ, WRITE, CLOSE,
// and TYPE reach it through the name (by the IFI in its string), and once
// the name is deassigned they can't (VMS 7.3, F11), though the file stays
// open. An image reaches it the same way, an indirect $OPEN or $CREATE of
// the name (rms's ppfaccess.go), and reads or writes the one stream DCL
// does, in turn (VMS 7.1, testdata/ppf71's part F). A file stays open
// until CLOSE closes it, whatever command level opened it: a procedure
// that ends with a file open leaves it open, and govax closes what is
// left when it ends. A name OPEN already has a file for gets no other,
// with no message (the DCL Dictionary; VMS 7.3's READ then read the first
// file, F3).
//
// READ name symbol reads the file's next record into a local symbol of
// the current command level, as it is: no uppercasing, no compression,
// no substitution. WRITE name item[,...] writes one record, the values
// of DCL expressions joined; without /SYMBOL, an item longer than 255
// characters is CLI$_TKNOVF (F10). CLOSE closes the file and deassigns
// its logical name. TYPE of the name types the file's records from where
// READ has got to, and leaves it at the end (VMS 7.3, F2).
//
// The other process-permanent files need no OPEN: READ and WRITE find
// them as they find OPEN's, by the IFI in the string a name leads to,
// through logical names too, but not with a colon (VMS 7.3's WRITE
// SYS$OUTPUT: was CLI$_UNDFIL, F6). READ SYS$INPUT in a command procedure
// reads the procedure's next record, whatever it is (a "$" record, or an
// EOD, VMS 7.3 showed: testdata/dcl50's I6); READ of the terminal's
// entries (SYS$INPUT at level 0, SYS$COMMAND) reads the terminal,
// prompting with /PROMPT's string ("Data:" and a tab without one, Q6);
// WRITE SYS$OUTPUT writes where DCL's own output goes (the procedure's
// /OUTPUT file, the terminal, a subprocess's log), and WRITE SYS$ERROR
// and SYS$COMMAND to their entries (the terminal even under /OUTPUT,
// Q11). A name that leads to no entry of the process's is CLI$_UNDFIL.
//
// A failure is an RMS status. OPEN's is shown as DCL shows a procedure
// it can't open (VMS 7.3, F3):
//
//	%DCL-E-OPENIN, error opening DUA0:[WORK]NOSUCH.DAT; as input
//	-RMS-E-FNF, file not found
//
// (OPENOUT, "as output", for a new file only), with $STATUS the RMS
// status, its message marked shown (bit 28), even when /ERROR goes to its
// label. READ's and WRITE's are the RMS message alone, and $STATUS the
// RMS status without bit 28 (F2, F4, F5). /ERROR=label goes to the label
// instead, with $STATUS the status and no message, and the level's ON
// action not taken; READ's /END_OF_FILE=label does the same for RMS$_EOF.
// A READ that fails leaves its symbol as it was. Success leaves $STATUS
// %X00000001 after OPEN (and INQUIRE), CLI$_NORMAL after READ (and an
// OPEN passed over), RMS$_NORMAL after WRITE and CLOSE. A READ, WRITE, or
// CLOSE of a name OPEN didn't define is CLI$_UNDFIL, which CLOSE/NOLOG
// doesn't show, its status CLI$_NORMAL then.
//
// INQUIRE symbol [prompt] asks the terminal (SYS$COMMAND) for a value,
// prompting with the prompt, or the symbol's name, and ": "
// (/NOPUNCTUATION leaves that out); the reply is substituted ('X') and
// then treated as a string assignment's value is (dclText), and goes in
// a local symbol, or with /GLOBAL a global one. With procedure
// verification on, the substituted reply is shown on the procedure's
// output (Q1, Q11); at Ctrl/Z the value is "", and nothing is shown.
//
// Indexed files (docs/planning/PHASE-88 - keyed index files.md, subtask 9): READ's
// /KEY, /INDEX, /MATCH, /DELETE, and /NOLOCK (readQualifiers) go to the
// file's stream (keyedStream), and rms's dclkeyed.go turns them, WRITE, and
// WRITE/UPDATE into the record services a program would call, records locked
// as RMS locks them. Not here: record locking on the other organizations
// (/NOLOCK changes nothing there), and WRITE's 1024-byte record buffer.
//
// READ/TIME_OUT=n (docs/planning/PHASE-189 - READ time out.md) limits a
// read of the terminal: n seconds, 0 to 255, from the prompt to the
// first key and then between keys, as a $QIO read's IO$M_TIMED limits
// it (corevms.TerminalReadOptions.Timed). When the time runs out the
// READ fails with RMS$_TMO, its symbol left as it was, and /ERROR's
// label is taken. A read of a file, or of a procedure's data lines,
// has no limit.

// The RMS statuses DCL's file I/O reports.
var (
	rmsNormalStatus = vmsdef.Symbols["RMS$_NORMAL"]

	// rmsControlOStatus is RMS$_CONTROLO, "terminal output ignored due
	// to Ctrl/O": a $PUT's success when the terminal took none of it.
	rmsControlOStatus = vmsdef.Symbols["RMS$_CONTROLO"]
	rmsEOFStatus      = vmsdef.Symbols["RMS$_EOF"]
	rmsRTBStatus      = vmsdef.Symbols["RMS$_RTB"]
	rmsTMOStatus      = vmsdef.Symbols["RMS$_TMO"]
)

// openSuccess is the status OPEN and INQUIRE leave: %X00000001 (VMS 7.3,
// testdata/dcl50's F1 and Q1).
const openSuccess = 1

// maxWriteItem is the longest value a WRITE item may have without
// /SYMBOL (the DCL Dictionary; VMS 7.3's TKNOVF, F10).
const maxWriteItem = 255

// maxReadRecord is the longest record READ reads: 2048 bytes (the DCL
// Dictionary). A longer one is cut to this length, with RMS$_RTB.
const maxReadRecord = 2048

// dclReadPrompt is READ's prompt at the terminal without /PROMPT: "Data:"
// and a tab, as VMS 7.3 showed it (testdata/dcl50's Q6; the DCL
// Dictionary says "DATA:").
const dclReadPrompt = "Data:\t"

// dclStream is an open DCL file's records: an rms.DCLFile, or the null
// device (nullStream).
type dclStream interface {
	Get() ([]byte, uint32)
	Put(record []byte) uint32
	Update(record []byte) uint32
	Close() error
}

// keyedStream is a dclStream that takes READ's qualifiers for indexed files
// (rms.DCLFile; docs/planning/PHASE-88 - keyed index files.md, subtask 9). The other
// streams read in sequence whatever READ's qualifiers say.
type keyedStream interface {
	Read(r rms.DCLRead) ([]byte, uint32)
}

// readTimeout is READ's /TIME_OUT: on, with the seconds a read of the
// terminal may wait for a key.
type readTimeout struct {
	on      bool
	seconds int
}

// maxReadTimeout is /TIME_OUT's largest value, in seconds (the DCL
// Dictionary: 0 to 255).
const maxReadTimeout = 255

// readTimeOut reads READ's /TIME_OUT=n, a $NUMBER (%X10 is 16, and a
// value that isn't a number CLI$_NUMBER); /NOTIME_OUT, the default, is
// none. A value outside 0 to 255 is CLI$_INVRANGE with the value, as VMS
// 7.1 gave \256\ and \-1\ (testdata/read189's T12).
func readTimeOut(r *dcl.Result) (readTimeout, error) {
	if !r.Present("TIME_OUT") || r.Negated("TIME_OUT") {
		return readTimeout{}, nil
	}

	n := r.Int("TIME_OUT")
	if n < 0 || n > maxReadTimeout {
		return readTimeout{}, vmserrors.NewSegment(vmserrors.CLI_INVRANGE, strconv.FormatInt(n, 10))
	}

	return readTimeout{on: true, seconds: int(n)}, nil
}

// readQualifiers reads READ's /KEY, /INDEX, /MATCH, /DELETE, and /NOLOCK. A
// /MATCH keyword is EQ, GE, or GT, or enough of one to tell it from the
// others: CLI$_ABKEYW for too little, CLI$_IVKEYW for none of them; /INDEX
// is a decimal key of reference.
func readQualifiers(r *dcl.Result) (rms.DCLRead, error) {
	var q rms.DCLRead

	if r.Present("KEY") {
		q.Key, q.HasKey = []byte(r.String("KEY")), true
	}

	if r.Present("INDEX") {
		text := strings.TrimSpace(r.String("INDEX"))

		n, err := strconv.ParseUint(text, 10, 8)
		if err != nil {
			return q, vmserrors.NewSegment(vmserrors.CLI_IVVALU, text)
		}

		q.Index, q.HasIndex = int(n), true
	}

	if r.Present("MATCH") {
		option := strings.ToUpper(strings.TrimSpace(r.String("MATCH")))

		var matches []rms.DCLMatch

		for _, m := range []struct {
			name  string
			match rms.DCLMatch
		}{{"EQ", rms.MatchEqual}, {"GE", rms.MatchEqualOrNext}, {"GT", rms.MatchNext}} {
			if option != "" && strings.HasPrefix(m.name, option) {
				matches = append(matches, m.match)
			}
		}

		switch len(matches) {
		case 0:
			return q, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, option)
		case 2, 3:
			// VMS 7.1: /MATCH=G (round 4's D3).
			return q, vmserrors.NewSegment(vmserrors.CLI_ABKEYW, option)
		}

		q.Match = matches[0]
	}

	q.Delete = r.Present("DELETE")
	q.NoLock = r.Negated("LOCK")

	return q, nil
}

// printerStream is a record device OPEN opened, a printer: WRITE's
// records go to it, a READ is at its end at once; CLOSE closes it with
// its process-permanent file.
type printerStream struct {
	dev rms.RecordDevice
}

func (s printerStream) Get() ([]byte, uint32) { return nil, rmsEOFStatus }
func (s printerStream) Put(record []byte) uint32 {
	if st, _, _ := s.dev.Put(record, false); st&1 == 0 {
		return rmsWER
	}

	return rmsNormalStatus
}
func (s printerStream) Update([]byte) uint32 { return rmsNormalStatus }
func (s printerStream) Close() error         { return nil }

// mailboxStream is a mailbox that OPEN opened (corevms's mailboxfile.go).
// READ takes the oldest message and WRITE sends one, each as RMS's $GET
// and $PUT of a mailbox do for a program:
//
//   - READ of an empty mailbox waits for a message. An end-of-file
//     message is the file's end, RMS$_EOF.
//   - WRITE finishes when its message has been read, so it waits for a
//     reader. A full mailbox makes it wait for room first.
//
// DCL waits for itself, the other processes running meanwhile
// (syncInterrupted), and a Ctrl/Y ends the wait. An interrupted READ is
// at its end of file, as an interrupted read of the terminal is. An
// interrupted WRITE leaves its message in the mailbox, if it was there
// already, and stops waiting for a reader. (Both are govax's choices,
// unconfirmed: what VMS's DCL does with the $GET or $PUT that a Ctrl/Y
// interrupted wasn't probed.)
type mailboxStream struct {
	c    *Interpreter
	file *corevms.MailboxFile
}

func (s mailboxStream) Get() ([]byte, uint32) {
	for {
		record, status, waiting := s.file.Get()

		switch {
		case !waiting && status == vmsdef.Symbols["SS$_ENDOFFILE"]:
			return nil, rmsEOFStatus
		case !waiting && status&1 == 0:
			return nil, vmsdef.Symbols["RMS$_RER"]
		case !waiting:
			return record, rmsNormalStatus
		}

		for !s.file.Readable() {
			if s.c.syncInterrupted(s.file.Readable) {
				return nil, rmsEOFStatus
			}
		}
	}
}

func (s mailboxStream) Put(record []byte) uint32 {
	for {
		status, waiting := s.file.Put(record)

		switch {
		case !waiting && status&1 == 0:
			return rmsWER
		case !waiting:
			return rmsNormalStatus
		}

		for !s.file.PutReady() {
			if s.c.syncInterrupted(s.file.PutReady) {
				s.file.AbandonPut()

				return rmsNormalStatus
			}
		}
	}
}

func (s mailboxStream) Update([]byte) uint32 { return vmsdef.Symbols["RMS$_IOP"] }
func (s mailboxStream) Close() error         { return nil }

// nullStream is NL:, opened by OPEN: every read is at its end of file,
// and what is written goes nowhere.
type nullStream struct{}

func (nullStream) Get() ([]byte, uint32) { return nil, rmsEOFStatus }
func (nullStream) Put([]byte) uint32     { return rmsNormalStatus }
func (nullStream) Update([]byte) uint32  { return rmsNormalStatus }
func (nullStream) Close() error          { return nil }

// dclOpenFile is a file OPEN has open: its logical name, the file's full
// name, its records as DCL reads and writes them, and the
// process-permanent file it is (entry, in env's table), whose stream is
// the same one, so DCL and an image share its position.
type dclOpenFile struct {
	logical string
	name    string
	stream  dclStream
	entry   *rms.PermanentEntry
	env     *corevms.Environment

	// concealed is rms.DCLFile's, which OPEN's logical name follows.
	concealed bool

	// terminal is set for the process's own terminal, opened by name
	// (OPEN/READ X TT:): READ and WRITE of it are the terminal's, as of
	// SYS$COMMAND.
	terminal bool
}

// dclFileName is a logical name as OPEN, READ, WRITE, and CLOSE take it:
// uppercase, without a colon after it.
func dclFileName(text string) string {
	return strings.TrimSuffix(strings.ToUpper(strings.TrimSpace(text)), ":")
}

// openFile returns the file OPEN has open that the logical name leads to
// (dclFileName's form of it), if any: by the IFI in the process-permanent
// string the name translates to. A file whose name was deassigned (or
// redefined) is out of reach, though still open.
func (c *Interpreter) openFile(name string) (*dclOpenFile, bool) {
	e, ok := c.permanentFile(dclFileName(name))
	if !ok {
		return nil, false
	}

	f, ok := c.dclFiles[e]

	return f, ok
}

// permanentFile returns the process-permanent file of the process's that
// name leads to, by RMS's translation of a file specification, and
// whether there is one. A name that leads to more than the file's device
// ("SYS$INPUT:X.DAT", or a name for it) names a file, not the
// process-permanent one, to DCL.
func (c *Interpreter) permanentFile(name string) (*rms.PermanentEntry, bool) {
	if c.RTL == nil || c.Logicals == nil || name == "" {
		return nil, false
	}

	specs, err := c.Logicals.TranslateFileSpec(name, lnm.User)
	if err != nil || len(specs) == 0 || specs[0].Permanent == nil {
		return nil, false
	}

	if pf := specs[0].Permanent; strings.TrimSuffix(specs[0].Spec, ":") != strings.TrimSuffix(pf.Device, ":") {
		return nil, false
	}

	return c.RTL.PermanentEntryFor(specs[0].Permanent.IFI)
}

// rmsStatusFailure is the failure for a record operation that ended with
// RMS status v: its message alone, and v as $STATUS, without bit 28 (VMS
// 7.3, testdata/dcl50's F2 and F4). RMS$_RTB's message has the record's
// length, n.
func rmsStatusFailure(v uint32, n int) error {
	text := messageText(v)
	if v == rmsRTBStatus {
		text = strings.Replace(text, "!UL", strconv.Itoa(n), 1)
	}

	return vmserrors.ConditionError{Status: v, Text: text}
}

// branch is an /ERROR or /END_OF_FILE label taken for a command that
// failed with condition value v: the procedure goes on at the label
// (Goto), with $STATUS v and no message, and the level's ON action isn't
// taken. A label that isn't there is Goto's failure (CLI$_USGOTO), as is
// a branch at the terminal.
func (c *Interpreter) branch(label string, v uint32, cause error) error {
	if err := c.Goto(label); err != nil {
		return err
	}

	c.branchStatus(v, cause)

	return nil
}

// failOrBranch reports a command's failure, condition value v with err
// its message: to the label, if there is one (branch), or as err.
func (c *Interpreter) failOrBranch(label string, v uint32, err error) error {
	if label != "" {
		return c.branch(label, v, err)
	}

	return err
}

// qualifierLabel is the label an /ERROR or /END_OF_FILE qualifier names,
// "" without the qualifier.
func qualifierLabel(r *dcl.Result, name string) (string, error) {
	if !r.Present(name) {
		return "", nil
	}

	return labelParameter(r.String(name))
}

// terminalOut is where the terminal's prompts go: the terminal itself
// (SYS$COMMAND), even while a procedure's output goes to an /OUTPUT
// file.
func (c *Interpreter) terminalOut() io.Writer {
	if level := c.currentLevel(); level != nil && level.redirected && level.sysCommand != nil {
		return level.sysCommand
	}

	return c.Out
}

// readTerminal shows prompt on the terminal and reads a line from it:
// SYS$COMMAND, which a command procedure's data doesn't replace. ok is
// false at its end of file (Ctrl/Z). A subprocess's DCL reads its
// process's terminal, as it reads its commands (subcli.go's
// readTerminal).
func (c *Interpreter) readTerminal(prompt string) (string, bool) {
	return c.readTerminalAs(prompt, PromptLine)
}

// readTerminalAs is readTerminal with kind saying how a driven terminal
// writes the prompt (PromptKind): DCL's own at the Ctrl/Y level, as it is
// for REQUEST's question, which VMS's REQUEST asked with a $QIO's prompt
// (testdata/opr150).
func (c *Interpreter) readTerminalAs(prompt string, kind PromptKind) (string, bool) {
	line, ok, _ := c.readTerminalCut(prompt, kind)

	return line, ok
}

// readTerminalCut is readTerminalAs that also says whether a Ctrl/C or
// Ctrl/Y cut the read short (ok is then false), with what had been typed
// of the line as cut. INQUIRE and READ differ in what they make of it
// (inquireCommand, readTerminalRecord). A terminal that the host reads
// for DCL reports none.
func (c *Interpreter) readTerminalCut(prompt string, kind PromptKind) (line string, ok bool, cut *string) {
	typed := func() *string {
		text := ""
		if t := c.RTL.Terminal(); t != nil {
			text = t.InterruptedLine()
		}

		return &text
	}

	if cli := c.subCLI; cli != nil {
		line, ok = cli.readTerminalAs(prompt, kind)
		if !ok && cli.interrupted {
			return "", false, typed()
		}

		return line, ok, nil
	}

	// A driven console's driver writes the prompt and edits the line,
	// with no recall but the reply's own line (drivenread.go). SET
	// TERMINAL/NOECHO is the terminal's own characteristic there.
	if c.consoleDriven() {
		opts := corevms.TerminalReadOptions{Command: kind == PromptCommand, PlainPrompt: kind == PromptPlain}

		line, ok, interrupted := c.readDriven(prompt, opts, false)
		if interrupted {
			return "", false, typed()
		}

		return line, ok, nil
	}

	if out := c.terminalOut(); out != nil && prompt != "" {
		fmt.Fprint(out, prompt)
	}

	// SET TERMINAL/NOECHO keeps what is typed off the screen, as for a
	// password (ADDUSER.COM's).
	if c.TerminalEcho != nil && c.terminalNoEcho() {
		defer c.TerminalEcho(false)()
	}

	line, ok = c.ReadReply()

	return line, ok, nil
}

// readTerminalTimed is READ's read of the terminal, its prompt written
// as it is (PromptPlain), with a time limit: READ/TIME_OUT's
// seconds from the prompt to the first key, and then between keys
// (corevms.TerminalReadOptions.Timed). timedOut says the time ran out,
// line then being what was typed. A console the host reads for DCL (not
// driven) has no limit.
func (c *Interpreter) readTerminalTimed(prompt string, seconds int) (line string, ok, timedOut bool) {
	if cli := c.subCLI; cli != nil {
		return cli.readTerminalTimed(prompt, seconds)
	}

	if !c.consoleDriven() {
		line, ok = c.readTerminalAs(prompt, PromptPlain)

		return line, ok, false
	}

	opts := corevms.TerminalReadOptions{Timed: true, TimeLimit: seconds, PlainPrompt: true}

	// The time running out ends the read as its line would.
	line, ok, _ = c.readDrivenWith(func() (string, bool, error) {
		line, ok, err := c.RTL.ReadCommandLineWith(prompt, maxTerminalLine, opts)
		if errors.Is(err, corevms.ErrReadTimeout) {
			timedOut = true

			return line, true, nil
		}

		return line, ok, err
	}, false, nil)

	return line, ok, timedOut
}

// terminalNoEcho reports whether SYS$COMMAND, process 1's terminal, has
// the NOECHO characteristic SET TERMINAL/NOECHO gives it.
func (c *Interpreter) terminalNoEcho() bool {
	if c.RTL == nil {
		return false
	}

	s, st := c.RTL.TerminalSettings("SYS$COMMAND")

	return st == 0 && s.Characteristics&vmsdef.Symbols["TT$M_NOECHO"] != 0
}

// readRecord reads the procedure's next record, whatever it is: READ
// SYS$INPUT's record in a command procedure. ok is false at the
// procedure's end of file (a CALL subroutine's, its ENDSUBROUTINE).
func (p *procedureSource) readRecord() (string, bool) {
	if p.next >= p.end {
		return "", false
	}

	record := p.records[p.next]
	p.next++

	return record, true
}

// openCommand is OPEN[/READ][/WRITE][/APPEND][/SHARE[=option]]
// [/ERROR=label] logical-name filespec.
func (c *Interpreter) openCommand(r *dcl.Result) error {
	label, err := qualifierLabel(r, "ERROR")
	if err != nil {
		return err
	}

	logical, spec := dclFileName(r.String("LOGICAL_NAME")), strings.TrimSpace(r.String("FILESPEC"))
	if logical == "" || spec == "" {
		return vmserrors.New(vmserrors.CLI_INSFPRM)
	}

	access := rms.DCLAccess{
		Read:   r.Present("READ") && !r.Negated("READ"),
		Write:  r.Present("WRITE") && !r.Negated("WRITE"),
		Append: r.Present("APPEND") && !r.Negated("APPEND"),
	}

	// VMS 7.3 named /WRITE as the conflict (testdata/dcl50's F3).
	if access.Write && access.Append {
		return vmserrors.NewSegment(vmserrors.CLI_CONFLICT, "WRITE")
	}

	if r.Present("SHARE") && !r.Defaulted("SHARE") {
		switch option := strings.ToUpper(strings.TrimSpace(r.String("SHARE"))); {
		case option == "":
			access.ShareWrite = true
		case strings.HasPrefix("READ", option):
			access.ShareRead = true
		case strings.HasPrefix("WRITE", option):
			access.ShareWrite = true
		default:
			return vmserrors.NewSegment(vmserrors.CLI_IVKEYW, option)
		}
	}

	// The DCL Dictionary: a logical name that already names a file OPEN
	// opened gets no other, with no message.
	if _, open := c.openFile(logical); open {
		c.SetCommandStatus(CLINormal, nil)

		return nil
	}

	if c.RTL == nil {
		return errors.New("OPEN needs a process to open the file in")
	}

	// An indexed file's records are locked as READ reads them, in the
	// process's lock database (rms's dclkeyed.go).
	access.Locks = rms.DCLLocks{Manager: c.RTL.Locks, PID: c.RTL.Process.PID}

	file, err := c.openDCLFile(spec, r.ParamPresent("FILESPEC", "HOST"), access)
	if err != nil {
		var fe *rms.DCLFileError
		if errors.As(err, &fe) {
			return c.failOrBranch(label, fe.Status|stsInhibitMsg, openFailure(fe, access))
		}

		// A name that fails before RMS opens anything (a device that isn't
		// mounted, a bad specification) still takes /ERROR, as READ's
		// failures do.
		return c.failOrBranch(label, ConditionValue(err), err)
	}

	attrs := lnm.AttrTerminal
	if file.concealed {
		attrs |= lnm.AttrConcealed
	}

	eqv := []lnm.Equivalence{{Value: file.entry.EquivalenceString(), Attrs: attrs}}
	if _, err := c.Logicals.Define(lnm.ProcessTableName, logical, lnm.Supervisor, lnm.AttrConfine, eqv); err != nil {
		_ = file.close()

		return err
	}

	file.logical = logical

	if c.dclFiles == nil {
		c.dclFiles = map[*rms.PermanentEntry]*dclOpenFile{}
	}

	c.dclFiles[file.entry] = file
	c.SetCommandStatus(openSuccess, nil)

	return nil
}

// openDCLFile opens the file spec names for OPEN, host being an explicit
// /HOST on it, as a process-permanent file of the process's (openEntry).
// A file on the host whose name has no type gets .DAT, as name
// processing gives a volume file; NL: is the null device.
func (c *Interpreter) openDCLFile(spec string, host bool, access rms.DCLAccess) (*dclOpenFile, error) {
	if !host && isNullDevice(spec) {
		return c.openEntry(&dclOpenFile{name: "_NLA0:", stream: nullStream{}}, nil, access)
	}

	if !host {
		if file, terminal, err := c.openTerminalFile(spec, access); terminal {
			return file, err
		}
	}

	loc, err := c.ContainerSession.Locate(spec, host)
	if fe := hostDeniedFile(err); fe != nil {
		return nil, openFailure(fe, access)
	}

	// Another job's private volume is OPENIN with RMS$_DNR, as VMS 7.1
	// showed it (testdata/vol148's J04): the name as given, with the
	// version's ";" its parse adds.
	var notMounted *rms.NotMountedError
	if errors.As(err, &notMounted) && notMounted.Refused != 0 {
		name := strings.ToUpper(strings.TrimSpace(spec))
		if !strings.Contains(name, ";") {
			name += ";"
		}

		return nil, openFailure(&rms.DCLFileError{Name: name, Status: vmsdef.Symbols["RMS$_DNR"]}, access)
	}

	// Any other device with no volume: OPENIN or OPENOUT over RMS$_DEV
	// (RMS$_DNR), the name expanded (testdata/msg157's F15 and O18).
	if fe := c.missingDevice(err, spec, ""); fe != nil {
		return nil, openFailure(fe, access)
	}

	if err != nil {
		return nil, dclcmd.FileFailure(err, spec)
	}

	if loc.Host {
		loc = loc.WithDefaultType("DAT")
	}

	access.Command = true

	// The file is one of the job's open files: OPEN is refused when the
	// job has none left of its open file limit.
	access.FileQuota = c.fileQuota

	f, err := c.ContainerSession.OpenDCLFile(loc, access)
	if err != nil {
		return nil, err
	}

	return c.openEntry(&dclOpenFile{name: f.Name, stream: f, concealed: f.Concealed}, f, access)
}

// openTerminalFile is OPEN of spec if it leads to a device that holds no
// files and is opened as a record device (terminal true): a mailbox, a
// printer, or a terminal. A terminal is the process's own (corevms's
// OpenTerminalFile), which READ and WRITE then read and write as the
// terminal, or a unit nobody is at, whose records go nowhere and whose
// READ is at its end at once (govax's choice, unconfirmed: VMS's would
// wait for a line nobody types). A name that is one of the process's
// process-permanent files (SYS$OUTPUT) isn't taken here.
func (c *Interpreter) openTerminalFile(spec string, access rms.DCLAccess) (*dclOpenFile, bool, error) {
	if _, permanent := c.permanentFile(spec); permanent {
		return nil, false, nil
	}

	// A mailbox is read and written a message at a time (mailboxStream).
	// One whose protection refuses the access is RMS$_PRV, as a printer
	// that refuses is.
	e, mbx, mailbox, status := c.RTL.OpenMailboxFile(spec, access.FAC())

	switch {
	case mailbox && status&1 != 0:
		return &dclOpenFile{name: e.EquivalenceString(), stream: mailboxStream{c: c, file: mbx}, entry: e, env: c.RTL}, true, nil
	case mailbox && status == vmsdef.Symbols["SS$_NOPRIV"]:
		return nil, true, deviceRefused(spec, access)
	case mailbox:
		return nil, true, vmserrors.New(status)
	}

	// A printer takes a direct write, its records printed when it is
	// closed (corevms's printdirect.go).
	// One it refuses (SS$_DEVALLOC) is left to the volume's path, which
	// finds no volume there: RMS$_DNR, as VMS 7.1's OPEN said (M11).
	// One its profile refuses (SS$_NOPRIV) is RMS$_PRV, as VMS 7.1's
	// OPEN/WRITE of LPA0: was for TESTER (testdata/dev192's B01).
	e, dev, printer, status := c.RTL.OpenPrinterFile(spec, access.FAC())
	if printer && status&1 != 0 {
		return &dclOpenFile{name: e.EquivalenceString(), stream: printerStream{dev}, entry: e, env: c.RTL}, true, nil
	}

	if printer && status == vmsdef.Symbols["SS$_NOPRIV"] {
		return nil, true, deviceRefused(spec, access)
	}

	e, own, terminal, status := c.RTL.OpenTerminalFile(spec, access.FAC())
	if !terminal {
		return nil, false, nil
	}

	if status == vmsdef.Symbols["SS$_NOPRIV"] {
		return nil, true, deviceRefused(spec, access)
	}

	if status&1 == 0 {
		return nil, true, vmserrors.New(status)
	}

	return &dclOpenFile{name: e.EquivalenceString(), stream: nullStream{}, entry: e, env: c.RTL, terminal: own}, true, nil
}

// openEntry makes file, which OPEN opened (f; nil for the null device), a
// process-permanent file, its access OPEN's FAB$B_FAC, its record
// attributes PRN for an open that writes and none for one that reads
// (VMS 7.1's words, testdata/ppf71; /APPEND's and /READ/WRITE's
// unconfirmed), and its device text the device's physical name with the
// node's, without a colon ("_GOVAX$DUA0"), or a host file's path. On a
// failure the file is closed.
func (c *Interpreter) openEntry(file *dclOpenFile, f *rms.DCLFile, access rms.DCLAccess) (*dclOpenFile, error) {
	fac := access.FAC()

	var opts rms.PermanentOptions
	if access.Write || access.Append {
		opts.RAT = fabRATPRN
	}

	var err error

	switch {
	case f == nil:
		opts.Device = c.physicalDevice("NLA0")
		file.entry, err = c.RTL.AddPermanentStream(&rms.RecordStream{}, fac, opts)
	case f.Device == "":
		opts.Device = f.Name
		file.entry, err = c.RTL.AddPermanentDCLFile(f, fac, opts)
	default:
		opts.Device = c.physicalDevice(f.Device)
		file.entry, err = c.RTL.AddPermanentDCLFile(f, fac, opts)
	}

	if err != nil {
		_ = file.stream.Close()

		return nil, err
	}

	file.env = c.RTL

	return file, nil
}

// close closes f's process-permanent file, and with it the file: f's
// stream is the entry's.
func (f *dclOpenFile) close() error {
	return f.env.ClosePermanentFile(f.entry)
}

// physicalDevice is device's physical name with the node's, as VMS 7.3
// equated OPEN's logical name to it: "_GOVAX$DUA0".
func (c *Interpreter) physicalDevice(device string) string {
	if c.RTL == nil || c.RTL.NodeName == "" {
		return "_" + device
	}

	return "_" + c.RTL.NodeName + "$" + device
}

// hostDeniedFile is err, a refusal of a host file (vax.sysprv.host:
// docs/planning/PHASE-97 - host file access.md), as a file RMS$_PRV
// refused, so that @, its /OUTPUT, and OPEN show it as they show a volume
// file the process's protection refuses; nil for any other err.
func hostDeniedFile(err error) *rms.DCLFileError {
	if denied, ok := rms.IsDenied(err); ok && denied != nil && denied.Host {
		return &rms.DCLFileError{Name: denied.MessageName(), Status: rmsPRV}
	}

	return nil
}

// deviceRefused is OPEN's failure for a record device its profile
// closes to the process: OPENIN or OPENOUT over RMS$_PRV, $STATUS
// %X1001829A as VMS 7.1 gave it (testdata/dev192's B01). *Unconfirmed:*
// the name the message shows; govax shows the device as typed.
func deviceRefused(spec string, access rms.DCLAccess) error {
	name := strings.ToUpper(strings.TrimSpace(spec))

	return openFailure(&rms.DCLFileError{Name: name, Status: vmsdef.Symbols["RMS$_PRV"]}, access)
}

// openFailure is OPEN's message for a file it couldn't open, as DCL
// shows @'s: OPENIN, or OPENOUT for a new file, then the RMS status's
// message and its secondary status's, the status marked shown.
func openFailure(fe *rms.DCLFileError, access rms.DCLAccess) error {
	head := "DCL-E-OPENIN, error opening " + fe.Name + " as input"
	if access.Output() {
		head = "DCL-E-OPENOUT, error opening " + fe.Name + " as output"
	}

	text := head + "\n" + dclcmd.StatusLines(fe.Status, fe.STV)

	return vmserrors.ConditionError{Status: fe.Status | stsInhibitMsg, Text: text}
}

// rmsACC is RMS$_ACC, "ACP file access failed": RMS's status for a file
// that the job's open file limit refused, the quota's status with it.
var rmsACC = vmsdef.Symbols["RMS$_ACC"]

// closeCommand is CLOSE[/ERROR=label][/[NO]LOG] logical-name.
func (c *Interpreter) closeCommand(r *dcl.Result) error {
	label, err := qualifierLabel(r, "ERROR")
	if err != nil {
		return err
	}

	logical := dclFileName(r.String("LOGICAL_NAME"))
	if logical == "" {
		return vmserrors.New(vmserrors.CLI_INSFPRM)
	}

	f, open := c.openFile(logical)
	if !open {
		undefined := vmserrors.New(vmserrors.CLI_UNDFIL)

		switch {
		case label != "":
			return c.branch(label, ConditionValue(undefined), undefined)
		case r.Negated("LOG"):
			c.SetCommandStatus(CLINormal, nil)

			return nil
		}

		return undefined
	}

	delete(c.dclFiles, f.entry)
	_, _ = c.Logicals.Delete(lnm.ProcessTableName, logical, lnm.Supervisor)

	if err := f.close(); err != nil {
		return c.failOrBranch(label, vmsdef.Symbols["RMS$_DEV"], vmserrors.Wrap(vmserrors.CLI_BADFILESPEC, err, f.name))
	}

	c.SetCommandStatus(rmsNormalStatus, nil)

	return nil
}

// readCommand is READ[/END_OF_FILE=label][/ERROR=label][/PROMPT=string]
// [/KEY=string][/INDEX=n][/MATCH=option][/DELETE][/[NO]LOCK]
// [/[NO]TIME_OUT=n] logical-name symbol-name.
func (c *Interpreter) readCommand(r *dcl.Result) error {
	errorLabel, err := qualifierLabel(r, "ERROR")
	if err != nil {
		return err
	}

	eofLabel, err := qualifierLabel(r, "END_OF_FILE")
	if err != nil {
		return err
	}

	logical, symbol := dclFileName(r.String("LOGICAL_NAME")), strings.ToUpper(strings.TrimSpace(r.String("SYMBOL")))
	if logical == "" || symbol == "" {
		return vmserrors.New(vmserrors.CLI_INSFPRM)
	}

	if !isDCLSymbolName(symbol) {
		return vmserrors.NewSegment(vmserrors.CLI_IVSYMB, symbol)
	}

	prompt := dclReadPrompt
	if r.Present("PROMPT") {
		prompt = r.String("PROMPT")
	}

	keyed, err := readQualifiers(r)
	if err != nil {
		return err
	}

	timeout, err := readTimeOut(r)
	if err != nil {
		return err
	}

	record, sts, err := c.readDCLRecord(r.String("LOGICAL_NAME"), prompt, keyed, timeout)
	if err != nil {
		var unread *deleteFailed
		if !errors.As(err, &unread) {
			return c.failOrBranch(errorLabel, ConditionValue(err), err)
		}

		// READ/DELETE read the record and couldn't delete it: VMS 7.1 set
		// the symbol, then failed with the $DELETE's status (testdata/idx88's
		// D5: RMS$_FAC on a file opened to read, RMS$_IOP on a sequential
		// file).
		c.dclSymbols.local()[symbol] = dclSymbol{name: symbol, minLength: len(symbol), value: record}

		return c.failOrBranch(errorLabel, unread.sts, rmsStatusFailure(unread.sts, 0))
	}

	switch {
	case sts == rmsEOFStatus && eofLabel != "":
		return c.branch(eofLabel, sts, nil)
	case sts == rmsRTBStatus:
		c.dclSymbols.local()[symbol] = dclSymbol{name: symbol, minLength: len(symbol), value: record[:maxReadRecord]}

		return c.failOrBranch(errorLabel, sts, rmsStatusFailure(sts, len(record)))
	case sts&1 == 0:
		return c.failOrBranch(errorLabel, sts, rmsStatusFailure(sts, 0))
	}

	c.dclSymbols.local()[symbol] = dclSymbol{name: symbol, minLength: len(symbol), value: record}

	// READ/DELETE leaves its $DELETE's status, RMS$_NORMAL (round 4's D7),
	// where a READ leaves CLI$_NORMAL.
	if keyed.Delete {
		c.SetCommandStatus(sts, nil)
	} else {
		c.SetCommandStatus(CLINormal, nil)
	}

	return nil
}

// deleteFailed is readDCLRecord's error for a READ/DELETE that read its
// record and couldn't delete it, sts the $DELETE's status.
type deleteFailed struct{ sts uint32 }

func (e *deleteFailed) Error() string { return fmt.Sprintf("READ/DELETE: status %%X%08X", e.sts) }

// readDCLRecord reads READ's record from the file logical names (as
// typed): one OPEN opened, or another process-permanent file (see the top
// of this file), with keyed's qualifiers if the file takes them, and
// timeout's limit if it is the terminal. It returns the record and
// RMS$_NORMAL, or the RMS status for why there is none (RMS$_EOF at the
// end of the file, RMS$_RTB with the whole record for one too long,
// RMS$_TMO for the terminal's time run out), or err for a name that has
// no file.
func (c *Interpreter) readDCLRecord(logical, prompt string, keyed rms.DCLRead, timeout readTimeout) (string, uint32, error) {
	var (
		record string
		sts    = rmsNormalStatus
	)

	switch f, e := c.dclTarget(logical); {
	case f != nil && f.terminal:
		return c.readTerminalRecord(prompt, timeout)
	case f != nil:
		var data []byte

		if k, ok := f.stream.(keyedStream); ok {
			if data, sts = k.Read(keyed); sts&1 == 0 && data != nil {
				return string(data), sts, &deleteFailed{sts: sts}
			}
		} else {
			data, sts = f.stream.Get()
		}

		record = string(data)
	case e != nil && e == c.procedureInput:
		level := c.currentLevel()
		if level == nil || level.source.plain {
			return c.readTerminalRecord(prompt, timeout)
		}

		line, ok := level.source.readRecord()
		if !ok {
			return "", rmsEOFStatus, nil
		}

		record = line
	case e != nil && !e.IsTerminal():
		data, s := c.RTL.GetPermanent(e)
		record, sts = string(data), s
	case e != nil, c.undefinedPermanent(logical, "SYS$INPUT", "SYS$COMMAND"):
		return c.readTerminalRecord(prompt, timeout)
	default:
		return "", 0, vmserrors.New(vmserrors.CLI_UNDFIL)
	}

	if sts&1 != 0 && len(record) > maxReadRecord {
		sts = rmsRTBStatus
	}

	return record, sts, nil
}

// readTerminalRecord is READ of the terminal: a line, prompted for,
// RMS$_EOF at its end of file (Ctrl/Z), and with timeout on, RMS$_TMO
// when the time between keys runs out, with what was typed. The prompt
// is written as it is, with no carriage return before it, as VMS 7.1's
// READ wrote "T> " after a record's CR LF (testdata/read189).
func (c *Interpreter) readTerminalRecord(prompt string, timeout readTimeout) (string, uint32, error) {
	var (
		line string
		ok   bool
	)

	if timeout.on {
		var timedOut bool

		if line, ok, timedOut = c.readTerminalTimed(prompt, timeout.seconds); timedOut {
			return line, rmsTMOStatus, nil
		}
	} else {
		var cut *string

		// A Ctrl/Y or Ctrl/C ends the read with what was typed, which
		// is READ's record: VMS 7.1 set the symbol to it, with READ's
		// usual status, and DCL then acted on the key (testdata/
		// tty211's Y01, a Ctrl/Y; unconfirmed for Ctrl/C).
		if line, ok, cut = c.readTerminalCut(prompt, PromptPlain); cut != nil {
			line, ok = *cut, true
		}
	}

	if !ok {
		return "", rmsEOFStatus, nil
	}

	if len(line) > maxReadRecord {
		return line, rmsRTBStatus, nil
	}

	return line, rmsNormalStatus, nil
}

// dclTarget is what READ and WRITE find for the logical name they were
// given, as typed: a file OPEN opened (f, with its entry e), or another
// of the process's process-permanent files (e alone; not with a colon
// after the name); neither for a name that leads to no entry.
func (c *Interpreter) dclTarget(logical string) (f *dclOpenFile, e *rms.PermanentEntry) {
	if f, open := c.openFile(logical); open {
		return f, f.entry
	}

	if strings.HasSuffix(strings.TrimSpace(logical), ":") {
		return nil, nil
	}

	if e, ok := c.permanentFile(strings.TrimSpace(logical)); ok {
		return nil, e
	}

	return nil, nil
}

// undefinedPermanent reports whether logical, as typed, is one of names
// (SYS$ names a process normally has as process-permanent files) with no
// file behind it: a DCL with no process, which has no entries, or a
// process created with no such name in its process table. READ and WRITE
// of them go to the terminal and DCL's own output.
func (c *Interpreter) undefinedPermanent(logical string, names ...string) bool {
	name := strings.ToUpper(strings.TrimSpace(logical))
	if !slices.Contains(names, name) {
		return false
	}

	if c.RTL == nil || c.Logicals == nil {
		return true
	}

	e, err := c.Logicals.Translate(lnm.ProcessTableName, name, lnm.User, 0)

	return err != nil || len(e.Equivalences) == 0
}

// dclOutput is the process-permanent file DCL's own output goes to: the
// innermost /OUTPUT file, or the one SYS$OUTPUT leads to (at level 0 the
// executive-mode SYS$OUTPUT's: the terminal, or a subprocess's log or
// mailbox); nil for none.
func (c *Interpreter) dclOutput() *rms.PermanentEntry {
	if e := c.levelOutput(); e != nil {
		return e
	}

	e, _ := c.permanentFile("SYS$OUTPUT")

	return e
}

// isDCLSymbolName reports whether name can be a DCL symbol's name: 1 to
// 255 letters, digits, "$", and "_", not starting with a digit (the DCL
// Dictionary's READ).
func isDCLSymbolName(name string) bool {
	if name == "" || len(name) > 255 || !isDCLSymbolStart(name[0]) {
		return false
	}

	for i := 1; i < len(name); i++ {
		if !isDCLSymbolChar(name[i]) {
			return false
		}
	}

	return true
}

// writeCommand is WRITE[/ERROR=label][/SYMBOL][/UPDATE] logical-name
// expression[,...].
func (c *Interpreter) writeCommand(r *dcl.Result) error {
	label, err := qualifierLabel(r, "ERROR")
	if err != nil {
		return err
	}

	logical, data := dclFileName(r.String("LOGICAL_NAME")), strings.TrimSpace(r.String("DATA"))
	if logical == "" || data == "" {
		return vmserrors.New(vmserrors.CLI_INSFPRM)
	}

	record, err := c.writeRecord(data, r.Present("SYMBOL"))
	if err != nil {
		return err
	}

	sts := rmsNormalStatus

	// terminal is RMS's status for a record written to the terminal:
	// RMS$_CONTROLO, a success, when Ctrl/O has the output thrown away.
	// VMS 7.1's $STATUS was %X10010609 after a procedure whose last
	// WRITE went unseen (testdata/tty211's O02 and O03).
	terminal := func() uint32 {
		if c.RTL != nil && c.RTL.OutputDiscarded() {
			return rmsControlOStatus
		}

		return rmsNormalStatus
	}

	switch f, e := c.dclTarget(r.String("LOGICAL_NAME")); {
	case f != nil && f.terminal:
		sts = terminal()

		fmt.Fprintf(c.terminalOut(), "%s\n", record)
	case f != nil && r.Present("UPDATE"):
		sts = f.stream.Update([]byte(record))
	case f != nil:
		sts = f.stream.Put([]byte(record))
	case e != nil && e == c.dclOutput(), c.undefinedPermanent(logical, "SYS$OUTPUT", "SYS$ERROR"):
		// The procedure's own output, where DCL's lines go too.
		if e == nil || e.IsTerminal() {
			sts = terminal()
		}

		c.Printf("%s\n", record)
	case e != nil && e.IsTerminal():
		sts = terminal()

		fmt.Fprintf(c.terminalOut(), "%s\n", record)
	case e != nil:
		if sts, err = c.RTL.PutPermanent(e, record); err != nil {
			sts = rmsWER
		}
	default:
		undefined := vmserrors.New(vmserrors.CLI_UNDFIL)

		return c.failOrBranch(label, ConditionValue(undefined), undefined)
	}

	if sts&1 == 0 {
		return c.failOrBranch(label, sts, rmsStatusFailure(sts, 0))
	}

	// RMS's success status: RMS$_NORMAL, or RMS$_OK_DUP for an indexed
	// file's record whose alternate key a record has already (VMS 7.1,
	// testdata/idx88's round 4).
	c.SetCommandStatus(sts, nil)

	return nil
}

// writeRecord is WRITE's record: the values of its data's expressions,
// separated by commas, one after another, an integer's in decimal.
// Without symbol (/SYMBOL), an item's value may be no longer than 255
// characters: a longer one is CLI$_TKNOVF, with the first 255 as its
// segment, as VMS 7.3 showed it (testdata/dcl50's F10).
func (c *Interpreter) writeRecord(data string, symbol bool) (string, error) {
	var b strings.Builder

	for _, item := range splitDCLList(data) {
		v, err := evaluateDCLExpression(item, &c.dclSymbols, c)
		if err != nil {
			return "", err
		}

		text := v.String()
		if !symbol && len(text) > maxWriteItem {
			return "", vmserrors.NewSegment(vmserrors.CLI_TKNOVF, text[:maxWriteItem])
		}

		b.WriteString(text)
	}

	return b.String(), nil
}

// splitDCLList splits text at the commas that separate a list's items:
// those outside quotes and parentheses.
func splitDCLList(text string) []string {
	var (
		items  []string
		depth  int
		quoted bool
		start  int
	)

	for i := 0; i < len(text); i++ {
		switch ch := text[i]; {
		case ch == '"':
			quoted = !quoted
		case quoted:
		case ch == '(':
			depth++
		case ch == ')':
			depth = max(depth-1, 0)
		case ch == ',' && depth == 0:
			items = append(items, strings.TrimSpace(text[start:i]))
			start = i + 1
		}
	}

	return append(items, strings.TrimSpace(text[start:]))
}

// inquireCommand is INQUIRE[/GLOBAL|/LOCAL][/[NO]PUNCTUATION] symbol
// [prompt].
func (c *Interpreter) inquireCommand(r *dcl.Result) error {
	symbol := strings.ToUpper(strings.TrimSpace(r.String("SYMBOL")))
	if symbol == "" {
		return vmserrors.New(vmserrors.CLI_INSFPRM)
	}

	if !isDCLSymbolName(symbol) {
		return vmserrors.NewSegment(vmserrors.CLI_IVSYMB, symbol)
	}

	prompt := dclText(r.String("PROMPT"), false)
	if prompt == "" {
		prompt = symbol
	}

	if !r.Negated("PUNCTUATION") {
		prompt += ": "
	}

	reply, ok, cut := c.readTerminalCut(prompt, PromptLine)

	// A Ctrl/Y or Ctrl/C at the prompt ends INQUIRE with nothing done:
	// VMS 7.1 left the symbol undefined and $STATUS as it was
	// (testdata/tty211's Y01, a Ctrl/Y; unconfirmed for Ctrl/C). DCL
	// then acts on the key.
	if cut != nil {
		c.keepStatus()

		return nil
	}

	// The reply goes into the recall buffer, as a command typed does.
	if ok {
		c.recordReply(reply)
	}

	reply, err := c.substituteApostrophes(reply)
	if err != nil {
		return err
	}

	// Procedure verification shows the reply, substituted, on the
	// procedure's output (VMS 7.3, testdata/dcl50's Q1 and Q11).
	if ok && c.Verify && c.currentLevel() != nil {
		fmt.Fprintln(c.Out, reply)
	}

	table := c.dclSymbols.local()
	if r.Present("GLOBAL") {
		table = c.dclSymbols.globals()
	}

	table[symbol] = dclSymbol{name: symbol, minLength: len(symbol), value: dclText(reply, false), global: r.Present("GLOBAL")}
	c.SetCommandStatus(openSuccess, nil)

	return nil
}

// typeOpenFile is TYPE of a logical name OPEN defined: it types the
// file's records from where READ has got to, through the same stream, so
// a READ after it is at the end of the file, as VMS 7.3's was
// (testdata/dcl50's F2). ok is false for a name that isn't one; err is the
// message for an indexed file, which TYPE can't type this way.
func (c *Interpreter) typeOpenFile(spec string) (ok bool, err error) {
	f, open := c.openFile(spec)
	if !open {
		return false, nil
	}

	// An indexed file isn't typed through its logical name: VMS 7.1 gave
	// OPENIN with RMS$_ORG, naming the logical name as a device with an
	// empty name, type, and version ("F:.;"), and READ went on where it was
	// (testdata/idx88's round 4, D11).
	if k, ok := f.stream.(interface{ Indexed() bool }); ok && k.Indexed() {
		return true, dclcmd.TypeOpenFailure(strings.ToUpper(strings.TrimSpace(spec))+":.;", vmsdef.Symbols["RMS$_ORG"])
	}

	for c.Running() {
		record, sts := f.stream.Get()
		if sts&1 == 0 {
			break
		}

		c.Printf("%s\n", record)
	}

	return true, nil
}

// CloseDCLFiles closes every file OPEN left open, those whose logical
// names are gone too, as the process's rundown does on VMS: what they
// wrote goes to their volumes.
func (c *Interpreter) CloseDCLFiles() {
	for e, f := range c.dclFiles {
		_ = f.close()

		delete(c.dclFiles, e)
	}
}

// levelOutput is the /OUTPUT file of the innermost level that has one,
// the entry the supervisor-mode SYS$OUTPUT names (defineProcedureNames);
// nil when there is none.
func (c *Interpreter) levelOutput() *rms.PermanentEntry {
	for i := len(c.levels) - 1; i >= 0; i-- {
		if out := c.levels[i].output; out != nil && out.entry != nil {
			return out.entry
		}
	}

	return nil
}
