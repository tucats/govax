package termscript

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// A probe's reels on the host (Phase 197; probe.go's TAPE). A reel is a
// tape image, a host file in simh's .tap format that the run's VAX reads
// and writes as a tape (docs/planning/TAPE-FORMAT.md). The run makes each
// before it starts, in LoadOptions.TapeDir, and copies each that has an
// AS to its host path after the run has ended, when the VAX has let go
// of the file (simh writes a reel as it goes, and closes it at its
// DETACH or its EXIT; govax at CONTAINER DETACH or its shutdown).
//
// A reel is copied as it is, every byte: simh never shortens a reel when
// it writes, so a reel written over can hold the old tail after its new
// end of data, and the copy keeps it, as the file VMS left. `govax tape
// list` shows such a tail and `govax tape trim` drops it.

// A probe's disks (DISK, Phase 202) are made and copied back with its
// reels: a blank disk is a file of zeros its BLOCKS long.

// A probe's printer files (PRINTER, Phase 211) are made and copied back
// with them: each starts empty, and the VAX's printer writes it.

// MakeReels makes the probe's reels, disks, and printer files: each a copy of its
// fixture, from the probe's directory, or else an empty file, a blank
// tape, or a file of zeros, a blank disk. One left by an earlier run is
// made anew. The files are the user's alone (0600): what a VAX writes on
// a tape or a disk is its own business.
func (p *Probe) MakeReels() error {
	for _, tp := range p.Tapes {
		if err := os.MkdirAll(filepath.Dir(tp.Work), 0o755); err != nil {
			return fmt.Errorf("the tape directory %s can't be made: %w", filepath.Dir(tp.Work), err)
		}

		var from io.Reader

		if tp.From != "" {
			f, err := os.Open(fromProbeDir(p.File, tp.From))
			if err != nil {
				return fmt.Errorf("the tape %s can't be read: %w", tp.From, err)
			}

			defer f.Close() // closed when MakeReels returns, every reel made

			from = f
		}

		if err := writeReel(tp.Work, from); err != nil {
			return fmt.Errorf("the reel %s can't be made: %w", tp.Work, err)
		}
	}

	for _, d := range p.Disks {
		if err := makeDisk(p.File, d); err != nil {
			return fmt.Errorf("the disk %s can't be made: %w", d.Work, err)
		}
	}

	for _, pr := range p.Printers {
		if err := os.MkdirAll(filepath.Dir(pr.Work), 0o755); err != nil {
			return fmt.Errorf("the printer file's directory %s can't be made: %w", filepath.Dir(pr.Work), err)
		}

		if err := writeReel(pr.Work, nil); err != nil {
			return fmt.Errorf("the printer file %s can't be made: %w", pr.Work, err)
		}
	}

	return nil
}

// makeDisk makes the disk d of the probe file probeFile: a copy of its
// fixture, or Blocks blocks of zeros.
func makeDisk(probeFile string, d ProbeDisk) error {
	if err := os.MkdirAll(filepath.Dir(d.Work), 0o755); err != nil {
		return err
	}

	if d.From != "" {
		f, err := os.Open(fromProbeDir(probeFile, d.From))
		if err != nil {
			return err
		}

		defer f.Close()

		return writeReel(d.Work, f)
	}

	if err := writeReel(d.Work, nil); err != nil {
		return err
	}

	// Truncate lengthens the file with zeros, as a blank disk is.
	return os.Truncate(d.Work, int64(d.Blocks)*512)
}

// FetchReels copies each reel and disk that has an AS, and each printer
// file, to its host path,
// from dir (the probe's directory, or LoadOptions.FetchDir), and removes
// every one the run made. It returns the host paths written; a reel whose
// copy fails is kept, and its error is among those returned, joined.
func (p *Probe) FetchReels(dir string) ([]string, error) {
	var (
		written []string
		errs    []error
	)

	for _, tp := range p.Tapes {
		if tp.As == "" {
			_ = os.Remove(tp.Work)

			continue
		}

		dest := hostFrom(dir, tp.As)

		if err := copyReel(tp.Work, dest); err != nil {
			errs = append(errs, fmt.Errorf("the reel %s can't be copied to %s (it is kept): %w", tp.Work, dest, err))

			continue
		}

		written = append(written, dest)
		_ = os.Remove(tp.Work)
	}

	for _, d := range p.Disks {
		if d.As == "" {
			_ = os.Remove(d.Work)

			continue
		}

		dest := hostFrom(dir, d.As)

		if err := copyReel(d.Work, dest); err != nil {
			errs = append(errs, fmt.Errorf("the disk %s can't be copied to %s (it is kept): %w", d.Work, dest, err))

			continue
		}

		written = append(written, dest)
		_ = os.Remove(d.Work)
	}

	for _, pr := range p.Printers {
		dest := hostFrom(dir, pr.As)

		if err := copyReel(pr.Work, dest); err != nil {
			errs = append(errs, fmt.Errorf("the printer file %s can't be copied to %s (it is kept): %w", pr.Work, dest, err))

			continue
		}

		written = append(written, dest)
		_ = os.Remove(pr.Work)
	}

	return written, errors.Join(errs...)
}

// WorkDir is the directory the probe's reels, disks, and printer files
// are made in, ""
// when it has none.
func (p *Probe) WorkDir() string {
	switch {
	case len(p.Tapes) > 0:
		return filepath.Dir(p.Tapes[0].Work)
	case len(p.Disks) > 0:
		return filepath.Dir(p.Disks[0].Work)
	case len(p.Printers) > 0:
		return filepath.Dir(p.Printers[0].Work)
	}

	return ""
}

// copyReel copies the reel at work to dest, its directory made first.
func copyReel(work, dest string) error {
	f, err := os.Open(work)
	if err != nil {
		return err
	}

	defer f.Close()

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}

	return writeReel(dest, f)
}

// writeReel writes a reel at path from r, or empty when r is nil,
// replacing any file there.
func writeReel(path string, r io.Reader) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}

	if r != nil {
		if _, err := io.Copy(f, r); err != nil {
			_ = f.Close()

			return err
		}
	}

	return f.Close()
}
