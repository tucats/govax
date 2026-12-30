package dclcmd

import (
	"errors"
	"strings"
	"time"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/message"
	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file is the MESSAGE command (docs/planning/PHASE-214 - message
// utility.md, subtask 4): message source files compiled into an object
// module that LINK takes like any other. The compiler is internal/message.
// This file finds the sources, chooses the names, writes the files, and
// reports as VMS 7.1's Message utility does (testdata/msg214).

// messageSourceType is the default file type of a message source file.
const messageSourceType = "MSG"

// MessageOptions is one MESSAGE command.
type MessageOptions struct {
	// Sources are the source files. However they are separated, by plus
	// signs or by commas, they are compiled as one file into one module.
	Sources []string

	// SourceHost says the sources are host files (/HOST).
	SourceHost bool

	// Object is /OBJECT's file, or empty for the first source's name
	// with the type OBJ. NoObject is /NOOBJECT.
	Object   string
	NoObject bool

	// List is /LIST, and ListFile its file, or empty for the first
	// source's name with the type LIS.
	List     bool
	ListFile string

	// NoSymbols is /NOSYMBOLS: the module defines no global symbols.
	NoSymbols bool

	// NoText is /NOTEXT: the module holds no message section.
	NoText bool

	// FileName is /FILE_NAME's value. The module then holds a pointer
	// to that message file in place of the messages.
	FileName string

	// CommandLine is the command as it was typed, which ends the
	// listing.
	CommandLine string
}

// messageProcessor is how the object module's language processor record
// and the listing's headings name the compiler, where VMS's say "Message
// T02-12".
func messageProcessor() string {
	return buildver.Tool("MESSAGE", BuildVersion)
}

// Message compiles message source files and, unless opts.NoObject, writes
// the object module. With opts.List it writes the listing too.
//
// What VMS 7.1 does, which this follows (testdata/msg214's README):
//
//   - A compilation with nothing wrong shows nothing and leaves $STATUS 1.
//   - One with errors shows each line in error with the message under it,
//     then a count, writes no object module, and leaves the worst error's
//     value with the bit that says it was shown.
//   - Sources that define no message are %MESSAGE-E-NOMSGS and an empty
//     object file.
//   - The listing is written either way.
func (c *Context) Message(opts MessageOptions) (err error) {
	// A long command gives the machine up now and then (context.go).
	defer c.yielding()()

	// A file that the process's protection refused is the utility's
	// OPENIN or OPENOUT (openFailure). That VMS's Message utility words
	// it so is unconfirmed.
	defer func() { err = c.openFailure(err, "MESSAGE-F", false) }()

	s := c.ContainerSession

	if len(opts.Sources) == 0 {
		return vmserrors.New(vmserrors.CLI_INSFPRM)
	}

	var (
		sources []message.Source
		files   []rms.FileLocation
	)

	for i, name := range opts.Sources {
		// VMS's MESSAGE takes wildcards in its sources. govax's
		// does not: a difference (DEVIATIONS.md).
		if !opts.SourceHost {
			if err := NoWildcard(name, messageSourceType); err != nil {
				return err
			}
		}

		var (
			loc rms.FileLocation
			err error
		)

		// A name after the first takes what it leaves out from the
		// one before it.
		if i == 0 {
			loc, err = s.Locate(name, opts.SourceHost)
		} else {
			loc, err = s.LocateRelated(name, opts.SourceHost, files[i-1])
		}

		if err != nil {
			return messageSearchFailure(s, TypedFailure(err, name, messageSourceType), name)
		}

		loc = loc.WithDefaultType(messageSourceType)

		lines, found, err := s.ReadRecordFile(loc, rms.TextRecords)
		if err != nil {
			return messageSearchFailure(s, FileFailure(err, loc.Name), name)
		}

		// The listing's headings show each source's revision date.
		// A date that can't be read is no reason to refuse the
		// compilation.
		revised, _ := s.RevisionDate(found)

		sources = append(sources, message.Source{
			Name:    fileName(found.Name),
			Spec:    sourceSpec(found),
			Text:    []byte(JoinLines(lines)),
			Revised: revised,
		})
		files = append(files, found)
	}

	c.yieldPoint()

	r := message.Compile(sources)

	c.yieldPoint()

	for _, line := range r.Terminal() {
		c.Printf("%s\n", line)
	}

	var status error

	if !r.OK() {
		// The messages are shown, so $STATUS has the bit that keeps
		// DCL from showing the value's message again.
		status = vmserrors.InhibitMessage(vmserrors.ConditionError{Status: r.Status | stsInhibitMsg})
	}

	if !opts.NoObject && (r.OK() || r.NoMessages) {
		if err := c.writeMessageObject(r, opts, files); err != nil && status == nil {
			status = err
		}
	}

	if opts.List {
		c.yieldPoint()

		if err := c.writeMessageListing(r, opts, files[0]); err != nil && status == nil {
			status = err
		}
	}

	// A compilation with nothing wrong leaves SS$_NORMAL itself (the
	// probe's C01: %X00000001).
	if status == nil && c.SetStatus != nil {
		c.SetStatus(ssNormal)
	}

	return status
}

// messageSearchFailure is err, a failure to find or read the source that
// the command named as typed, in the Message utility's words (the probe's
// C06):
//
//	%MESSAGE-F-SEARCHFAIL, error searching for NOSUCH
//	-RMS-E-FNF, file not found
//
// A source that was found and may not be read, or that another opener
// holds, is left for the command's OPENIN.
func messageSearchFailure(s *rms.Session, err error, typed string) error {
	var problem *FileProblem
	if !errors.As(err, &problem) {
		return err
	}

	cond := s.Condition(problem.err, problem.Spec, problem.DNA, false)
	lines := conditionLines(cond)

	// The message names the file as the command gave it.
	if !cond.Host {
		cond.Name = strings.ToUpper(typed)
	}

	return sharedFileMessage("MESSAGE-F", "SEARCHFAIL", cond, lines)
}

// writeMessageObject writes the object module of r, the compilation of
// the source files found.
func (c *Context) writeMessageObject(r *message.Result, opts MessageOptions, files []rms.FileLocation) error {
	s := c.ContainerSession

	objLoc, err := outputLocation(s, opts.Object, files[0], "OBJ")
	if err != nil {
		return OutputFailure(err, opts.Object)
	}

	// Sources with no message make an object file with nothing in it,
	// as VMS's does (the probe's E38).
	var records [][]byte

	if r.OK() {
		// One source's module has .TITLE's name, or else the
		// source's. Several sources' module has the object file's
		// name, whatever their titles (the probe's C07 and C08).
		name := r.ModuleName()
		if len(files) > 1 {
			name = fileName(objLoc.Name)
		}

		module, err := r.Object(message.ObjectOptions{
			Module:    name,
			Language:  messageProcessor(),
			Created:   time.Now(),
			NoSymbols: opts.NoSymbols,
			NoText:    opts.NoText,
			Pointer:   strings.ToUpper(opts.FileName),
		})
		if err != nil {
			return vmserrors.Wrap(vmserrors.CLI_OBJWRITE, rms.ExplainOwn(err, true), objLoc.Name)
		}

		if records, err = obj.Encode(module); err != nil {
			return vmserrors.Wrap(vmserrors.CLI_OBJWRITE, rms.ExplainOwn(err, true), objLoc.Name)
		}
	}

	if _, err := s.CreateRecordFile(objLoc, rms.VariableRecords, records); err != nil {
		return OutputFailure(err, objLoc.Name)
	}

	return nil
}

// writeMessageListing writes the listing of r, a text file with a record
// for each line. first is the first source file, whose name the listing
// takes when the command gives none.
func (c *Context) writeMessageListing(r *message.Result, opts MessageOptions, first rms.FileLocation) error {
	s := c.ContainerSession

	lisLoc, err := outputLocation(s, opts.ListFile, first, "LIS")
	if err != nil {
		return OutputFailure(err, opts.ListFile)
	}

	lines := r.Listing(message.ListingOptions{
		Processor: messageProcessor(),
		Compiled:  time.Now(),
		Command:   opts.CommandLine,
	})

	records := make([][]byte, len(lines))
	for i, line := range lines {
		records[i] = []byte(line)
	}

	if _, err := s.CreateRecordFile(lisLoc, rms.TextRecords, records); err != nil {
		return OutputFailure(err, lisLoc.Name)
	}

	return nil
}
