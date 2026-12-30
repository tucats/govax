package dclcmd

import (
	"strings"

	"github.com/tucats/govax/internal/message/section"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
	"github.com/tucats/govax/internal/vmsimage"
)

// SET MESSAGE
// (docs/planning/PHASE-214 - message utility.md, Decisions 12 and 13).
//
// The command does two things for the process, and one command may do
// both:
//
//   - It says which fields of a message the process is shown, with
//     /FACILITY, /SEVERITY, /IDENTIFICATION, and /TEXT, each of which
//     may be negated. The answer is the process's message mask
//     (corevms's messagemask.go).
//   - It names the process message file, a file of messages that
//     $GETMSG searches after the running image's and before the
//     system's (corevms's processmessages.go). /DELETE takes the file
//     away.
//
// What VMS 7.1 did with each form is testdata/msg214b's M and Q cases.

// SetMessageOptions are SET MESSAGE's parameter and qualifiers.
type SetMessageOptions struct {
	// File is the message file's specification, empty for none. Its
	// default type is EXE.
	File string

	// Delete is /DELETE: the process message file is taken away.
	Delete bool

	// On and Off are the fields that the field qualifiers turn on and
	// off, as bits of the message mask (vmserrors.FieldFacility and the
	// rest). A field in neither stays as it is.
	On, Off uint32
}

// MessageFields are SET MESSAGE's field qualifiers and the mask's bit of
// each, in the order that F$ENVIRONMENT("MESSAGE") lists them.
var MessageFields = []struct {
	Qualifier string
	Bit       uint32
}{
	{"FACILITY", vmserrors.FieldFacility},
	{"SEVERITY", vmserrors.FieldSeverity},
	{"IDENTIFICATION", vmserrors.FieldIdent},
	{"TEXT", vmserrors.FieldText},
}

// messageFileType is the default file type of SET MESSAGE's file.
const messageFileType = "EXE"

// The conditions that SET MESSAGE reports, as VMS 7.1 reported them.
var (
	cliConfQual   = vmsdef.LibrarySymbols["CLI$_CONFQUAL"]
	ssIvSecIDCtl  = vmsdef.Symbols["SS$_IVSECIDCTL"]
	setMessageDNA = "." + messageFileType
)

// SetMessage is the SET MESSAGE command.
//
// Each field qualifier changes its own bit of the mask and keeps the
// others, and SET MESSAGE with no qualifier and no file changes nothing
// (testdata/msg214b's Q09).
//
// A file replaces the process message file that there was. The old file
// goes before the new one is looked for: after a SET MESSAGE that
// failed because its file was not there, VMS 7.1 had no message file
// (M05). A file that is not a message file is refused with
// SS$_IVSECIDCTL, whatever it is: a command procedure, an object
// module, a program, and a shareable image that has code beside its
// messages were all refused so (M06).
//
// The command's status has STS$M_INHIB_MSG set, on success too
// (%X10000001), as VMS's has. A failure is shown as its condition's
// message alone, with no line that names the file.
func (c *Context) SetMessage(opts SetMessageOptions) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	// /DELETE with a file is refused before anything changes:
	// %CLI-E-CONFQUAL, conflicting qualifiers (M06).
	if opts.Delete && opts.File != "" {
		return setMessageFailure(cliConfQual)
	}

	c.RTL.SetMessageMask(c.RTL.MessageMask()&^opts.Off | opts.On)

	if opts.Delete || opts.File != "" {
		c.RTL.SetMessageFile(nil)
	}

	if opts.File != "" {
		entries, err := c.readMessageFile(opts.File)
		if err != nil {
			return err
		}

		c.RTL.SetMessageFile(entries)
	}

	if c.SetStatus != nil {
		c.SetStatus(ssNormal | stsInhibitMsg)
	}

	return nil
}

// readMessageFile reads the message file that spec names, with the
// process's access to it, and returns its message vector.
//
// The failures are RMS's condition for a file that can't be found or
// read (RMS$_FNF for one that is not there, RMS$_WLD for a wildcard),
// and SS$_IVSECIDCTL for a file that is not a message file
// (messageFileEntries).
func (c *Context) readMessageFile(spec string) ([]section.Entry, error) {
	s := c.ContainerSession

	// The command takes one file: "%RMS-F-WLD, invalid wildcard
	// operation" (M06).
	if hasWildcard(spec) {
		return nil, setMessageFailure(rmsWLD)
	}

	loc, err := s.Locate(spec, false)
	if err != nil {
		return nil, c.messageFileFailure(err, spec)
	}

	data, _, err := s.ReadRawFile(loc.WithDefaultType(messageFileType))
	if err != nil {
		return nil, c.messageFileFailure(err, spec)
	}

	entries, ok := messageFileEntries(data)
	if !ok {
		return nil, setMessageFailure(ssIvSecIDCtl)
	}

	return entries, nil
}

// messageFileEntries returns the message vector of data, a message
// file's bytes, and whether data is a message file.
//
// A message file is an image whose first image section is a message
// section. That is what LINK/SHAREABLE makes of a message object module
// alone, and VMS 7.1 accepted three such files. It refused a program
// that has a message section among its sections, a program whose
// message section points to another file, and a shareable image whose
// message section follows a section of code (testdata/msg214b's M06).
// Which test of the image VMS makes is unconfirmed; this one agrees
// with every case of the probe.
//
// The file's own messages are what the process is given. A file whose
// vector holds only pointers to other files has none, and is refused.
func messageFileEntries(data []byte) ([]section.Entry, bool) {
	img, err := vmsimage.ReadImage(data)
	if err != nil || len(img.Messages) == 0 {
		return nil, false
	}

	first := img.Messages[0]
	if first.ISD != 0 || first.Err != nil {
		return nil, false
	}

	for _, e := range first.Entries {
		if e.Messages != nil {
			return first.Entries, true
		}
	}

	return nil, false
}

// messageFileFailure is the failure of SET MESSAGE to find or read its
// file: the condition that RMS gives the error, alone. VMS 7.1 showed
// "%RMS-E-FNF, file not found" and no more (M05).
func (c *Context) messageFileFailure(err error, spec string) error {
	status := c.ContainerSession.Condition(err, spec, setMessageDNA, false).Status
	if status == 0 || status&1 != 0 {
		status = rmsReadError
	}

	return setMessageFailure(status)
}

// setMessageFailure is SET MESSAGE's failure with condition value
// status: the condition's message, and a status that has
// STS$M_INHIB_MSG set, as VMS's SET shows and returns it.
func setMessageFailure(status uint32) error {
	return vmserrors.ConditionError{
		Status: status | stsInhibitMsg,
		Text:   strings.TrimPrefix(ConditionLine(status), "-"),
	}
}
