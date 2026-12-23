package dclcmd

import (
	"errors"
	"strings"
	"time"

	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// SET SECURITY and VMS's obsolete forms of it, SET FILE/PROTECTION and
// /OWNER_UIC, SET PROTECTION=(code) file, and SET ACL
// (docs/planning/PHASE-93 - file protection.md, subtask 11, Decision 10,
// and A.4's "Changing profiles").
//
// A file's profile is its owner (a UIC, or an identifier), its protection
// code, and its access control list. Changing any of it needs control
// access to the file: the system and owner categories have it, and so
// does anyone an ACE gives CONTROL. Giving the file a different owner
// needs more, security.CanChangeOwner's rule: an owner can't give a file
// away without privilege, though one with CONTROL may change everything
// else.
//
// Every form runs the same code, SetSecurity, with a SecurityForm that
// decides only the messages each form shows, as VMS 7.1's showed them.

// SecurityForm is which command is changing a profile.
type SecurityForm int

// The forms.
const (
	// FormSecurity is SET SECURITY.
	FormSecurity SecurityForm = iota

	// FormFile is SET FILE/PROTECTION and /OWNER_UIC.
	FormFile

	// FormProtection is SET PROTECTION[=(code)] file.
	FormProtection

	// FormACL is SET ACL.
	FormACL
)

// SecurityOptions is one SET SECURITY command (or an obsolete form of
// it), as the console's grammar read it.
type SecurityOptions struct {
	Form SecurityForm

	// Files are the files named: SET SECURITY's one specification, SET
	// FILE's list.
	Files []string

	// Protection is /PROTECTION's code, an element per category as typed
	// ("S:RWED", "W"); with HasProtection and no elements, the process's
	// default protection (SET FILE/PROTECTION and SET PROTECTION with no
	// code, A.4 answer 11).
	Protection    []string
	HasProtection bool

	// Owner is /OWNER's (or /OWNER_UIC's) UIC or identifier; with
	// HasOwner and no text, the process's UIC (SET FILE/OWNER_UIC).
	Owner    string
	HasOwner bool

	// Default is /DEFAULT: the process's default protection (for a
	// directory, its parent's less delete), the process's UIC, and only
	// the protected ACEs kept.
	Default bool

	// Like is /LIKE=NAME=file's file, and CopyAttributes /COPY_ATTRIBUTE's
	// keywords, of which OWNER also copies the owner.
	Like           string
	CopyAttributes []string

	// ACL is /ACL's entries' text, "(ace)" or "((ace),(ace))", HasACL
	// whether /ACL was given (with no value it names no entries). After,
	// Replace, and Delete are /AFTER's and /REPLACE's entries and
	// /DELETE's value ("" or "ALL"), HasDelete whether it was given.
	ACL       string
	HasACL    bool
	After     string
	Replace   string
	Delete    string
	HasDelete bool

	// Expiration is SET FILE/EXPIRATION_DATE's time, HasExpiration
	// whether it was given; NoExpiration is /NOEXPIRATION_DATE, which
	// takes the date away.
	Expiration    string
	HasExpiration bool
	NoExpiration  bool

	// VersionLimit is SET FILE/VERSION_LIMIT's value ("" for none given,
	// which is 32767, as SET DIRECTORY's), HasVersionLimit whether it
	// was given.
	VersionLimit    string
	HasVersionLimit bool

	// EraseOnDelete is SET FILE/ERASE_ON_DELETE (true) or
	// /NOERASE_ON_DELETE (false), HasEraseOnDelete whether either was
	// given: the file's erase characteristic, FCH$V_ERASE, which has
	// DELETE and PURGE erase its blocks.
	EraseOnDelete    bool
	HasEraseOnDelete bool

	// NoBackup is SET FILE/NOBACKUP (true) or /BACKUP (false), the
	// file's NOBACKUP characteristic, HasNoBackup whether either was
	// given (docs/planning/PHASE-202 - image and incremental backup.md,
	// subtask 6: the DCL Dictionary's SET FILE, which has no /BACKUP
	// date).
	NoBackup    bool
	HasNoBackup bool

	// Remove is SET FILE/REMOVE: each file's directory entry taken away,
	// the file left; Enter is SET FILE/ENTER's alias, HasEnter whether
	// it was given: the file given another name (setfileentry.go).
	Remove   bool
	Enter    string
	HasEnter bool

	// Attributes is SET FILE/ATTRIBUTES' keywords, each with its value
	// (setfileattr.go): the file's record attributes changed.
	Attributes []dcl.KeywordValue

	// Log is /LOG: each file changed is reported, %SET-I-MODIFIED.
	Log bool

	// Template is /PROFILE=TEMPLATE=name's template ("" for /PROFILE=
	// TEMPLATE alone, the DEFAULT template), HasProfile whether
	// /PROFILE named a template: with /CLASS=SECURITY_CLASS, the
	// template changed (classsecurity.go).
	Template   string
	HasProfile bool

	// Selection is the file selection qualifiers: which of the files
	// found are changed.
	Selection SelectionQualifiers

	// Class is /CLASS's object class; only FILE is supported.
	Class string
}

// setFacility is the SET utility's facility number, which its condition
// values carry (unconfirmed: the probe's logs show SET's messages, not
// their values).
const setFacility = 119

// setStatus is a SET message's condition value: a shared message's (SHR$)
// number in SET's facility, or for one of SET's own a number of its own
// (bit 15, the facility-specific bit), each with its severity.
func setStatus(shr string, own uint32, severity uint32) uint32 {
	if shr != "" {
		return setFacility<<16 | vmsdef.LibrarySymbols["SHR$_"+shr]&^7 | severity
	}

	return setFacility<<16 | 0x8000 | own<<3 | severity
}

// SET's messages: the severities are the logs' (W 0, S 1, E 2, I 3, F 4).
var (
	setOpenIn  = setStatus("OPENIN", 0, 2)
	setOpenOut = setStatus("OPENOUT", 0, 2)

	// SET FILE's file not found (VMS 7.1's %X1077123C: testdata/msg157,
	// F17).
	setSearchFail = setStatus("SEARCHFAIL", 0, 4)
	setWriteErr   = setStatus("WRITEERR", 0, 4)

	// The SET FILE/OWNER_UIC refused for its new owner's disk quota.
	ssExDiskQuota = vmsdef.Symbols["SS$_EXDISKQUOTA"]
	setSyntax     = setStatus("SYNTAX", 0, 4)
	setModified   = setStatus("", 1, 3)
	setProtected  = setStatus("", 79, 3)

	// SET DIRECTORY/LOG's MODIFIED, its own message 53 (VMS 7.1's
	// %X107781AB, testdata/sel139's G01), and SET FILE/ATTRIBUTES/LOG's
	// (testdata/bck196's A01).
	setDirModified = setStatus("", 53, 3)
	setProNotChg   = setStatus("", 2, 2)

	// SET FILE/PROTECTION's PROERR, SET's own message 12, the
	// command's $STATUS after it: VMS 7.1's %X10778062 (testdata/
	// rms200's C06).
	setProErr = setStatus("", 12, 2)

	setNoHidden  = setStatus("", 4, 2)
	setNoSuchACE = setStatus("", 5, 0)
)

// The secondary statuses SET's messages show.
var (
	libSyntaxErr = vmsdef.Symbols["LIB$_SYNTAXERR"]
	libInvArg    = vmsdef.Symbols["LIB$_INVARG"]
	ssIVACL      = vmsdef.Symbols["SS$_IVACL"]
)

// securityReport collects a command's messages as it goes, in order, and
// the condition value of the last failure: SET goes on to the next file
// after one it couldn't change, as VMS's did.
type securityReport struct {
	c      *Context
	status uint32

	// success is a success status that is the command's $STATUS when
	// nothing failed (SET-I-PROTECTED), 0 for none.
	success uint32
}

// message shows a message, "%SET-E-OPENIN, ...", and the secondary
// statuses' lines under it, and remembers status if it is a failure.
func (r *securityReport) message(status uint32, text string, secondary ...uint32) {
	r.c.Printf("%%%s\n", text)

	for _, s := range secondary {
		r.c.Printf("%s\n", ConditionLine(s))
	}

	if status&1 == 0 {
		r.status = status
	}

	// SET FILE/PROTECTION/LOG's PROTECTED, and SET DIRECTORY/LOG's
	// MODIFIED, is the command's $STATUS when nothing failed, as VMS 7.1
	// left it (testdata/sel139's F01, G01); SET SECURITY's MODIFIED isn't
	// (F06 left SS$_NORMAL).
	if status == setProtected || status == setDirModified {
		r.success = status
	}
}

// result is the command's error: nil if nothing failed, else the last
// failure's status, its messages already shown.
func (r *securityReport) result() error {
	if r.status == 0 && r.success != 0 {
		return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: r.success | stsInhibitMsg, Text: "SET succeeded"})
	}

	if r.status == 0 {
		return nil
	}

	return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: r.status | stsInhibitMsg, Text: "SET failed"})
}

// syntaxError is SET's refusal of a value: "%SET-F-SYNTAX, error parsing
// 'text'", with the secondary status's line if there is one.
func syntaxError(text string, secondary ...uint32) error {
	lines := []string{"SET-F-SYNTAX, error parsing '" + text + "'"}
	for _, s := range secondary {
		lines = append(lines, ConditionLine(s))
	}

	return vmserrors.ConditionError{Status: setSyntax, Text: strings.Join(lines, "\n")}
}

// securityChange is what SetSecurity has read from its options before it
// looks at any file.
type securityChange struct {
	opts SecurityOptions

	creds security.Credentials
	names security.Names

	owner     security.UIC
	acl       [][]byte // /ACL's entries
	after     []byte   // /AFTER's entry
	replace   [][]byte // /REPLACE's entries
	like      *rms.SecurityObject
	copyOwner bool // /LIKE copies the owner too

	// selection is the file selection qualifiers, read.
	selection rms.FileSelection

	// now is the system's time, which a revised file is dated by
	// (Context.systemNow); nil is the host's.
	now func() uint64

	// expires is /EXPIRATION_DATE's time, read (0 for
	// /NOEXPIRATION_DATE).
	expires uint64

	// versionLimit is /VERSION_LIMIT's limit, read.
	versionLimit uint16

	// recordAttributes is /ATTRIBUTES' fields and their values, read
	// (readFileAttributes); nil for none.
	recordAttributes map[rms.RecordAttribute]uint32

	// access names the access bits in an ACE's text: nil for a file's
	// (READ, WRITE, EXECUTE, DELETE, CONTROL), a queue's for /CLASS=QUEUE,
	// a device's for /CLASS=DEVICE, a volume's for /CLASS=VOLUME. queue
	// says the object is a queue, whose code's letters are R, S, M, and
	// D; letters are a device's (RWPL) or a volume's (RWCD) protection
	// letters, "" for a file's or a queue's.
	access  security.AccessNames
	queue   bool
	letters string
}

// SetSecurity is SET SECURITY, and with opts.Form its obsolete forms:
// each file named has its profile changed as opts say. A value the
// command can't read stops it before any file is changed; a file it may
// not change (or can't find) is reported, and the others are changed.
func (c *Context) SetSecurity(opts SecurityOptions) error {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	if isQueueClass(opts.Class) {
		return c.setQueueSecurity(opts)
	}

	if isDeviceClass(opts.Class) {
		return c.setDeviceSecurity(opts)
	}

	if isSecurityClass(opts.Class) {
		return c.setClassSecurity(opts)
	}

	if isVolumeClass(opts.Class) {
		return c.setVolumeSecurity(opts)
	}

	if c.ContainerSession == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	if opts.Class != "" && !strings.HasPrefix("FILE", strings.ToUpper(opts.Class)) {
		// Files and queues have profiles SET changes here (Phase 93's
		// Decision 10, Phase 98's Decision 8; other classes unconfirmed:
		// VMS 7.1 has them).
		return vmserrors.NewSegment(vmserrors.CLI_IVKEYW, strings.ToUpper(opts.Class))
	}

	// /REMOVE and /ENTER change no attribute: a negated change
	// (/NOBACKUP, /NOERASE_ON_DELETE, /NOEXPIRATION_DATE), which the
	// grammar's DISALLOW doesn't see, conflicts as a given one does.
	if (opts.Remove || opts.HasEnter) && (opts.HasNoBackup || opts.HasEraseOnDelete || opts.HasExpiration || opts.NoExpiration) {
		segment := "REMOVE"
		if !opts.Remove {
			segment = "ENTER"
		}

		return vmserrors.NewSegment(vmserrors.CLI_CONFLICT, segment)
	}

	ch := &securityChange{opts: opts, creds: c.ContainerSession.Identity(), names: rightsNames{c}, now: c.systemNow}
	if err := ch.read(c); err != nil {
		return err
	}

	report := &securityReport{c: c}

	for _, spec := range opts.Files {
		// QUIT at a /CONFIRM question ends the list.
		if ch.selection.Confirm.Quit() {
			break
		}

		// A tape's files have no security profile to change.
		if c.tapeSecurity(ch, report, spec) {
			continue
		}

		objects, err := c.ContainerSession.SecurityObjects(spec)
		if err != nil {
			ch.notFound(report, c, spec, err)

			continue
		}

		// The file selection qualifiers choose among the files found; a
		// specification with none selected says nothing, as VMS 7.1's
		// SET FILE and SET SECURITY (testdata/sel139's F02, F07).
		for i, o := range objects {
			if !ch.selected(o) {
				continue
			}

			// Between two files the machine may be given up (context.go).
			if i > 0 {
				c.yieldPoint()
			}

			// /CONFIRM, asked before the file's access is checked, in
			// each command's words (confirmQuestionFor).
			if !ch.selection.Confirm.Confirm(ch.confirmQuestionFor(o)) {
				continue
			}

			if opts.Remove || opts.HasEnter {
				c.changeEntry(ch, report, o)
			} else {
				ch.change(report, o)
			}
		}

	}

	return report.result()
}

// confirmQuestionFor is /CONFIRM's question about o, as VMS 7.1 asked
// it (testdata/sel139's K12, K13): SET FILE/PROTECTION's "Change
// protection of file DUA1:[W]A3.LIS;1? [N]: ", and SET SECURITY's
// "Modify security attributes on A1.TXT;1 [N]: ", the file's name, type,
// and version alone. SET FILE's question for its other changes
// (/OWNER_UIC, /ACL) wasn't asked; govax asks it in the same words,
// "Change attributes of file" (unconfirmed).
func (ch *securityChange) confirmQuestionFor(o *rms.SecurityObject) string {
	if ch.opts.Form == FormFile {
		what := "attributes"
		if codeText(ch.opts.Protection) != "" && !ch.opts.HasOwner && len(ch.opts.ACL) == 0 {
			what = "protection"
		}

		return "Change " + what + " of file " + o.Name + "? " + confirmDefault
	}

	name := o.Name
	if i := strings.LastIndexAny(name, "]>:"); i >= 0 {
		name = name[i+1:]
	}

	return "Modify security attributes on " + name + " " + confirmDefault
}

// read reads the options' values: the protection code's letters, the
// UICs, the ACEs, and the /LIKE file, each refused with SET's own
// message, as VMS 7.1's were (A.4, "Forms and their errors").
func (ch *securityChange) read(c *Context) error {
	opts := ch.opts

	// /EXPIRATION_DATE's time, as /SINCE's is read.
	if opts.HasExpiration {
		v, ok := c.parseTime(opts.Expiration)
		if !ok {
			return vmserrors.NewSegment(vmserrors.CLI_IVATIME, strings.ToUpper(opts.Expiration))
		}

		ch.expires = v
	}

	// /ATTRIBUTES' values, every one checked before a file is changed.
	attrs, err := readFileAttributes(c, opts.Attributes)
	if err != nil {
		return err
	}

	ch.recordAttributes = attrs

	// /VERSION_LIMIT's value, read as SET DIRECTORY reads it.
	if opts.HasVersionLimit {
		ch.versionLimit = rms.MaxVersionLimit

		if text := strings.TrimSpace(opts.VersionLimit); text != "" {
			n, ok := parseVersionLimit(text)
			if !ok {
				return vmserrors.NewSegment(vmserrors.CLI_NUMBER, strings.ToUpper(text))
			}

			ch.versionLimit = n
		}
	}

	if code := codeText(opts.Protection); code != "" {
		switch {
		case ch.queue:
			// A queue's letters (unconfirmed: the probe gave no bad one).
			if _, err := jobqueue.ParseProtection(code, 0); err != nil {
				return syntaxError(code, libSyntaxErr)
			}
		case ch.letters != "":
			// A device's or a volume's letters (unconfirmed, as a
			// queue's).
			if _, err := security.ParseProtectionLetters(code, 0, ch.letters); err != nil {
				return protectionSyntax(err, code)
			}
		default:
			if _, err := security.ParseProtection(code, 0); err != nil {
				return protectionSyntax(err, code)
			}
		}
	}

	if opts.HasOwner {
		ch.owner = ch.creds.UIC

		if opts.Owner != "" {
			uic, err := security.ParseUIC(opts.Owner, c.identifierLookup())
			if err != nil {
				return syntaxError(opts.Owner)
			}

			ch.owner = uic
		}
	}

	// A /BY_OWNER that names no identifier is CLI-F-NOSUCHID, as on
	// every command (VMS 7.1, testdata/sel139's I01, I02).
	sel, err := c.FileSelection(opts.Selection)
	if err != nil {
		return err
	}

	ch.selection = sel

	if ch.acl, err = ch.entries(opts.ACL); err != nil {
		return err
	}

	if ch.replace, err = ch.entries(opts.Replace); err != nil {
		return err
	}

	after, err := ch.entries(opts.After)
	if err != nil {
		return err
	}

	if len(after) > 0 {
		ch.after = after[0]
	}

	for _, ace := range append(append([][]byte{}, ch.acl...), ch.replace...) {
		if security.DecodeACE(ace).Has(security.OptionHidden) {
			return vmserrors.ConditionError{Status: setNoHidden, Text: "SET-E-NOHIDDEN, cannot modify hidden ACEs"}
		}
	}

	for _, kw := range opts.CopyAttributes {
		if strings.HasPrefix("OWNER", strings.ToUpper(kw)) {
			ch.copyOwner = true
		}
	}

	if opts.Like != "" {
		like, err := c.ContainerSession.FindSecurityObject(opts.Like)
		if err != nil || !like.MayRead() {
			// The /LIKE file's refusals are unconfirmed: the probe's
			// were all readable.
			if err == nil {
				err = rms.ErrNoPrivilege
			}

			report := &securityReport{c: c}
			ch.notFound(report, c, opts.Like, err)

			return report.result()
		}

		ch.like = like
	}

	return nil
}

// codeText is a protection code's elements as one text, "S:R,W:RE"; ""
// for none (a /PROTECTION with no value).
func codeText(code []string) string {
	var parts []string

	for _, p := range code {
		if p != "" {
			parts = append(parts, p)
		}
	}

	return strings.Join(parts, ",")
}

// protectionSyntax is SET's refusal of a protection code's letters:
// %SET-F-SYNTAX naming the code, with LIB$TPARSE's SYNTAXERR for letters
// that aren't R, W, E, and D, and INVARG for a category given twice.
func protectionSyntax(err error, code string) error {
	var unknown security.ErrUnknownCategory
	if errors.As(err, &unknown) {
		return vmserrors.NewSegment(vmserrors.CLI_IVKEYW, unknown.Name)
	}

	if errors.Is(err, security.ErrRepeatedCategory) {
		return syntaxError(code, libInvArg)
	}

	return syntaxError(code, libSyntaxErr)
}

// entries reads an $ACL value's entries, "(ace)" or "((ace),(ace),...)",
// each by $PARSE_ACL's grammar. A refusal is %SET-F-SYNTAX quoting the
// entry from the item that failed to its end, with SS$_NOSUCHID for an
// unknown identifier and SS$_IVACL (or SS$_IVIDENT) otherwise, as VMS
// 7.1 showed it.
func (ch *securityChange) entries(value string) ([][]byte, error) {
	var aces [][]byte

	for _, text := range splitEntries(value) {
		ace, err := security.ParseACE(text, ch.names, ch.access)
		if err != nil {
			var bad *security.ACEError
			if !errors.As(err, &bad) {
				return nil, err
			}

			status := ssIVACL

			switch bad.Status {
			case security.NoSuchIdentifier:
				status = ssNOSUCHID
			case security.BadIdentifier:
				status = ssIVIDENT
			}

			pos := min(bad.Pos, len(text))

			return nil, syntaxError(text[pos:], status)
		}

		aces = append(aces, ace)
	}

	return aces, nil
}

// splitEntries is an $ACL value's entries' texts: the value itself for
// one entry, "(ace)", or each parenthesized entry of a list, "((a),(b))".
// An empty value has none.
func splitEntries(value string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}

	inner := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(value, "("), ")"))
	if !strings.HasPrefix(value, "(") || !strings.HasPrefix(inner, "(") {
		return []string{value}
	}

	var (
		out   []string
		depth int
		start int
	)

	for i := 0; i < len(inner); i++ {
		switch inner[i] {
		case '(':
			if depth == 0 {
				start = i
			}

			depth++
		case ')':
			if depth--; depth == 0 {
				out = append(out, inner[start:i+1])
			}
		}
	}

	return out
}

// notFound reports a file SET couldn't find or reach, as VMS 7.1's SET
// SECURITY reported a missing file, directory, or device (A.4,
// testdata/msg157's F18):
//
//	%SET-E-OPENOUT, error opening DUA1:[PROT93.SEC]NOSUCH.DAT; as output
//	-RMS-E-FNF, file not found
//
// and its SET FILE (msg157's F17 and W01), severity F:
//
//	%SET-F-SEARCHFAIL, error searching for DUA1:[MSG157]NOSUCH.TXT;
//	-RMS-E-FNF, file not found
//
// the name as $PARSE expanded it, then RMS's condition and the secondary
// condition where VMS shows one (conditionLines). A directory the
// process may not search is OPENIN over RMS$_PRV (unconfirmed).
func (ch *securityChange) notFound(report *securityReport, c *Context, spec string, err error) {
	if denied, ok := rms.IsDenied(err); ok || errors.Is(err, rms.ErrNoPrivilege) {
		name := c.expandedName(spec)
		if denied != nil && denied.Name != "" {
			name = denied.Name
		}

		report.message(setOpenIn, "SET-E-OPENIN, error opening "+name+" as input", rmsPRV)

		return
	}

	cond := c.ContainerSession.Condition(err, spec, "", false)

	var fileErr *rms.DCLFileError
	if !errors.As(err, &fileErr) && cond.Status == rmsReadError {
		// An error that says nothing more is a file not found.
		cond.Status, cond.STV, cond.Name = rmsFileNotFound, 0, c.expandedName(spec)
	}

	secondary := []uint32{cond.Status}
	if cond.STV != 0 && secondaryShown[cond.Status] {
		secondary = append(secondary, cond.STV)
	}

	if ch.opts.Form == FormFile {
		report.message(setSearchFail, "SET-F-SEARCHFAIL, error searching for "+cond.Name, secondary...)

		return
	}

	report.message(setOpenOut, "SET-E-OPENOUT, error opening "+cond.Name+" as output", secondary...)
}

// rmsFileNotFound is RMS$_FNF, and rmsReadError RMS$_RER, the condition
// rms.Session.Condition gives an error it can't classify.
var (
	rmsFileNotFound = vmsdef.Symbols["RMS$_FNF"]
	rmsReadError    = vmsdef.Symbols["RMS$_RER"]
)

// selected reports whether the file selection qualifiers (/EXCLUDE,
// /BY_OWNER, /SINCE and /BEFORE on the date kind chosen) leave the file
// to be changed.
func (ch *securityChange) selected(o *rms.SecurityObject) bool {
	return ch.selection.Empty() || ch.selection.Selects(o.SelectFile())
}

// revisedAt is when a file the change revises is revised: the system's
// time, else the host's.
func (ch *securityChange) revisedAt() uint64 {
	if ch.now != nil {
		return ch.now()
	}

	return vmsdef.Time(time.Now())
}

// change makes one file's change, or reports why it couldn't.
func (ch *securityChange) change(report *securityReport, o *rms.SecurityObject) {
	opts := ch.opts

	if !o.MayChange() {
		ch.refused(report, o.Name)

		return
	}

	profile := o.Profile()
	owner, protection := profile.Owner, profile.Protection

	acl, err := security.DecodeACL(o.ACL())
	if err != nil {
		acl = nil
	}

	if opts.Default {
		// The process's defaults; a directory gets what a new directory
		// in its parent would (A.4, round 2's SD1.DIR).
		protection = security.Protection(ch.creds.DefaultProtection)
		if o.IsDirectory() {
			if p, ok := o.DirectoryDefault(); ok {
				protection = p
			}
		}

		owner = ch.creds.UIC
		acl = protectedOnly(acl)
	}

	if ch.like != nil {
		like := ch.like.Profile()
		protection = like.Protection

		if ch.copyOwner {
			owner = like.Owner
		}

		likeACL, _ := security.DecodeACL(ch.like.ACL())
		acl = append(protectedOnly(acl), propagating(likeACL)...)
	}

	if opts.HasProtection {
		if code := codeText(opts.Protection); code == "" {
			protection = security.Protection(ch.creds.DefaultProtection)
		} else {
			protection, _ = security.ParseProtection(code, protection)
		}
	}

	if opts.HasOwner {
		owner = ch.owner
	}

	aclChanged := opts.Default || ch.like != nil

	if opts.HasACL || opts.HasDelete {
		edited, missing, ok := ch.editACL(acl)
		if !ok {
			report.message(setNoSuchACE, "SET-W-NOSUCHACE, ACE for object "+o.Name+", does not exist")
			report.c.Printf("    %s\n", security.FormatACE(missing, ch.names, nil))
			report.message(setWriteErr, "SET-F-WRITEERR, error writing "+o.Name)

			return
		}

		acl, aclChanged = edited, true
	}

	changed := false

	if owner != profile.Owner || protection != profile.Protection || opts.HasProtection || opts.HasOwner || opts.Default || ch.like != nil {
		changed = true

		if err := o.SetOwnerProtection(owner, protection); err != nil {
			// A new owner whose disk quota hasn't room for the file: VMS
			// 7.1's NOTSET over EXDISKQUOTA, the owner unchanged
			// (testdata/dq164).
			if rms.OverQuota(err) {
				report.message(setNotSet&^7|2, "SET-E-NOTSET, error modifying "+o.Name, ssExDiskQuota)

				return
			}

			report.message(setWriteErr, "SET-F-WRITEERR, error writing "+o.Name, ssNOPRIV)

			return
		}
	}

	if aclChanged {
		changed = true

		if err := o.SetACL(security.EncodeACL(acl)); err != nil {
			report.message(setWriteErr, "SET-F-WRITEERR, error writing "+o.Name, ssNOPRIV)

			return
		}
	}

	if opts.HasExpiration || opts.NoExpiration {
		changed = true

		if err := o.SetExpiration(ch.expires); err != nil {
			report.message(setWriteErr, "SET-F-WRITEERR, error writing "+o.Name, ssNOPRIV)

			return
		}
	}

	if opts.HasVersionLimit {
		changed = true

		if err := o.SetVersionLimit(ch.versionLimit); err != nil {
			report.message(setWriteErr, "SET-F-WRITEERR, error writing "+o.Name, ssNOPRIV)

			return
		}
	}

	// /ERASE_ON_DELETE revised the file, as the rest do (VMS 7.1:
	// testdata/vol194's J03, revision 2).
	if opts.HasEraseOnDelete {
		changed = true

		if err := o.SetEraseOnDelete(opts.EraseOnDelete); err != nil {
			report.message(setWriteErr, "SET-F-WRITEERR, error writing "+o.Name, ssNOPRIV)

			return
		}
	}

	// /[NO]BACKUP revises the file, as /ERASE_ON_DELETE does
	// (unconfirmed: inc202 didn't look).
	if opts.HasNoBackup {
		changed = true

		if err := o.SetNoBackup(opts.NoBackup); err != nil {
			report.message(setWriteErr, "SET-F-WRITEERR, error writing "+o.Name, ssNOPRIV)

			return
		}
	}

	// /ATTRIBUTES: the record attributes, written as given.
	if len(ch.recordAttributes) > 0 {
		changed = true

		if err := o.SetRecordAttributes(ch.recordAttributes); err != nil {
			report.message(setWriteErr, "SET-F-WRITEERR, error writing "+o.Name, ssNOPRIV)

			return
		}
	}

	// The change revises the file, once, as VMS 7.1's SET did
	// (testdata/sel139's round 2, C.3).
	if changed {
		if err := o.Revise(ch.revisedAt()); err != nil {
			report.message(setWriteErr, "SET-F-WRITEERR, error writing "+o.Name, ssNOPRIV)

			return
		}
	}

	if opts.Log {
		// SET FILE/PROTECTION alone says what the protection became, as
		// VMS 7.1's did, %X1077827B (testdata/sel139's F01); every other
		// change says MODIFIED.
		if opts.Form == FormFile && opts.HasProtection && !opts.HasOwner && !opts.HasACL && !opts.HasDelete && !opts.Default && ch.like == nil {
			code := strings.Trim(protection.Code(), "()")
			report.message(setProtected, "SET-I-PROTECTED, "+o.Name+" file protection changed to "+code)

			return
		}

		// SET FILE/ATTRIBUTES' MODIFIED is message 53, SET DIRECTORY's,
		// which is the command's $STATUS: VMS 7.1's %X107781AB
		// (testdata/bck196's A01, A04).
		status := setModified
		if len(ch.recordAttributes) > 0 {
			status = setDirModified
		}

		report.message(status, "SET-I-MODIFIED, "+o.Name+" modified")
	}
}

// refused reports a file the process may not change, each form as VMS
// 7.1's showed it (A.4, "Statuses and messages"): SET SECURITY's OPENIN,
// SET FILE/PROTECTION's PRONOTCHG and PROERR, SET PROTECTION's PRONOTCHG
// alone. SET FILE/OWNER_UIC and SET ACL take SET SECURITY's
// (unconfirmed).
func (ch *securityChange) refused(report *securityReport, name string) {
	switch {
	case ch.opts.Form == FormProtection:
		report.message(setProNotChg, "SET-E-PRONOTCHG, protection on "+name+" not changed", ssNOPRIV)
	case ch.opts.Form == FormFile && ch.opts.HasProtection:
		report.message(setProNotChg, "SET-E-PRONOTCHG, protection on "+name+" not changed", ssNOPRIV)
		report.message(setProErr, "SET-E-PROERR, error protecting "+name, ssNOPRIV)
	default:
		report.message(setOpenIn, "SET-E-OPENIN, error opening "+name+" as input", ssNOPRIV)
	}
}

// libInvFilSpe is LIB$_INVFILSPE, the reason SET FILE/PROTECTION gave
// for a tape's file.
var libInvFilSpe = vmsdef.Symbols["LIB$_INVFILSPE"]

// tapeSecurity reports a change to the files spec names on a labeled
// tape, and is false when spec names none: each file found is refused,
// as VMS 7.1 refused them (testdata/rms200's C06): SET FILE/PROTECTION
// with PRONOTCHG and PROERR over LIB$_INVFILSPE, SET SECURITY with
// WRITEERR over SS$_NOSUCHFILE, the name the tape's. SET PROTECTION
// takes SET FILE's PRONOTCHG alone, and SET FILE's other changes SET
// SECURITY's WRITEERR (unconfirmed). None found is SET's file not
// found, as on a disk.
func (c *Context) tapeSecurity(ch *securityChange, report *securityReport, spec string) bool {
	s := c.ContainerSession

	n, ok := s.TapeNameOf(spec)
	if !ok {
		return false
	}

	files, err := s.TapeFilesWaiting(n)
	if err != nil {
		ch.notFound(report, c, spec, err)

		return true
	}

	for _, e := range files {
		name := n.Spec(e.Name, e.Version)

		switch {
		case ch.opts.Form == FormProtection:
			report.message(setProNotChg, "SET-E-PRONOTCHG, protection on "+name+" not changed", libInvFilSpe)
		case ch.opts.Form == FormFile && ch.opts.HasProtection:
			report.message(setProNotChg, "SET-E-PRONOTCHG, protection on "+name+" not changed", libInvFilSpe)
			report.message(setProErr, "SET-E-PROERR, error protecting "+name, libInvFilSpe)
		default:
			report.message(setWriteErr, "SET-F-WRITEERR, error writing "+name, ssNoSuchFile)
		}
	}

	return true
}

// protectedOnly is acl's protected entries, which /DEFAULT and /LIKE keep
// (A.4: L1.DAT kept its PROTECTED ACE; L2.DAT kept its own before L1's).
func protectedOnly(acl []security.ACE) []security.ACE {
	var out []security.ACE

	for _, a := range acl {
		if a.Has(security.OptionProtected) {
			out = append(out, a)
		}
	}

	return out
}

// propagating is acl without its NOPROPAGATE entries, what /LIKE copies.
func propagating(acl []security.ACE) []security.ACE {
	var out []security.ACE

	for _, a := range acl {
		if !a.Has(security.OptionNoPropagate) {
			out = append(out, a)
		}
	}

	return out
}

// editACL makes /ACL's change to acl (A.4, "Changing profiles"):
//
//   - with /DELETE=ALL, every entry goes, and /ACL's entries are added;
//   - with /DELETE and /ACL's entries, each is deleted, matched as
//     $CHANGE_ACL matches (security.MatchACE), and one not there stops
//     the change (missing is it); with /DELETE alone, every entry but the
//     protected ones goes;
//   - with /REPLACE, each of /ACL's entries is replaced in place by
//     /REPLACE's, in turn;
//   - otherwise /ACL's entries are added, in order, before the first
//     entry or after /AFTER's; an entry already there for the same
//     identifiers (or of the same type, for any other kind) is taken out
//     first, as VMS 7.1 replaced (PROT93A,PROTECTED,EXECUTE) by
//     (PROT93A,NOPROPAGATE,DELETE).
func (ch *securityChange) editACL(acl []security.ACE) (out []security.ACE, missing []byte, ok bool) {
	opts := ch.opts

	switch {
	case opts.HasDelete && strings.HasPrefix("ALL", strings.ToUpper(opts.Delete)) && opts.Delete != "":
		acl = nil

	case opts.HasDelete:
		if len(ch.acl) == 0 {
			return protectedOnly(acl), nil, true
		}

		for _, want := range ch.acl {
			i := findACE(acl, want, security.MatchACE)
			if i < 0 {
				return nil, want, false
			}

			acl = append(acl[:i:i], acl[i+1:]...)
		}

		return acl, nil, true

	case opts.Replace != "":
		for k, want := range ch.acl {
			i := findACE(acl, want, security.MatchACE)
			if i < 0 {
				return nil, want, false
			}

			if k < len(ch.replace) {
				acl[i] = security.DecodeACE(ch.replace[k])
			}
		}

		return acl, nil, true
	}

	if len(ch.acl) == 0 {
		return acl, nil, true
	}

	for _, add := range ch.acl {
		if i := findACE(acl, add, sameSubject); i >= 0 {
			acl = append(acl[:i:i], acl[i+1:]...)
		}
	}

	at := 0

	if ch.after != nil {
		i := findACE(acl, ch.after, security.MatchACE)
		if i < 0 {
			return nil, ch.after, false
		}

		at = i + 1
	}

	added := make([]security.ACE, 0, len(ch.acl))
	for _, add := range ch.acl {
		added = append(added, security.DecodeACE(add))
	}

	out = append(append(append([]security.ACE{}, acl[:at]...), added...), acl[at:]...)

	return out, nil, true
}

// findACE is the index of acl's first entry match says is want, or -1.
func findACE(acl []security.ACE, want []byte, match func(ace, want []byte) bool) int {
	for i, a := range acl {
		if match(a.Data, want) {
			return i
		}
	}

	return -1
}

// sameSubject reports whether ace is an entry an added entry want takes
// the place of: an identifier entry for the same identifiers, whatever
// its options and access; a default protection entry or a creator entry,
// of which an ACL has one; any other kind by $CHANGE_ACL's matching
// (unconfirmed beyond identifier entries).
func sameSubject(ace, want []byte) bool {
	a, w := security.DecodeACE(ace), security.DecodeACE(want)
	if a.Type != w.Type {
		return false
	}

	switch w.Type {
	case security.TypeIdentifier:
		if len(a.Identifiers) != len(w.Identifiers) {
			return false
		}

		for i := range a.Identifiers {
			if a.Identifiers[i] != w.Identifiers[i] {
				return false
			}
		}

		return true
	case security.TypeDefaultProtection, security.TypeCreator:
		return true
	}

	return security.MatchACE(ace, want)
}

// rightsNames is the process's rights database as security.Names, for
// an ACE's identifiers; SYSTEM's names alone without a process.
type rightsNames struct{ c *Context }

func (n rightsNames) IdentifierValue(name string) (uint32, bool) {
	if n.c.RTL == nil {
		return 0, false
	}

	v, status := n.c.RTL.IdentifierValue(name)

	return v, status == 0
}

func (n rightsNames) IdentifierName(id uint32) (string, bool) {
	if n.c.RTL == nil {
		return "", false
	}

	return n.c.RTL.IdentifierName(id)
}
