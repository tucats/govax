package dclcmd

import (
	"errors"
	"strings"
	"time"

	"github.com/tucats/govax/internal/anldisk"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmserrors"
	"github.com/tucats/ods2/vmstime"
)

// ANALYZE/DISK_STRUCTURE (docs/planning/PHASE-163 - ANALYZE
// DISK_STRUCTURE.md): internal/anldisk checks the volume, rms hands it
// the volume's blocks as the process may read them, and this file sends
// the messages and the listing where the qualifiers say.
//
// VMS's rules, from Phase 88's VMS 7.1 run and the utilities manual: the
// messages go to SYS$OUTPUT, or /OUTPUT's file; the listing (/LIST) to
// SYS$OUTPUT, or its file, type .LIS; $STATUS is SS$_NORMAL whatever was
// found (Decision 9). Unconfirmed until the probe: /OUTPUT's file's
// default type (.LIS, as /LIST's), the listing's place after the
// messages when both go to SYS$OUTPUT, and its title's "on" naming the
// device when the listing has no file (the manual's example) and the
// file as the command gave it when it has one (VMS 7.1's DISK.LIS).

// AnalyzeDiskOptions is one ANALYZE/DISK_STRUCTURE command.
type AnalyzeDiskOptions struct {
	// Device is the device whose volume is checked, as the command gave
	// it (a logical name, perhaps).
	Device string

	// NoOutput is /NOOUTPUT (the messages without the start line);
	// HasOutput an /OUTPUT with a file,
	// OutputFile.
	NoOutput   bool
	HasOutput  bool
	OutputFile string

	// List is /LIST, and ListFile its file ("" for SYS$OUTPUT).
	List     bool
	ListFile string

	// Repair is /REPAIR, and Confirm /CONFIRM, which asks before each
	// repair (alone, it does nothing: VMS 7.1 took it on a scan).
	Repair  bool
	Confirm bool

	// Usage is /USAGE, and UsageFile its file ("" for USAGE.DAT in the
	// default directory, as the utilities manual says).
	Usage     bool
	UsageFile string

	// HomeBlocks, ReadCheck, and RecordAttributes are /HOMEBLOCKS,
	// /READ_CHECK, and /RECORD_ATTRIBUTES (anldisk's Options).
	HomeBlocks       bool
	ReadCheck        bool
	RecordAttributes bool
}

// usageDefault is the usage file's name when /USAGE gives none, and
// usageType its default type.
const (
	usageDefault = "USAGE"
	usageType    = "DAT"
)

// analyzeDiskPrefix is the facility and severity of a file the command
// can't open (/OUTPUT's or /LIST's): ANALDISK-F-OPENOUT (unconfirmed).
const analyzeDiskPrefix = "ANALDISK-F"

// AnalyzeDiskStructure runs one ANALYZE/DISK_STRUCTURE command.
func (c *Context) AnalyzeDiskStructure(opts AnalyzeDiskOptions) (err error) {
	physical, err := c.analyzedDevice(opts.Device)
	if err != nil {
		return err
	}

	outputFile := opts.HasOutput && !isTerminal(opts.OutputFile)
	listFile := opts.List && opts.ListFile != "" && !isTerminal(opts.ListFile)

	// The files are made sure of before the volume is read: one that
	// can't be made is OPENOUT, with nothing analyzed.
	for _, out := range []struct {
		wanted bool
		spec   string
		typ    string
	}{{outputFile, opts.OutputFile, "LIS"}, {listFile, opts.ListFile, "LIS"}, {opts.Usage, usageSpec(opts.UsageFile), usageType}} {
		if out.wanted && !nullDevice(out.spec) {
			if err := c.checkOutput(analyzeDiskPrefix, out.spec, out.typ); err != nil {
				return err
			}
		}
	}

	now := vmstime.FromTime(time.Now())
	creds := c.credentials()

	// VMS 7.1 began with the device and the time, but not with /LIST nor
	// with /NOOUTPUT, which kept the messages at the terminal (the Phase
	// 163 probe, V0C and V0D). A repair began so before it locked the
	// volume, so that a user who may not still saw the line, then LOCKVOL,
	// then the scan's own answer (V0F, TESTER); a scan, only once it had
	// opened the index file. A scan that found nothing wrote nothing at
	// all, not even the line (Phase 164's probe, R7A: a volume with a
	// quota file, whose scans give no OPENQUOTA), so the line waits for
	// the first message (begin).
	var messages strings.Builder

	pending := ""
	if !opts.List && !opts.NoOutput {
		pending = anldisk.Started(c.writtenOn(physical), now, opts.Repair)
	}

	// begin is the start line, the first time a message is about to be
	// written; "" after.
	begin := func() string {
		line := pending
		pending = ""

		return line
	}

	repair := opts.Repair
	if repair {
		if err := c.Mounts.MayRepair(creds, physical); err != nil {
			var fatal *anldisk.FatalError
			if !errors.As(err, &fatal) {
				return err
			}

			c.Printf("%s", begin())
			c.Printf("%s\n", fatal.Message())

			repair = false
		}
	}

	// /CONFIRM puts everything at the terminal (the utilities manual), each
	// finding as it is made, its question after it.
	engine := anldisk.Options{Now: now, Repair: repair, HomeBlocks: opts.HomeBlocks,
		ReadCheck: opts.ReadCheck, RecordAttributes: opts.RecordAttributes,
		OwnerText: func(owner uint32) string { return security.IdentifierText(owner, rightsNames{c}) }}
	streaming := repair && opts.Confirm
	listAtTerminal := opts.List && !listFile

	if streaming {
		outputFile = false

		engine.Confirm = c.repairAnswer
		engine.Emit = func(f anldisk.Finding) { c.Printf("%s%s\n", begin(), f.Message()) }

		if listAtTerminal {
			c.Printf("%s", anldisk.ListingTitle(listedOn(opts.ListFile), now))
		}
	}

	report, err := c.Mounts.AnalyzeDiskStructure(creds, physical, engine)
	if err != nil {
		if opts.Repair {
			c.Printf("%s", begin())
		}

		return analyzeDiskFailure(err)
	}

	if !streaming {
		for _, f := range report.Findings {
			messages.WriteString(begin())
			messages.WriteString(f.Message())
			messages.WriteString("\n")
		}
	}

	if repair {
		failed, err := c.Mounts.RepairDiskStructure(physical, report)

		for _, f := range failed {
			messages.WriteString(begin())
			messages.WriteString(f.Message())
			messages.WriteString("\n")
		}

		if err != nil {
			c.Printf("%s", messages.String())

			return err
		}
	}

	if listAtTerminal && !streaming {
		c.Printf("%s", anldisk.ListingTitle(listedOn(opts.ListFile), now))
	}

	switch {
	case outputFile:
		if err := c.writeAnalysis(opts.OutputFile, rms.FileLocation{}, "LIS", []byte(messages.String())); err != nil {
			return err
		}
	default:
		c.Printf("%s", messages.String())
	}

	switch {
	case listAtTerminal:
		c.Printf("%s", report.ListingRows())
	case listFile:
		listing := report.Listing(strings.ToUpper(strings.TrimSpace(opts.ListFile)), now)
		if err := c.writeAnalysis(opts.ListFile, rms.FileLocation{}, "LIS", []byte(listing)); err != nil {
			return err
		}
	}

	if opts.Usage {
		if err := c.writeUsage(usageSpec(opts.UsageFile), report.Usage(now)); err != nil {
			return err
		}
	}

	if c.SetStatus != nil {
		c.SetStatus(ssNormal)
	}

	return nil
}

// usageSpec is /USAGE's file: as given, or USAGE (type .DAT).
func usageSpec(spec string) string {
	if strings.TrimSpace(spec) == "" {
		return usageDefault
	}

	return spec
}

// writeUsage writes the usage file's records (anldisk's Usage) to the file
// spec names, type .DAT by default. On a volume it is what VMS 7.1 made
// (the Phase 163 probe, V0E): variable-length records, carriage return
// carriage control, rms's TextRecords. A host file holds the records as
// a volume file's blocks do, each with its length before it (rms's
// VariableRecords), as a record may hold any byte, a new line's included.
func (c *Context) writeUsage(spec string, records [][]byte) error {
	if nullDevice(spec) {
		return nil
	}

	s := c.ContainerSession

	out, err := outputLocation(s, spec, rms.FileLocation{}, usageType)
	if err != nil {
		return FileFailure(err, spec)
	}

	out = out.WithDefaultType(usageType)

	kind := rms.TextRecords
	if out.Host {
		kind = rms.VariableRecords
	}

	if _, err := s.CreateRecordFile(out, kind, records); err != nil {
		return objectFailureAs(vmserrors.CLI_ANALYZE, err, out.Name)
	}

	return nil
}

// listedOn is what /LIST's title at the terminal says it is "on": the
// file as typed (/LIST=SYS$OUTPUT), or nothing.
func listedOn(spec string) string {
	return strings.ToUpper(strings.TrimSpace(spec))
}

// repairAnswer asks /CONFIRM's question about finding f's repair at the
// terminal, as VMS 7.1 asked it (the Phase 163 probe, V3C and V4B):
//
//	Repair this error? (Y or N):
//	Repair this error (D to delete)? (D, Y or N):
//
// the second for a lost file, which D deletes. An answer is read by its
// first letter; any other is asked again, and Ctrl/Z, or no terminal to
// ask at (a batch job), is N (unconfirmed).
func (c *Context) repairAnswer(f anldisk.Finding) anldisk.Answer {
	prompt := "Repair this error? (Y or N): "
	if f.Repair.MayDelete {
		prompt = "Repair this error (D to delete)? (D, Y or N): "
	}

	for {
		if c.AskConfirm == nil {
			return anldisk.AnswerNo
		}

		text, ok := c.AskConfirm(prompt)
		if !ok {
			return anldisk.AnswerNo
		}

		switch strings.ToUpper(strings.TrimSpace(text) + " ")[0] {
		case 'Y':
			return anldisk.AnswerYes
		case 'N':
			return anldisk.AnswerNo
		case 'D':
			if f.Repair.MayDelete {
				return anldisk.AnswerDelete
			}
		}
	}
}

// analyzedDevice is the physical name of the device text names, whose
// mounted volume the command analyzes, or the fatal error VMS 7.1 gave
// for one it couldn't (the Phase 163 probe, V0A): a file specification or
// a device that isn't a disk is INVDEVICE, with the text as typed; a
// device the system hasn't is GETDVI, and one not mounted OPENINDEX, each
// over the system's reason.
func (c *Context) analyzedDevice(text string) (string, error) {
	typed := strings.ToUpper(strings.TrimSpace(text))
	invalid := analyzeDiskFailure(&anldisk.FatalError{Ident: "INVDEVICE", Args: []any{typed}})

	// Anything after the device's colon makes a file specification.
	if _, rest, _ := strings.Cut(typed, ":"); rest != "" {
		return "", invalid
	}

	physical, err := c.mountDevice(text)
	if err != nil {
		return "", invalid
	}

	if _, mounted := c.Mounts.Lookup(physical); mounted {
		return physical, nil
	}

	if !c.deviceExists(physical) {
		return "", analyzeDiskFailure(&anldisk.FatalError{Ident: "GETDVI", Args: []any{1}, Status: vmserrors.SS_NOSUCHDEV})
	}

	if c.Devices != nil {
		if d, found := c.Devices.Find(physical); found && d.DevClass != iodev.DeviceClassDisk {
			return "", invalid
		}
	}

	return "", analyzeDiskFailure(&anldisk.FatalError{Ident: "OPENINDEX", Args: []any{1}, Status: vmserrors.SS_DEVNOTMOUNT})
}

// isTerminal says a file specification is SYS$OUTPUT, the terminal.
func isTerminal(spec string) bool {
	return strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(spec), ":"), "SYS$OUTPUT")
}

// analyzeDiskFailure is the command's error for a volume it couldn't
// analyze: the engine's fatal message, its condition the command's
// status with STS$M_INHIB_MSG set, as VMS 7.1 left it (the message has
// been shown), or the error as it came.
func analyzeDiskFailure(err error) error {
	var fatal *anldisk.FatalError
	if !errors.As(err, &fatal) {
		return err
	}

	code := anldisk.Finding{Ident: fatal.Ident}.Code()

	return vmserrors.ConditionError{Status: code | stsInhibitMsg, Text: strings.TrimPrefix(fatal.Message(), "%")}
}
