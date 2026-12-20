package dclcmd

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// SET COMMAND's reading of command definition files, the Command
// Definition Utility's part (docs/planning/PHASE-142 - DCL API
// support.md, subtask 9; the CDU manual, "CDU Usage Summary" and its
// qualifiers). The process's command table they change is DCL's
// (internal/dclshell's setcommand.go); this reads, lists, and checks the
// files, and writes CDU's messages as VMS 7.1's SET COMMAND wrote them
// (Part B's B.7).

// CommandDefinitionOptions are what SET COMMAND reads its files with.
type CommandDefinitionOptions struct {
	// Files are the command definition files, a list, each element
	// taking the defaults the one before it gives, .CLD the default type,
	// wildcards allowed.
	Files []string

	// Host marks the files as host files.
	Host bool

	// Listing writes a listing (/LISTING), to ListingFile, or with none to
	// the first file's name with the type .LIS in the default directory.
	Listing     bool
	ListingFile string

	// CommandLine is the SET COMMAND command, as DCL keeps it ($LINE), which
	// the listing ends with (VMS 7.1: "$ SET COMMAND/LISTING=... ...", the
	// probe's C01).
	CommandLine string

	// Object makes an object module of the first file (/OBJECT;
	// dcl.CLDOptions.Object), written to ObjectFile, or with none to the
	// file's name with the type .OBJ (setcommandobj.go). The CDU manual
	// says /OBJECT takes one file; VMS 7.1 took two without a message
	// (the probe's C09), and govax reads the first alone (unconfirmed:
	// what VMS made of the second).
	Object     bool
	ObjectFile string
}

// CommandDefinitions are the files SET COMMAND read: the tables of those
// CDU took, in order, and the status the command ends with,
// vmsdef.CDUSuccess or the worst of the messages it wrote (without
// STS$M_INHIB_MSG, which the caller adds: the messages are written).
type CommandDefinitions struct {
	Tables []*dcl.CLDTable
	Status uint32
}

// cduName is how the listing's heading names the utility, where VMS
// 7.1's said "OpenVMS Command Definition Utility V05-13".
func cduName() string {
	return buildver.Tool("Command Definition Utility", BuildVersion)
}

// ReadCommandDefinitions reads, lists, and checks each of opts.Files, as
// SET COMMAND does. A file CDU refuses has its messages written and is
// left out, whole (VMS 7.1: E08, E10, E11), and the files after it are
// not read (round 2's R30: QW1, after a refused file, wasn't added); a
// file that can't be opened is %CDU-E-OPENIN with RMS's reason (C10), and
// the reading goes on (R31: QW2, after a missing file, was).
func (c *Context) ReadCommandDefinitions(opts CommandDefinitionOptions) (CommandDefinitions, error) {
	result := CommandDefinitions{Status: vmsdef.CDUSuccess}
	s := c.ContainerSession

	var listing []string

	specs := opts.Files
	if !opts.Host && len(specs) > 1 {
		specs = s.ListElements(specs)
	}

	var (
		first       rms.FileLocation
		firstText   string
		object      *dcl.CLDTable
		refusedFile bool
	)

	if opts.Object && len(specs) > 1 {
		specs = specs[:1]
	}

	for _, spec := range specs {
		files, err := c.commandDefinitionFiles(spec, opts.Host)

		var missing *rms.DCLFileError
		if errors.As(err, &missing) {
			result = c.cduOpenInCondition(result, rms.FileCondition{Name: missing.Name, Status: missing.Status, STV: missing.STV})

			continue
		}

		if err != nil {
			return result, err
		}

		if len(files) == 0 {
			result = c.cduOpenIn(result, spec)

			continue
		}

		for _, loc := range files {
			lines, found, err := s.ReadRecordFile(loc, rms.TextRecords)
			if err != nil {
				// A host file CDU couldn't read: OPENIN, the path in
				// quotes (D.3), over the host error's condition.
				if loc.Host {
					result = c.cduOpenInCondition(result, c.hostFileCondition(err, loc.Name, false))

					continue
				}

				if there, _ := s.Search(loc.Name); len(there) == 0 {
					result = c.cduOpenIn(result, loc.Name)

					continue
				}

				return result, FileFailure(err, loc.Name)
			}

			text := make([]string, len(lines))
			for i, l := range lines {
				text[i] = string(l)
			}

			if first.Name == "" {
				first, firstText = found, strings.Join(text, "\n")
			}

			table, err := dcl.ParseCLD(strings.Join(text, "\n"), dcl.CLDOptions{Object: opts.Object})

			var messages []string

			var refused *dcl.CLDError
			if errors.As(err, &refused) {
				for _, m := range refused.Messages {
					messages = append(messages, m.Lines()...)
				}

				result.Status = worseCDUStatus(result.Status, refused.Status())
				refusedFile = true
			} else if err != nil {
				return result, err
			}

			for _, m := range messages {
				c.Printf("%s\n", m)
			}

			if table != nil {
				result.Tables = append(result.Tables, table)

				if opts.Object && object == nil && found == first {
					object = table
				}
			}

			if opts.Listing {
				revised, _ := s.RevisionDate(found)
				listing = append(listing, cduListing(sourceSpec(found), revised, text, messages)...)
			}

			if opts.Object || refusedFile {
				break
			}
		}

		if refusedFile {
			break
		}
	}

	if opts.Listing && first.Name != "" {
		if opts.CommandLine != "" {
			listing = append(listing, "$ "+opts.CommandLine)
		}

		if err := c.writeCDUListing(opts.ListingFile, first, listing); err != nil {
			return result, err
		}
	}

	if object != nil {
		if err := c.writeCommandTableObject(object, dcl.NormalizeCLD(firstText), opts.ObjectFile, first); err != nil {
			return result, err
		}
	}

	return result, nil
}

// commandDefinitionFiles are the files spec names, .CLD its default type:
// with a wildcard, each it finds (none when it finds none); else the one
// it names, there or not.
func (c *Context) commandDefinitionFiles(spec string, host bool) ([]rms.FileLocation, error) {
	s := c.ContainerSession

	loc, err := s.Locate(spec, host)
	if err != nil {
		// A device with no volume is CDU's OPENIN (cduOpenIn).
		if missing := s.MissingDevice(err, spec, ".CLD"); missing != nil {
			return nil, missing
		}

		return nil, FileFailure(err, spec)
	}

	loc = loc.WithDefaultType("CLD")

	if loc.Host || !strings.ContainsAny(loc.Name, "*%") {
		return []rms.FileLocation{loc}, nil
	}

	names, err := s.Search(loc.Name)
	if err != nil {
		return nil, FileFailure(err, loc.Name)
	}

	files := make([]rms.FileLocation, len(names))
	for i, n := range names {
		files[i] = rms.FileLocation{Name: n}
	}

	return files, nil
}

// cduOpenIn writes CDU's OPENIN for spec, a file it didn't find, over
// RMS's reason (VMS 7.1: "%CDU-E-OPENIN, error opening
// DUA1:[CLI142]NOSUCHFILE.CLD; as input" and "-RMS-E-FNF, file not
// found", C10), and makes it the command's status.
func (c *Context) cduOpenIn(result CommandDefinitions, spec string) CommandDefinitions {
	return c.cduOpenInCondition(result, c.ContainerSession.Condition(&rms.NotFoundError{Spec: spec}, spec, "", false))
}

// cduOpenInCondition is cduOpenIn with the condition f already read: a
// device that doesn't exist, as VMS 7.1's said it (testdata/msg157,
// F21), "%CDU-E-OPENIN, error opening NOSUCHDEV:[MSG157]NOSUCH.CLD; as
// input" over RMS$_DEV.
func (c *Context) cduOpenInCondition(result CommandDefinitions, f rms.FileCondition) CommandDefinitions {
	c.Printf("%%CDU-E-OPENIN, error opening %s as input\n%s\n", f.Name, conditionLines(f))

	result.Status = worseCDUStatus(result.Status, vmsdef.CDUOpenIn)

	return result
}

// worseCDUStatus is the worse of two statuses by severity (F, E, W, then
// the successes), the first when they are as bad.
func worseCDUStatus(a, b uint32) uint32 {
	rank := func(s uint32) int { return [8]int{2, 0, 3, 1, 4, 0, 0, 0}[s&7] }

	if rank(b) > rank(a) {
		return b
	}

	return a
}

// cduListing is one file's part of a listing, as VMS 7.1's SET
// COMMAND/LISTING wrote it (the probe's C01): a new page; a heading of two
// lines, seven tabs in, the time and the utility's name and page, then
// the file's revision time and name with its number; two blank lines; the
// file's lines, each after its number in eight columns; the messages
// about it; and two blank lines. The heading's first time is the
// listing's, the second the file's revision (round 2's R27); a new page,
// its heading again with the next page's number, starts every
// cduPageLines lines (R26).
func cduListing(name string, revised time.Time, lines, messages []string) []string {
	now := time.Now()

	heading := func(page int) []string {
		return []string{
			"\f",
			fmt.Sprintf("\t\t\t\t\t\t\t%s     %-41s     Page %d", cduTime(now), cduName(), page),
			fmt.Sprintf("\t\t\t\t\t\t\t%s     %-46s", cduTime(revised), name+" (1)"),
			"",
			"",
		}
	}

	out := heading(1)

	for i, l := range lines {
		if i > 0 && i%cduPageLines == 0 {
			out = append(out, heading(i/cduPageLines+1)...)
		}

		out = append(out, fmt.Sprintf("%8d  %s", i+1, l))
	}

	out = append(out, messages...)

	return append(out, "", "")
}

// cduPageLines are the source lines on a listing's page (VMS 7.1's
// listing of 150 lines had 56 on its first two pages: round 2's R26).
const cduPageLines = 56

// cduTime is t as the listing's heading writes it: " 3-DEC-2026
// 18:21", the day in two columns.
func cduTime(t time.Time) string {
	return fmt.Sprintf("%2d-%s-%04d %02d:%02d", t.Day(), strings.ToUpper(t.Month().String()[:3]), t.Year(), t.Hour(), t.Minute())
}

// writeCDUListing writes the listing's lines to name, or with none to
// first's name with the type .LIS.
func (c *Context) writeCDUListing(name string, first rms.FileLocation, lines []string) error {
	s := c.ContainerSession

	loc, err := outputLocation(s, name, first, "LIS")
	if err != nil {
		return FileFailure(err, name)
	}

	records := make([][]byte, len(lines))
	for i, l := range lines {
		records[i] = []byte(l)
	}

	if _, err := s.CreateRecordFile(loc, rms.TextRecords, records); err != nil {
		return FileFailure(err, loc.Name)
	}

	return nil
}
