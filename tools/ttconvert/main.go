// Command ttconvert turns a ttprobe.py script, the form probes were
// typed at VMS in before Phase 178, into a terminal script, the form
// `govax probe` and `govax script` run (docs/planning/PHASE-178 - running
// probes.md, Decision 6; termscript's ConvertTTProbe does the work).
//
//	go run ./tools/ttconvert [-o FILE] [-until ID] [-gap SECONDS] SCRIPT
//
// The converted script goes to standard output, or to the file -o names.
// Each ttprobe CASE becomes a CASE block: SEND becomes TYPE for text and
// a Return, KEY for one key, or SEND; WAIT a WAIT with its TIMEOUT;
// WAITRE and SENDF WAIT MATCH and <$1>; WAITOR a WAIT FIRST whose WHEN
// TIMEOUT types the keys and waits again; SLEEP stays. A case that NEEDS
// a key is left out, with a comment saying so. -until stops before the
// case named; -gap is the SLEEP after each send, ttprobe's --gap (0.05
// seconds unless given; 0 for none).
//
// The script it writes is a start, not a finished probe: give it the
// LOGIN, SETUP, and RECOVER a probe needs, and FOR where the ttprobe
// script was generated, then check it with `govax script --check`.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/tucats/govax/internal/termscript"
)

func main() {
	output := flag.String("o", "", "the file to write (standard output if not given)")
	until := flag.String("until", "", "the case to stop before")
	gap := flag.Float64("gap", 0.05, "the seconds to sleep after each send (ttprobe's --gap; 0 for none)")

	flag.Usage = func() {
		fmt.Fprintln(flag.CommandLine.Output(), "usage: ttconvert [-o FILE] [-until ID] [-gap SECONDS] SCRIPT")
		flag.PrintDefaults()
	}

	flag.Parse()

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}

	if err := convert(flag.Arg(0), *output, *until, *gap); err != nil {
		fmt.Fprintln(os.Stderr, "ttconvert: "+err.Error())
		os.Exit(1)
	}
}

// convert converts the ttprobe script at path into the file output, or
// standard output when it is "".
func convert(path, output, until string, gap float64) error {
	src, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	// ConvertOptions' Gap is ttprobe's default when 0, and none below 0.
	if gap == 0 {
		gap = -1
	}

	text, err := termscript.ConvertTTProbe(string(src), termscript.ConvertOptions{
		Source: filepath.Base(path),
		Gap:    gap,
		Until:  until,
	})
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}

	if output == "" {
		_, err = os.Stdout.WriteString(text)

		return err
	}

	return os.WriteFile(output, []byte(text), 0o644)
}
