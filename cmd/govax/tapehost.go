package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/tucats/govax/internal/hostlock"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/tapehost"
)

// govax tape files, extract, build, and add: the labeled tapes VMS
// writes, seen from the host (docs/planning/PHASE-203 - tapes
// milestone.md, Decision 2). Each opens the reel through
// internal/tapehost, which mounts it in a tape drive of its own and does
// the work with rms's DIRECTORY and COPY, so a tape built here is the
// tape COPY writes on the VAX, and one VMS wrote reads here as COPY
// reads it there.

// tapeFiles lists the files on each labeled tape in paths.
func tapeFiles(paths []string, full bool, w io.Writer) error {
	if len(paths) == 0 {
		return errors.New("tape: expected a tape image to list")
	}

	for i, path := range paths {
		r, err := openReel(path, false)
		if err != nil {
			return err
		}

		text, err := r.Directory(full)
		_ = r.Close()

		if err != nil {
			return fmt.Errorf("tape: %s: %w", path, err)
		}

		if i > 0 {
			fmt.Fprintln(w)
		}

		fmt.Fprintf(w, "%s: volume %s\n", path, r.Label())
		fmt.Fprint(w, text)
	}

	return nil
}

// tapeExtract copies a labeled tape's files, those pattern matches (all
// when it's empty), to the directory its second parameter names, the
// current one when there is none.
func tapeExtract(params []string, pattern string, w io.Writer) error {
	if len(params) == 0 {
		return errors.New("tape: expected a tape image to extract from")
	}

	dir := "."
	if len(params) > 1 {
		dir = params[1]
	}

	if pattern == "" {
		pattern = "*.*"
	}

	r, err := openReel(params[0], false)
	if err != nil {
		return err
	}

	defer func() { _ = r.Close() }()

	results, err := r.Extract(pattern, dir)
	reportCopies(w, results)

	if errors.Is(err, tapehost.ErrNoMatch) {
		return fmt.Errorf("tape: no file on %s matches %s", params[0], pattern)
	}

	if err != nil {
		return fmt.Errorf("tape: %w", err)
	}

	return nil
}

// tapeBuild makes the tape image its first parameter names, labeled as
// its second says, and copies the rest, host files, to it in order.
func tapeBuild(params []string, binary, replace bool, w io.Writer) error {
	if len(params) < 2 {
		return errors.New("tape: expected a tape image and its volume label")
	}

	r, err := tapehost.Build(params[0], params[1], replace)
	if err != nil {
		if !replace && strings.HasSuffix(err.Error(), " exists") {
			return fmt.Errorf("tape: %w (--replace replaces it)", err)
		}

		return fmt.Errorf("tape: %w", lockedError(err, params[0]))
	}

	fmt.Fprintf(w, "%s: volume %s initialized\n", params[0], r.Label())

	return addFiles(r, params[2:], binary, w)
}

// tapeAdd copies host files to the end of the labeled tape its first
// parameter names.
func tapeAdd(params []string, binary bool, w io.Writer) error {
	if len(params) < 2 {
		return errors.New("tape: expected a tape image and the host files to add")
	}

	r, err := openReel(params[0], true)
	if err != nil {
		return err
	}

	return addFiles(r, params[1:], binary, w)
}

// addFiles copies each host file to r, then closes it, which leaves the
// tape rewound and its file closed.
func addFiles(r *tapehost.Reel, files []string, binary bool, w io.Writer) error {
	for _, f := range files {
		results, err := r.Add(f, binary)
		reportCopies(w, results)

		if err != nil {
			_ = r.Close()

			return fmt.Errorf("tape: %w", err)
		}
	}

	if err := r.Close(); err != nil {
		return fmt.Errorf("tape: %w", err)
	}

	return nil
}

// openReel opens a labeled tape, its failures named for the command line.
func openReel(path string, write bool) (*tapehost.Reel, error) {
	r, err := tapehost.Open(path, write)
	if errors.Is(err, tapehost.ErrNotLabeled) {
		return nil, fmt.Errorf("tape: %s has no ANSI volume label (govax tape list shows its records)", path)
	}

	if errors.Is(err, hostlock.ErrLocked) {
		return nil, fmt.Errorf("tape: %w", lockedError(err, path))
	}

	// The host's own error names the file already.
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return nil, fmt.Errorf("tape: %w", err)
	}

	if err != nil {
		return nil, fmt.Errorf("tape: %s: %w", path, err)
	}

	return r, nil
}

// reportCopies writes a line for each file copied, as COPY/LOG names
// them: a file on the tape by its full name, a host file in quotes.
func reportCopies(w io.Writer, results []rms.CopyResult) {
	for _, c := range results {
		from, to := c.ShownSource(), c.ShownDest()

		if c.FullSource != "" && !c.SourceHost {
			from = c.FullSource
		}

		// A file copied from the host has no version, which COPY/LOG
		// shows as ";0", as VMS's does; the file on the tape is version
		// 1, the name this report gives it.
		if c.FullDest != "" && !c.DestHost {
			to = c.FullDest
			if base, ok := strings.CutSuffix(to, ";0"); ok {
				to = base + ";1"
			}
		}

		fmt.Fprintf(w, "%s copied to %s\n", from, to)
	}
}
