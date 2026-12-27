package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/tucats/gopackages/app-cli/cli"
	"github.com/tucats/govax/internal/hostlock"
	"github.com/tucats/govax/internal/tapeimage"
)

// govax tape: tape images on the host (docs/planning/PHASE-197 - tapes plan
// and containers.md, subtask 8). A tape image is a .tap file in simh's
// format (docs/planning/TAPE-FORMAT.md), the reel a govax tape drive, or
// simh's, holds. These commands work on the file itself, with no VAX
// running and nothing mounted:
//
//	govax tape list  FILE...   what is on each tape, object by object
//	govax tape check FILE...   whether each tape is well-formed
//	govax tape create FILE...  make blank tapes
//	govax tape trim  FILE...   drop the stale bytes after a tape's data
//
// Those four are the host's view of a tape, as simh's "ATTACH -V -L" is
// simh's: records and tape marks, read through internal/tapeimage alone.
// Four more see the labels and files VMS writes in them (Phase 203,
// tapehost.go, through internal/tapehost and so rms's own tape code):
//
//	govax tape files FILE...                 a labeled tape's files
//	govax tape extract FILE [DIR]            its files copied to DIR
//	govax tape build FILE LABEL [HOST...]    a labeled tape made of host files
//	govax tape add FILE HOST...              host files added at its end
//
// # A note for a reader new to Go
//
// gopackages' cli builds the command line from a grammar: a list of
// cli.Option values, one per word or option. An option of type
// cli.Subcommand names a word that hands the rest of the line to its own
// grammar (its Value), so "tape" leads to tapeGrammar and "list" within
// it to tapeListGrammar. Its Action is the function run when the line is
// parsed; the words left over (the file names) are the parameters, which
// every level reads from the top context, c.FindGlobal().

// tapeOptions are the tape subcommands' options.
type tapeOptions struct {
	all     bool   // list --all: every object, no runs collapsed
	replace bool   // create and build --replace: replace a file that exists
	full    bool   // files --full: DIRECTORY/FULL's listing
	binary  bool   // build and add --binary: host files as 512-byte records
	pattern string // extract --select: the tape's files to copy
}

// tapeOpts holds the options the command line gave.
var tapeOpts tapeOptions

// tapeGrammar is the tape subcommand's own subcommands.
var tapeGrammar = []cli.Option{
	{
		LongName:             "list",
		Description:          "List what is on tape images: records, tape marks, and where the data ends",
		OptionType:           cli.Subcommand,
		Action:               tapeListCmd,
		ParametersExpected:   -99,
		ParameterDescription: "file...",
		Value: []cli.Option{
			{
				LongName:    "all",
				Description: "List every object, not runs of records of the same size",
				OptionType:  cli.BooleanType,
				Action: func(c *cli.Context) error {
					tapeOpts.all = true

					return nil
				},
			},
		},
	},
	{
		LongName:             "check",
		Description:          "Check that tape images are well-formed (exit status 1 if one isn't)",
		OptionType:           cli.Subcommand,
		Action:               tapeCheckCmd,
		ParametersExpected:   -99,
		ParameterDescription: "file...",
	},
	{
		LongName:             "create",
		Description:          "Create blank tape images",
		OptionType:           cli.Subcommand,
		Action:               tapeCreateCmd,
		ParametersExpected:   -99,
		ParameterDescription: "file...",
		Value: []cli.Option{
			{
				LongName:    "replace",
				Description: "Replace a file that exists with a blank tape",
				OptionType:  cli.BooleanType,
				Action: func(c *cli.Context) error {
					tapeOpts.replace = true

					return nil
				},
			},
		},
	},
	{
		LongName:             "files",
		Description:          "List the files on labeled tapes, as DIRECTORY lists them",
		OptionType:           cli.Subcommand,
		Action:               tapeFilesCmd,
		ParametersExpected:   -99,
		ParameterDescription: "file...",
		Value: []cli.Option{
			{
				LongName:    "full",
				Description: "List each file's attributes, as DIRECTORY/FULL does",
				OptionType:  cli.BooleanType,
				Action: func(c *cli.Context) error {
					tapeOpts.full = true

					return nil
				},
			},
		},
	},
	{
		LongName:             "extract",
		Description:          "Copy the files on a labeled tape to a host directory (the current one by default)",
		OptionType:           cli.Subcommand,
		Action:               tapeExtractCmd,
		ParametersExpected:   -2,
		ParameterDescription: "file [directory]",
		Value: []cli.Option{
			{
				LongName:             "select",
				Description:          "Copy only the files that match a name, such as *.TXT",
				ParameterDescription: "name",
				OptionType:           cli.StringType,
				Action: func(c *cli.Context) error {
					tapeOpts.pattern, _ = c.String("select")

					return nil
				},
			},
		},
	},
	{
		LongName:             "build",
		Description:          "Create a labeled tape and copy host files to it",
		OptionType:           cli.Subcommand,
		Action:               tapeBuildCmd,
		ParametersExpected:   -99,
		ParameterDescription: "file label [host-file...]",
		Value: []cli.Option{
			tapeBinaryOption,
			{
				LongName:    "replace",
				Description: "Replace a file that exists with the new tape",
				OptionType:  cli.BooleanType,
				Action: func(c *cli.Context) error {
					tapeOpts.replace = true

					return nil
				},
			},
		},
	},
	{
		LongName:             "add",
		Description:          "Copy host files to the end of a labeled tape",
		OptionType:           cli.Subcommand,
		Action:               tapeAddCmd,
		ParametersExpected:   -99,
		ParameterDescription: "file host-file...",
		Value:                []cli.Option{tapeBinaryOption},
	},
	{
		LongName:             "trim",
		Description:          "Remove the stale bytes after the end of a tape image's data",
		OptionType:           cli.Subcommand,
		Action:               tapeTrimCmd,
		ParametersExpected:   -99,
		ParameterDescription: "file...",
	},
}

// tapeBinaryOption is build's and add's --binary.
var tapeBinaryOption = cli.Option{
	LongName:    "binary",
	Description: "Copy host files as 512-byte fixed-length records, not lines of text",
	OptionType:  cli.BooleanType,
	Action: func(c *cli.Context) error {
		tapeOpts.binary = true

		return nil
	},
}

// The subcommands' actions: each runs its command on the line's files,
// writing to standard output.

func tapeListCmd(c *cli.Context) error {
	nameHostProcess("tape")

	return tapeList(c.FindGlobal().Parameters, tapeOpts.all, os.Stdout)
}

func tapeCheckCmd(c *cli.Context) error {
	nameHostProcess("tape")

	return tapeCheck(c.FindGlobal().Parameters, os.Stdout)
}

func tapeCreateCmd(c *cli.Context) error {
	nameHostProcess("tape")

	return tapeCreate(c.FindGlobal().Parameters, tapeOpts.replace, os.Stdout)
}

func tapeFilesCmd(c *cli.Context) error {
	nameHostProcess("tape")

	return tapeFiles(c.FindGlobal().Parameters, tapeOpts.full, os.Stdout)
}

func tapeExtractCmd(c *cli.Context) error {
	nameHostProcess("tape")

	return tapeExtract(c.FindGlobal().Parameters, tapeOpts.pattern, os.Stdout)
}

func tapeBuildCmd(c *cli.Context) error {
	nameHostProcess("tape")

	return tapeBuild(c.FindGlobal().Parameters, tapeOpts.binary, tapeOpts.replace, os.Stdout)
}

func tapeAddCmd(c *cli.Context) error {
	nameHostProcess("tape")

	return tapeAdd(c.FindGlobal().Parameters, tapeOpts.binary, os.Stdout)
}

func tapeTrimCmd(c *cli.Context) error {
	nameHostProcess("tape")

	return tapeTrim(c.FindGlobal().Parameters, os.Stdout)
}

// errTapeProblems is check's error when a tape isn't well-formed, which
// makes govax's exit status 1; the problems were already written.
var errTapeProblems = errors.New("tape: a tape image isn't well-formed")

// tapeFile is one tape image read from the host: its objects as a Walk
// gave them, their summary, and the file's size.
type tapeFile struct {
	path    string
	objects []tapeimage.Object
	sum     tapeimage.Summary
	size    int64
}

// readTape walks the tape image at path. A file that can't be opened or
// read is an error naming it.
//
// It is locked while it is read, so that no govax session writes it.
func readTape(path string) (tapeFile, error) {
	lock, err := hostlock.TryLockShared(path)
	if errors.Is(err, hostlock.ErrLocked) {
		return tapeFile{}, fmt.Errorf("tape: %w", lockedError(err, path))
	}

	// Any other failure to open it is reported below.
	defer func() { _ = lock.Close() }()

	return walkTape(path)
}

// walkTape is readTape with the file's lock its caller's to take.
func walkTape(path string) (tapeFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return tapeFile{}, fmt.Errorf("tape: %w", err)
	}

	// defer runs f.Close when walkTape returns, however it returns.
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return tapeFile{}, fmt.Errorf("tape: %w", err)
	}

	t := tapeFile{path: path, size: info.Size()}

	// os.File has ReadAt and WriteAt, so it is a tapeimage.Medium. The
	// function literal is Walk's callback, called with each object.
	t.sum, err = tapeimage.Walk(f, func(o tapeimage.Object) bool {
		t.objects = append(t.objects, o)

		return true
	})
	if err != nil {
		return tapeFile{}, fmt.Errorf("tape: %s: %w", path, err)
	}

	return t, nil
}

// stale is the bytes after the end of the tape's data that no read
// reaches: an end-of-medium marker and what follows it, or what follows
// an invalid object.
func (t tapeFile) stale() int64 { return t.size - t.sum.End }

// endText says why the tape's data ends where it does.
func (t tapeFile) endText() string {
	switch {
	case t.sum.Stop == tapeimage.StatusInvalid:
		return "an object that isn't well-formed"
	case t.sum.Marker:
		return "an end-of-medium marker"
	default:
		return "the end of the file"
	}
}

// tapeList writes each tape's objects, then its totals and record sizes:
//
//	REEL.TAP: 108 bytes
//	      Offset  Object
//	           0  record of 80 bytes
//	          88  record of 3 bytes
//	         100  tape mark
//	         104  tape mark
//	         108  end of data: the end of the file
//
//	  2 records (83 bytes of data), 2 tape marks
//	  Record sizes: 3 (1), 80 (1)
//
// Consecutive records of one size, with no gap or error flag between,
// are one line ("15 records of 2048 bytes") unless all is set.
func tapeList(paths []string, all bool, w io.Writer) error {
	if len(paths) == 0 {
		return errors.New("tape: expected a tape image")
	}

	for i, path := range paths {
		t, err := readTape(path)
		if err != nil {
			return err
		}

		if i > 0 {
			fmt.Fprintln(w)
		}

		writeTapeList(t, all, w)
	}

	return nil
}

// writeTapeList writes one tape's listing (tapeList).
func writeTapeList(t tapeFile, all bool, w io.Writer) {
	fmt.Fprintf(w, "%s: %d bytes\n", t.path, t.size)
	fmt.Fprintf(w, "%12s  %s\n", "Offset", "Object")

	for i := 0; i < len(t.objects); i++ {
		o := t.objects[i]

		if o.Gap > 0 {
			fmt.Fprintf(w, "%12d  erase gap of %d bytes\n", o.Offset-o.Gap, o.Gap)
		}

		switch o.Kind {
		case tapeimage.KindRecord:
			// Count the run of records like this one that follow it.
			run := 1
			for !all && i+run < len(t.objects) && sameRecord(o, t.objects[i+run]) {
				run++
			}

			fmt.Fprintf(w, "%12d  %s\n", o.Offset, recordText(o, run))
			i += run - 1

		case tapeimage.KindTapeMark:
			fmt.Fprintf(w, "%12d  tape mark\n", o.Offset)

		case tapeimage.KindEnd:
			fmt.Fprintf(w, "%12d  end of data: %s\n", o.Offset, t.endText())

			if n := t.stale(); n > 0 {
				fmt.Fprintf(w, "%12s  %d bytes after it, never read\n", "", n)
			}
		}
	}

	fmt.Fprintf(w, "\n  %s (%d bytes of data), %s\n", plural(t.sum.Records, "record"), t.sum.DataBytes, plural(t.sum.TapeMarks, "tape mark"))

	if t.sum.Flagged > 0 {
		fmt.Fprintf(w, "  %s with the error flag\n", plural(t.sum.Flagged, "record"))
	}

	if t.sum.Gaps > 0 {
		fmt.Fprintf(w, "  %d bytes of erase gaps\n", t.sum.Gaps)
	}

	if sizes := recordSizes(t.objects); sizes != "" {
		fmt.Fprintf(w, "  Record sizes: %s\n", sizes)
	}
}

// sameRecord reports whether next continues a run of records like o: a
// record of the same size and error flag, with no gap before it.
func sameRecord(o, next tapeimage.Object) bool {
	return next.Kind == tapeimage.KindRecord && next.Length == o.Length && next.Flagged == o.Flagged && next.Gap == 0
}

// recordText describes a run of run records like o.
func recordText(o tapeimage.Object, run int) string {
	text := fmt.Sprintf("record of %d bytes", o.Length)
	if o.Length == 1 {
		text = "record of 1 byte"
	}

	if run > 1 {
		text = fmt.Sprintf("%d records of %d bytes", run, o.Length)
	}

	if o.Flagged {
		text += ", error flag"
	}

	return text
}

// recordSizes lists the sizes of the records, smallest first, each with
// how many there are: "80 (3), 2048 (15)", as simh's -L sums them.
func recordSizes(objects []tapeimage.Object) string {
	counts := map[int]int{}

	for _, o := range objects {
		if o.Kind == tapeimage.KindRecord {
			counts[o.Length]++
		}
	}

	sizes := make([]int, 0, len(counts))
	for n := range counts {
		sizes = append(sizes, n)
	}

	sort.Ints(sizes)

	parts := make([]string, len(sizes))
	for i, n := range sizes {
		parts[i] = fmt.Sprintf("%d (%d)", n, counts[n])
	}

	return strings.Join(parts, ", ")
}

// plural is n and noun, made plural unless n is 1.
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}

	return fmt.Sprintf("%d %ss", n, noun)
}

// tapeCheck writes whether each tape is well-formed, and returns
// errTapeProblems if one isn't. A tape is well-formed when every object
// up to the end of its file is, or when its data ends at an end-of-medium
// marker (the bytes after one are stale, but no reader goes there: simh
// accepts them, TAPE-FORMAT.md §10.2). Gaps and records with the error
// flag are well-formed, and noted, since VMS on simh never writes them.
func tapeCheck(paths []string, w io.Writer) error {
	if len(paths) == 0 {
		return errors.New("tape: expected a tape image")
	}

	bad := false

	for _, path := range paths {
		t, err := readTape(path)
		if err != nil {
			return err
		}

		if t.sum.Stop == tapeimage.StatusInvalid {
			bad = true

			fmt.Fprintf(w, "%s: not well-formed: an invalid object at offset %d; the %d bytes from there on are never read\n",
				path, t.sum.End, t.stale())

			continue
		}

		fmt.Fprintf(w, "%s: well-formed: %s, %s\n", path, plural(t.sum.Records, "record"), plural(t.sum.TapeMarks, "tape mark"))

		if t.sum.Marker {
			fmt.Fprintf(w, "  the data ends at an end-of-medium marker at offset %d; %d bytes from there on are never read\n", t.sum.End, t.stale())
		}

		if t.sum.Gaps > 0 {
			fmt.Fprintf(w, "  %d bytes of erase gaps (which VMS on simh doesn't write)\n", t.sum.Gaps)
		}

		if t.sum.Flagged > 0 {
			fmt.Fprintf(w, "  %s with the error flag (read as data errors)\n", plural(t.sum.Flagged, "record"))
		}
	}

	if bad {
		return errTapeProblems
	}

	return nil
}

// tapeCreate makes each file a blank tape: an empty file, which reads as
// end of medium at once (TAPE-FORMAT.md §2). A file that exists is
// refused unless replace is set, so that a mistyped name never empties a
// tape. The files are made readable and writable by their owner only
// (0600), as govax makes containers (docs/SECURITY.md).
func tapeCreate(paths []string, replace bool, w io.Writer) error {
	if len(paths) == 0 {
		return errors.New("tape: expected a file to create")
	}

	for _, path := range paths {
		flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
		if replace {
			flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		}

		var f *os.File

		err := hostlock.Guard(path, func() (err error) {
			f, err = os.OpenFile(path, flags, 0o600)

			return err
		})
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("tape: %s exists (--replace replaces it with a blank tape)", path)
		}

		if err != nil {
			return fmt.Errorf("tape: %w", lockedError(err, path))
		}

		if err := f.Close(); err != nil {
			return fmt.Errorf("tape: %w", err)
		}

		fmt.Fprintf(w, "%s: a blank tape\n", path)
	}

	return nil
}

// tapeTrim shortens each tape's file to the end of its data, dropping the
// stale bytes a rewrite in the middle of the tape left after it (simh, and
// govax, never shorten a tape when writing it: Phase 197, Decision 2). An
// end-of-medium marker at the end goes too: the end of the file is end of
// medium as well. The tape reads the same afterwards.
func tapeTrim(paths []string, w io.Writer) error {
	if len(paths) == 0 {
		return errors.New("tape: expected a tape image")
	}

	for _, path := range paths {
		// One lock from the reading to the truncation, so that nothing is
		// written past the end that was read.
		err := hostlock.Guard(path, func() error { return trimTape(path, w) })
		if errors.Is(err, hostlock.ErrLocked) {
			return fmt.Errorf("tape: %w", lockedError(err, path))
		}

		if err != nil {
			return err
		}
	}

	return nil
}

// trimTape is tapeTrim for the one tape at path, its lock held.
func trimTape(path string, w io.Writer) error {
	t, err := walkTape(path)
	if err != nil {
		return err
	}

	n := t.stale()
	if n == 0 {
		fmt.Fprintf(w, "%s: nothing to trim\n", path)

		return nil
	}

	if err := os.Truncate(path, t.sum.End); err != nil {
		return fmt.Errorf("tape: %w", err)
	}

	fmt.Fprintf(w, "%s: %d bytes trimmed after %s at offset %d; now %d bytes\n", path, n, t.endText(), t.sum.End, t.sum.End)

	return nil
}
