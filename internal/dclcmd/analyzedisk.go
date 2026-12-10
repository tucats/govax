package dclcmd

import (
	"errors"
	"strings"
	"time"

	"github.com/tucats/govax/internal/anldisk"
	"github.com/tucats/govax/internal/rms"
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

	// NoOutput is /NOOUTPUT; HasOutput an /OUTPUT with a file,
	// OutputFile.
	NoOutput   bool
	HasOutput  bool
	OutputFile string

	// List is /LIST, and ListFile its file ("" for SYS$OUTPUT).
	List     bool
	ListFile string
}

// analyzeDiskPrefix is the facility and severity of a file the command
// can't open (/OUTPUT's or /LIST's): ANALDISK-F-OPENOUT (unconfirmed).
const analyzeDiskPrefix = "ANALDISK-F"

// AnalyzeDiskStructure runs one ANALYZE/DISK_STRUCTURE command.
func (c *Context) AnalyzeDiskStructure(opts AnalyzeDiskOptions) (err error) {
	physical, err := c.mountDevice(opts.Device)
	if err != nil {
		return err
	}

	if _, mounted := c.Mounts.Lookup(physical); !mounted {
		return c.notMounted(physical)
	}

	outputFile := opts.HasOutput && !isTerminal(opts.OutputFile)
	listFile := opts.List && opts.ListFile != "" && !isTerminal(opts.ListFile)

	// The files are made sure of before the volume is read: one that
	// can't be made is OPENOUT, with nothing analyzed.
	for _, out := range []struct {
		wanted bool
		spec   string
	}{{outputFile, opts.OutputFile}, {listFile, opts.ListFile}} {
		if out.wanted && !nullDevice(out.spec) {
			if err := c.checkOutput(analyzeDiskPrefix, out.spec, "LIS"); err != nil {
				return err
			}
		}
	}

	now := vmstime.FromTime(time.Now())

	report, err := c.Mounts.AnalyzeDiskStructure(c.credentials(), physical, now)
	if err != nil {
		return analyzeDiskFailure(err)
	}

	// VMS 7.1 began with the device and the time, but not with /LIST
	// (unconfirmed: see anldisk.Started).
	var messages strings.Builder
	if !opts.List {
		messages.WriteString(anldisk.Started(c.writtenOn(physical), now))
	}

	for _, f := range report.Findings {
		messages.WriteString(f.Message())
		messages.WriteString("\n")
	}

	switch {
	case opts.NoOutput:
	case outputFile:
		if err := c.writeAnalysis(opts.OutputFile, rms.FileLocation{}, "LIS", []byte(messages.String())); err != nil {
			return err
		}
	default:
		c.Printf("%s", messages.String())
	}

	if opts.List {
		on := physical + ":"
		if listFile {
			on = strings.ToUpper(strings.TrimSpace(opts.ListFile))
		}

		listing := report.Listing(on, now)

		if listFile {
			if err := c.writeAnalysis(opts.ListFile, rms.FileLocation{}, "LIS", []byte(listing)); err != nil {
				return err
			}
		} else {
			c.Printf("%s", listing)
		}
	}

	if c.SetStatus != nil {
		c.SetStatus(ssNormal)
	}

	return nil
}

// isTerminal says a file specification is SYS$OUTPUT, the terminal.
func isTerminal(spec string) bool {
	return strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(spec), ":"), "SYS$OUTPUT")
}

// analyzeDiskFailure is the command's error for a volume it couldn't
// analyze: the engine's fatal message, its condition the command's
// status, or the error as it came.
func analyzeDiskFailure(err error) error {
	var fatal *anldisk.FatalError
	if !errors.As(err, &fatal) {
		return err
	}

	code := anldisk.Finding{Ident: fatal.Ident}.Code()

	return vmserrors.ConditionError{Status: code, Text: strings.TrimPrefix(fatal.Message(), "%")}
}
