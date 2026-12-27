package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/tucats/gopackages/app-cli/cli"
	"github.com/tucats/govax/internal/anldisk"
	"github.com/tucats/govax/internal/obj"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/ods2/vmstime"
)

// analyzeFlags are the analyze subcommand's options, which become the
// ANALYZE/OBJECT command's qualifiers (docs/planning/PHASE-38 - ANALYZE OBJ.md),
// or with --image ANALYZE/IMAGE's (docs/planning/PHASE-40 - ANALYZE IMAGE.md).
type analyzeFlags struct {
	output     bool     // --output, or --output-file
	outputFile string   // --output-file
	records    []string // --mhd, --gsd, ...: the record types to show
	include    []string // --include: library modules
	image      bool     // --image: ANALYZE/IMAGE
	header     bool     // --header: the image header only
	fixups     bool     // --fixup-section: the image's fixup section too

	diskStructure bool // --disk-structure: ANALYZE/DISK_STRUCTURE of a container
	list          bool // --list: with it, the index file's listing too
	repair        bool // --repair: with it, the volume repaired

	// --usage FILE, --homeblocks, --read-check, --record-attributes: with
	// it, /USAGE's file (on the host), /HOMEBLOCKS, /READ_CHECK, and
	// /RECORD_ATTRIBUTES.
	usage            string
	homeBlocks       bool
	readCheck        bool
	recordAttributes bool
}

// analyze holds the analyze subcommand's options.
var analyze analyzeFlags

// analyzeRecordTypes are the record-type options, each ANALYZE/OBJECT's
// qualifier of the same name.
var analyzeRecordTypes = []struct{ name, description string }{
	{"mhd", "Show the header records"},
	{"gsd", "Show the global symbol directory records"},
	{"tir", "Show the text information and relocation records"},
	{"tbt", "Show the traceback records"},
	{"dbg", "Show the debugger records"},
	{"lnk", "Show the link option records"},
	{"eom", "Show the end of module records"},
}

// analyzeGrammar is the analyze subcommand's own options.
var analyzeGrammar = func() []cli.Option {
	opts := []cli.Option{
		{
			LongName:    "image",
			Description: "Analyze image files (ANALYZE/IMAGE) rather than object files",
			OptionType:  cli.BooleanType,
			Action: func(c *cli.Context) error {
				analyze.image = true

				return nil
			},
		},
		{
			LongName:    "disk-structure",
			Description: "Check the ODS-2 volume in a container file, mounted nowhere (ANALYZE/DISK_STRUCTURE)",
			OptionType:  cli.BooleanType,
			Action: func(c *cli.Context) error {
				analyze.diskStructure = true

				return nil
			},
		},
		{
			LongName:    "list",
			Description: "With --disk-structure, list the index file's headers after the messages",
			OptionType:  cli.BooleanType,
			Action: func(c *cli.Context) error {
				analyze.list = true

				return nil
			},
		},
		{
			LongName:    "repair",
			Description: "With --disk-structure, repair what it finds, as /REPAIR does",
			OptionType:  cli.BooleanType,
			Action: func(c *cli.Context) error {
				analyze.repair = true

				return nil
			},
		},
		{
			LongName:    "usage",
			Description: "With --disk-structure, write the disk usage file (/USAGE) to this host file",
			OptionType:  cli.StringType,
			Action: func(c *cli.Context) error {
				analyze.usage, _ = c.String("usage")

				return nil
			},
		},
		{
			LongName:    "homeblocks",
			Description: "With --disk-structure, scan for old home blocks; with --repair, erase them (/HOMEBLOCKS)",
			OptionType:  cli.BooleanType,
			Action: func(c *cli.Context) error {
				analyze.homeBlocks = true

				return nil
			},
		},
		{
			LongName:    "read-check",
			Description: "With --disk-structure, read every file's blocks twice (/READ_CHECK)",
			OptionType:  cli.BooleanType,
			Action: func(c *cli.Context) error {
				analyze.readCheck = true

				return nil
			},
		},
		{
			LongName:    "record-attributes",
			Description: "With --disk-structure and --repair, clear inconsistent record attributes (/RECORD_ATTRIBUTES)",
			OptionType:  cli.BooleanType,
			Action: func(c *cli.Context) error {
				analyze.recordAttributes = true

				return nil
			},
		},
		{
			LongName:    "header",
			Description: "With --image, show only the image header",
			OptionType:  cli.BooleanType,
			Action: func(c *cli.Context) error {
				analyze.header = true

				return nil
			},
		},
		{
			LongName:    "fixup-section",
			Description: "With --image, show the fixup section with the header",
			OptionType:  cli.BooleanType,
			Action: func(c *cli.Context) error {
				analyze.fixups = true

				return nil
			},
		},
		{
			LongName:    "output",
			Description: "Write the report to NAME.ANL (NAME.ANI with --image) beside the first file",
			OptionType:  cli.BooleanType,
			Action: func(c *cli.Context) error {
				analyze.output = true

				return nil
			},
		},
		{
			LongName:    "output-file",
			Description: "Write the report to this file",
			OptionType:  cli.StringType,
			Action: func(c *cli.Context) error {
				analyze.output = true
				analyze.outputFile, _ = c.String("output-file")

				return nil
			},
		},
		{
			LongName:    "include",
			Description: "Analyze these modules of an object library (comma-separated; * and % wildcards)",
			OptionType:  cli.StringType,
			Action: func(c *cli.Context) error {
				text, _ := c.String("include")
				analyze.include = append(analyze.include, strings.Split(text, ",")...)

				return nil
			},
		},
	}

	for _, r := range analyzeRecordTypes {
		name := r.name
		opts = append(opts, cli.Option{
			LongName:    name,
			Description: r.description,
			OptionType:  cli.BooleanType,
			Action: func(c *cli.Context) error {
				analyze.records = append(analyze.records, name)

				return nil
			},
		})
	}

	return opts
}()

// analyzeCmd runs the analyze subcommand: ANALYZE/OBJECT of the files,
// or with --image ANALYZE/IMAGE.
func analyzeCmd(c *cli.Context) error {
	nameHostProcess("analyze")

	params := c.FindGlobal().Parameters

	if analyze.diskStructure {
		return analyzeDiskStructure(params, analyze, os.Stdout)
	}

	if analyze.list || analyze.repair || analyze.usage != "" || analyze.homeBlocks || analyze.readCheck || analyze.recordAttributes {
		return fmt.Errorf("analyze: --list, --repair, --usage, --homeblocks, --read-check, and --record-attributes need --disk-structure")
	}

	if len(params) == 0 {
		if analyze.image {
			return fmt.Errorf("analyze: expected an image file")
		}

		return fmt.Errorf("analyze: expected an object file")
	}

	command, err := analyzeCommand(params, analyze)
	if err != nil {
		return err
	}

	paths = loadConfigPaths(paths)

	return run(paths, instructionLimit, timeLimit, os.Stdout, nil, []string{command})
}

// analyzeCommand is the console ANALYZE/OBJECT or ANALYZE/IMAGE command
// for the analyze subcommand's files and options. File and module names
// are quoted, so DCL keeps their case. An option of the other kind of
// analysis is an error.
func analyzeCommand(files []string, f analyzeFlags) (string, error) {
	if f.image && (len(f.records) > 0 || len(f.include) > 0) {
		return "", fmt.Errorf("analyze: --include and the record-type options are for object files, not --image")
	}

	if !f.image && (f.header || f.fixups) {
		return "", fmt.Errorf("analyze: --header and --fixup-section need --image")
	}

	command := "ANALYZE/OBJECT"
	if f.image {
		command = "ANALYZE/IMAGE"
	}

	if f.header {
		command += "/HEADER"
	}

	if f.fixups {
		command += "/FIXUP_SECTION"
	}

	for _, r := range f.records {
		command += "/" + strings.ToUpper(r)
	}

	switch {
	case f.outputFile != "":
		command += "/OUTPUT=" + dclQuote(f.outputFile)
	case f.output:
		command += "/OUTPUT"
	}

	if len(f.include) > 0 {
		quoted := make([]string, len(f.include))
		for i, n := range f.include {
			quoted[i] = dclQuote(n)
		}

		command += "/INCLUDE=(" + strings.Join(quoted, ",") + ")"
	}

	quoted := make([]string, len(files))
	for i, name := range files {
		quoted[i] = dclQuote(name)
	}

	return command + " " + strings.Join(quoted, ","), nil
}

// analyzeDiskStructure is ANALYZE/DISK_STRUCTURE of each container file
// named, mounted nowhere (docs/planning/PHASE-163 - ANALYZE
// DISK_STRUCTURE.md, Decision 5): the engine reads the container's
// blocks directly, with no machine and no system volume, so a volume
// can be checked before govax mounts it, after a crash, the system
// volume too. The messages, and with --list the listing, are written to
// w, as the console command writes them. With --repair, the container is
// opened for write and repaired as /REPAIR repairs a mounted volume.
func analyzeDiskStructure(containers []string, f analyzeFlags, w io.Writer) error {
	if len(containers) == 0 {
		return fmt.Errorf("analyze: expected a container file")
	}

	if f.image || f.header || f.fixups || f.output || len(f.records) > 0 || len(f.include) > 0 {
		return fmt.Errorf("analyze: --disk-structure takes no other analysis's options")
	}

	if f.usage != "" && len(containers) > 1 {
		return fmt.Errorf("analyze: --usage takes one container")
	}

	now := vmstime.FromTime(time.Now())
	opts := anldisk.Options{Now: now, HomeBlocks: f.homeBlocks, ReadCheck: f.readCheck, RecordAttributes: f.recordAttributes}

	for _, path := range containers {
		var (
			report *anldisk.Report
			failed []anldisk.Finding
			err    error
		)

		if f.repair {
			report, failed, err = rms.RepairContainer(path, opts)
		} else {
			report, err = rms.AnalyzeContainer(path, opts)
		}

		var fatal *anldisk.FatalError

		switch {
		case errors.As(err, &fatal):
			return fmt.Errorf("analyze: %s:\n%s", path, fatal.Message())
		case err != nil:
			return fmt.Errorf("analyze: %w", lockedError(err, path))
		}

		for _, finding := range append(report.Findings, failed...) {
			fmt.Fprintln(w, finding.Message())
		}

		if f.list {
			fmt.Fprint(w, report.Listing(filepath.Base(path), now))
		}

		if f.usage != "" {
			if err := writeUsageFile(f.usage, report.Usage(now)); err != nil {
				return err
			}
		}
	}

	return nil
}

// writeUsageFile writes /USAGE's records to a host file as a volume file's
// variable-length records lie in its blocks (each after its length, padded
// to an even length; obj.WriteRecords), the layout govax's RMS reads a
// host file of binary records in, since a record may hold any byte.
func writeUsageFile(path string, records [][]byte) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("analyze: %w", err)
	}

	if err := obj.WriteRecords(file, records); err != nil {
		_ = file.Close()

		return fmt.Errorf("analyze: %s: %w", path, err)
	}

	return file.Close()
}
