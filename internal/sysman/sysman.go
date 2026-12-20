package sysman

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// Utility is one run of SYSMAN: what the process's DCL gives it, and the
// session's own state (its profile).
type Utility struct {
	// Mounts is the system's mount table, whose quota API the DISKQUOTA
	// commands call.
	Mounts *rms.MountTable

	// Logicals are the process's logical names, which a device's name is
	// translated through.
	Logicals *lnm.Database

	// Credentials are the process's: OPER lets it run SYSMAN, and the
	// DISKQUOTA commands are checked with them (with the profile's
	// privileges, once SET PROFILE/PRIVILEGES has set them).
	Credentials security.Credentials

	// Authorized are the privileges the process may enable, which bound
	// SET PROFILE/PRIVILEGES.
	Authorized uint64

	// Node is the local node's name, which SYSMAN's messages name.
	Node string

	// Out is where SYSMAN writes: SYS$OUTPUT.
	Out io.Writer

	// Read reads the next command after the prompt: a command
	// procedure's data lines, or the terminal. ok is false at the end of
	// the input (Ctrl/Z), which ends the session as EXIT does.
	Read func(prompt string) (line string, ok bool)

	// Device tells of a device that holds no mounted volume: whether it
	// exists, and whether it's a disk.
	Device func(physical string) (exists, disk bool)

	// IdentifierValue looks a name up in the rights database.
	IdentifierValue func(name string) (uint32, bool)

	// IdentifierName is an identifier's name, for SHOW's owners.
	IdentifierName func(id uint32) (string, bool)

	// DefaultDirectory is the process's default directory as SHOW
	// DEFAULT shows it ("SYS$SYSROOT:[SYSMGR]"), and Directory checks a
	// directory SET PROFILE/DEFAULT names and returns it as SHOW DEFAULT
	// would show it, or the error to report.
	DefaultDirectory func() string
	Directory        func(text string) (string, error)

	// Do runs a DCL command in the directory given, its output to Out.
	Do func(command, directory string) error

	// Spawn and Attach are DCL's SPAWN and ATTACH.
	Spawn  func(command string) error
	Attach func(process string) error

	// ReadProcedure reads a command procedure's lines, for @.
	ReadProcedure func(spec string) ([]string, error)

	// WriteListing writes a listing file, a record per line, for SHOW's
	// /OUTPUT; its name has its type already.
	WriteListing func(name string, lines []string) error

	// Help runs HELP with topic from SYSMAN's help library, prompting for
	// more as HELP does.
	Help func(topic string) error

	// Shutdown starts SHUTDOWN NODE's countdown (shutdown.go), once
	// SYSMAN has checked the command; nil where there can be none
	// (single-user govax). An error is shown as it is.
	Shutdown func(req ShutdownRequest) error

	// ContainerAttach and ContainerDetach are CONTAINER ATTACH's and
	// DETACH's work (container.go): DCL's, which decides who may; a
	// refusal is a *ContainerFailure. ContainerName is the name
	// containers.json gives the host file path, and HostAllowed says
	// whether the process may see a host path. Nil where there are none.
	// ContainerAttach's create is /CREATE: a tape's reel made, empty,
	// when its file doesn't exist.
	ContainerAttach func(device, name string, writeLocked, create bool) (rms.Attachment, error)
	ContainerDetach func(device string) (rms.Attachment, error)
	ContainerName   func(path string) (string, bool)
	HostAllowed     func() bool

	grammar *dcl.Grammar

	// profileDirectory is SET PROFILE/DEFAULT's directory, "" for the
	// process's; profilePrivileges SET PROFILE/PRIVILEGES's, when
	// havePrivileges says it was given.
	profileDirectory  string
	profilePrivileges uint64
	havePrivileges    bool

	// depth is how deep in @ procedures the command being run is.
	depth int

	// use is DISKQUOTA's USE device ("DUA1:"), "" for SYS$DISK's.
	use string
}

// prompt is the session's prompt.
const prompt = "SYSMAN> "

// Condition values.
var (
	ssNormal      = vmsdef.Symbols["SS$_NORMAL"]
	ssAbort       = vmsdef.Symbols["SS$_ABORT"]
	stsInhibitMsg = uint32(0x10000000) // STS$M_INHIB_MSG: shown already
	privOPER      = uint64(1) << vmsdef.Symbols["PRV$V_OPER"]
)

// severityLetters are the letters a message shows for a condition's
// severity, bits 0 to 2.
var severityLetters = []byte{'W', 'S', 'E', 'I', 'F', '?', '?', '?'}

// Run runs SYSMAN with command, the rest of the line that started it:
// that one command, or a session at the SYSMAN> prompt when it's blank
// (a command on the line is govax's: VMS 7.1's MCR SYSMAN wasn't
// tried). Without OPER it is VMS 7.1's NOOPER, and its status. It
// returns the condition value DCL is to leave in $STATUS.
func (u *Utility) Run(command string) uint32 {
	if !u.Credentials.Has(privOPER) {
		code := u.message("SYSMAN", "NOOPER")

		return code | stsInhibitMsg
	}

	g, err := loadGrammar()
	if err != nil {
		fmt.Fprintf(u.Out, "%%%s\n", err)

		return ssAbort
	}

	u.grammar = g
	u.bind()

	if command = strings.TrimSpace(command); command != "" {
		u.command(command)

		return ssNormal
	}

	for {
		line, ok := u.Read(prompt)
		if !ok || isExit(line) {
			return ssNormal
		}

		u.command(line)
	}
}

// isExit reports whether line is EXIT, abbreviated or not.
func isExit(line string) bool {
	word := strings.ToUpper(strings.TrimSpace(line))

	return word != "" && len(word) <= len("EXIT") && strings.HasPrefix("EXIT", word)
}

// command parses and runs one command line. A blank line or a comment
// does nothing; "@file" runs a procedure of SYSMAN commands.
func (u *Utility) command(line string) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "!") {
		return
	}

	if spec, ok := strings.CutPrefix(line, "@"); ok {
		u.procedure(strings.TrimSpace(spec))

		return
	}

	r, err := u.grammar.Parse(line)
	if err != nil {
		u.parseFailure(err)

		return
	}

	if err := u.grammar.Dispatch(r); err != nil {
		fmt.Fprintf(u.Out, "%%%s\n", err)
	}
}

// maxProcedureDepth is how deeply @ procedures may call each other.
const maxProcedureDepth = 16

// procedure is @spec: each line of the file a SYSMAN command. EXIT in a
// procedure ends the procedure (unconfirmed).
func (u *Utility) procedure(spec string) {
	if u.ReadProcedure == nil || u.depth >= maxProcedureDepth {
		u.cause(ssAbort, "%")

		return
	}

	lines, err := u.ReadProcedure(spec)
	if err != nil {
		fmt.Fprintf(u.Out, "%%%s\n", err)

		return
	}

	u.depth++
	defer func() { u.depth-- }()

	for _, line := range lines {
		if isExit(line) {
			return
		}

		u.command(line)
	}
}

// parseFailure shows a command the grammar couldn't parse with CLI's
// messages, as VMS 7.1's SYSMAN did: an unknown verb IVVERB, an unknown
// keyword IVKEYW, each with the word on the line below.
func (u *Utility) parseFailure(err error) {
	ident, segment := "", ""

	// A keyword that isn't one of a parameter's is BADPARAMETER over
	// UNRECOGNIZED: the inner error says which.
	for e := err; e != nil; e = errors.Unwrap(e) {
		var inner vmserrors.VMSError
		if errors.As(e, &inner) && inner.Status == vmserrors.CLI_UNRECOGNIZED {
			err = inner

			break
		}
	}

	var ve vmserrors.VMSError
	if errors.As(err, &ve) {
		switch {
		case ve.Status == vmserrors.CLI_MISSINGPARAMETER:
			ident = "INSFPRM"
		case ve.Status == vmserrors.CLI_UNRECOGNIZED && len(ve.Arguments) == 2:
			word := strings.TrimPrefix(fmt.Sprint(ve.Arguments[1]), "/")

			switch ve.Arguments[0] {
			case "verb":
				ident, segment = "IVVERB", word
			case "qualifier":
				ident, segment = "IVQUAL", word
			case "keyword":
				ident, segment = "IVKEYW", word
			}
		case ve.Status == vmserrors.CLI_AMBIGUOUS && len(ve.Arguments) == 2 && ve.Arguments[0] == "verb":
			ident, segment = "ABVERB", fmt.Sprint(ve.Arguments[1])
		case ve.Status == vmserrors.CLI_NOQUALIFIERVALUE && len(ve.Arguments) == 1:
			ident, segment = "NOVALU", fmt.Sprint(ve.Arguments[0])
		}
	}

	if ident == "" {
		fmt.Fprintf(u.Out, "%%%s\n", err)

		return
	}

	u.cliError(ident, segment)
}

// cliError shows CLI's message ident, with segment between backslashes
// on the line below it if not "".
func (u *Utility) cliError(ident, segment string) {
	code := vmsdef.LibrarySymbols["CLI$_"+ident]

	text := ident
	if m, ok := vmsdef.LookupMessage(code); ok {
		text = m.Text
	}

	fmt.Fprintf(u.Out, "%%CLI-%c-%s, %s\n", severityLetters[code&7], ident, text)

	if segment != "" {
		fmt.Fprintln(u.Out, vmserrors.SegmentLine(segment))
	}
}

// message writes the message ident of facility (SYSMAN, SMI, or DISKQ),
// its "!AS"s replaced by args in order, and returns its condition value.
func (u *Utility) message(facility, ident string, args ...string) uint32 {
	fmt.Fprintln(u.Out, u.messageLine("%", facility, ident, args...))

	code, _ := vmsdef.UtilityCode(facility, ident)

	return code
}

// messageLine is message's line, prefix "%" for a message of its own or
// "-" under another.
func (u *Utility) messageLine(prefix, facility, ident string, args ...string) string {
	code, ok := vmsdef.UtilityCode(facility, ident)
	if !ok {
		panic("sysman: no message " + facility + "-" + ident)
	}

	m, _ := vmsdef.LookupMessage(code)

	text := m.Text
	for _, a := range args {
		text = strings.Replace(text, "!AS", a, 1)
	}

	return fmt.Sprintf("%s%s-%c-%s, %s", prefix, facility, severityLetters[code&7], ident, text)
}

// cause writes the message of condition value code with prefix ("-"
// under a message, "%" alone): "-SYSTEM-F-QFNOTACT, disk quotas not
// enabled on this volume".
func (u *Utility) cause(code uint32, prefix string) {
	fmt.Fprintln(u.Out, causeLine(code, prefix, severityLetters[code&7]))
}

// causeLine is cause's line, with severity as its letter.
func causeLine(code uint32, prefix string, severity byte) string {
	m, ok := vmsdef.LookupMessage(code)
	if !ok {
		return fmt.Sprintf("%sNONAME-%c-NOMSG, Message number %08X", prefix, severity, code)
	}

	return fmt.Sprintf("%s%s-%c-%s, %s", prefix, m.Facility, severity, m.Ident, m.Text)
}

// loadGrammar parses sysman.dcl, govax's own copy.
func loadGrammar() (*dcl.Grammar, error) { return loadNamedGrammar("sysman.dcl") }

// loadNamedGrammar parses the grammar file name, govax's own copy.
func loadNamedGrammar(name string) (*dcl.Grammar, error) {
	src, err := fs.ReadFile(bootdata.FS, name)
	if err != nil {
		return nil, err
	}

	return dcl.ParseGrammar(string(src))
}

// bind binds each command's handler. A handler writes its own messages;
// an error it returns is govax's own failure.
func (u *Utility) bind() {
	g := u.grammar

	g.Bind("EXIT", func(*dcl.Result) error { return nil })
	g.Bind("HELP", func(r *dcl.Result) error { return u.help(r.String("TOPIC")) })
	g.Bind("DO", func(r *dcl.Result) error { return u.do(r.String("COMMAND")) })
	g.Bind("SPAWN", func(r *dcl.Result) error { return u.spawn(r.String("COMMAND")) })
	g.Bind("ATTACH", func(r *dcl.Result) error { return u.attach(r.String("PROCESS")) })

	g.Bind("SET_ENVIRONMENT", func(r *dcl.Result) error { return u.setEnvironment(r) })
	g.Bind("SET_PROFILE", func(r *dcl.Result) error { return u.setProfile(r) })
	g.Bind("SHOW_ENVIRONMENT", func(*dcl.Result) error { return u.showEnvironment() })
	g.Bind("SHOW_PROFILE", func(*dcl.Result) error { return u.showProfile() })
	g.Bind("SHOW_TIMEOUT", func(*dcl.Result) error { u.message("SYSMAN", "NOTIMEOUT"); return nil })

	g.Bind("SHUTDOWN_NODE", func(r *dcl.Result) error { return u.shutdownNode(r) })

	g.Bind("CONTAINER_ATTACH", func(r *dcl.Result) error { return u.containerAttach(r) })
	g.Bind("CONTAINER_DETACH", func(r *dcl.Result) error { return u.containerDetach(r) })
	g.Bind("CONTAINER_SHOW", func(r *dcl.Result) error { return u.containerShow(r) })

	g.Bind("DQ_ADD", func(r *dcl.Result) error { return u.dqAdd(r) })
	g.Bind("DQ_MODIFY", func(r *dcl.Result) error { return u.dqModify(r) })
	g.Bind("DQ_REMOVE", func(r *dcl.Result) error { return u.dqRemove(r) })
	g.Bind("DQ_SHOW", func(r *dcl.Result) error { return u.dqShow(r) })
	g.Bind("DQ_CREATE", func(r *dcl.Result) error { return u.dqVolume(r, dqCreate) })
	g.Bind("DQ_ENABLE", func(r *dcl.Result) error { return u.dqVolume(r, dqEnable) })
	g.Bind("DQ_DISABLE", func(r *dcl.Result) error { return u.dqVolume(r, dqDisable) })
	g.Bind("DQ_REBUILD", func(r *dcl.Result) error { return u.dqVolume(r, dqRebuild) })
}

// help is HELP: the topic looked up in SYSMAN's help library.
func (u *Utility) help(topic string) error {
	if u.Help == nil {
		_, _ = io.WriteString(u.Out, "%GOVAX-W-NOHELP, SYSMAN has no help library here\n")

		return nil
	}

	if err := u.Help(topic); err != nil {
		fmt.Fprintf(u.Out, "%%%s\n", err)
	}

	return nil
}
