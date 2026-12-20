// Package exchange builds and empties a probe run's container exchange
// (docs/planning/PHASE-178 - running probes.md, Decision 3): an ODS-2
// volume in a host file, holding each probe's files in a directory named
// for the probe, which the run's connection attaches to the VAX and VMS
// mounts. Before the run govax writes the files a probe sends; after it,
// with the VAX stopped, govax copies off the files the probe fetches.
//
// The volume is read and written through internal/rms, as govax's own
// MOUNT, COPY, and CREATE/DIRECTORY do, so the files are the ones VMS
// would make: a text file as variable-length records, a binary one
// (BINARY in the probe file) byte for byte. Each probe's directory and
// files give the world every access, so that a script that logs in as
// another account (Phase 177's LOGIN) can still read and write them;
// govax's choice, since VMS has no say in it.
package exchange

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tucats/govax/internal/rms"
)

// device is the name the volume is mounted on while govax reads or
// writes it: a mount table of the package's own, not a running system's.
const device = "DUA0"

// ErrNotOnVolume is the error, within Collect's, of a fetch whose file
// the run didn't leave on the volume.
var ErrNotOnVolume = errors.New("isn't on the exchange volume")

// worldAll is the protection laid over each directory's and file's
// default: the world may read, write, run, and delete.
const worldAll = "W:RWED"

// defaultDevice is the device type whose size a volume has when the
// connection gives no BLOCKS: an RD53, as the probes' exchange volumes
// have always been.
const defaultDevice = "RD53"

// A Send is a file a probe sends: its host path, the name it has on the
// volume (NAME.TYPE), and whether it goes byte for byte.
type Send struct {
	Host, VMS string
	Binary    bool
}

// A Fetch is a file a probe brings back: its name on the volume (a
// wildcard brings every match), the host path it goes to (a directory for
// a wildcard), and whether it comes byte for byte.
type Fetch struct {
	VMS, Host string
	Binary    bool
}

// A Probe is one probe's directory on the volume: its name, in capitals,
// and the files it sends.
type Probe struct {
	Name  string
	Sends []Send
}

// Build makes a new exchange volume at path, labelled label, blocks long
// (an RD53's size when 0), with a directory for each probe holding the
// files it sends. A file already at path is replaced. On an error the
// half-made volume is removed.
func Build(path, label string, blocks uint32, probes []Probe) (err error) {
	devType := ""
	if blocks == 0 {
		devType = defaultDevice
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("the exchange volume's directory can't be made: %w", err)
	}

	_ = os.Remove(path)

	if err := rms.InitializeContainer(path, blocks, label, 0, devType); err != nil {
		return fmt.Errorf("the exchange volume can't be made: %w", err)
	}

	defer func() {
		if err != nil {
			_ = os.Remove(path)
		}
	}()

	mounts := rms.NewMountTable()
	if err := mounts.Mount(device, path, true); err != nil {
		return fmt.Errorf("the exchange volume can't be mounted: %w", err)
	}

	// The volume is dismounted however the files went, so what was
	// written is on the host file.
	defer func() {
		if derr := mounts.Dismount(device); derr != nil && err == nil {
			err = fmt.Errorf("the exchange volume can't be dismounted: %w", derr)
		}
	}()

	s := rms.NewSession(mounts)

	for _, p := range probes {
		dir := device + ":[" + strings.ToUpper(p.Name) + "]"

		if _, err := s.CreateDirectory(dir, rms.CreateDirectoryOptions{Protection: worldAll}); err != nil {
			return fmt.Errorf("the directory %s can't be made on the exchange volume: %w", dir, err)
		}

		for _, f := range p.Sends {
			_, err := s.Copy(f.Host, true, dir+f.VMS, false, rms.CopyOptions{Binary: f.Binary, Protection: worldAll, Quiet: true})
			if err != nil {
				return fmt.Errorf("%s can't be sent: %w", rms.QuoteHost(f.Host), err)
			}
		}
	}

	return nil
}

// Collect copies a probe's fetched files off the exchange volume at path,
// from its directory, name, and returns the host files written. A file
// that isn't there, or can't be copied, doesn't stop the rest: each such
// failure is in the error, which joins them. A wildcard fetch writes each
// match into its host directory, named NAME.TYPE in lower case, as the
// probes' vax/ directories name their files; one that matches nothing is
// a failure.
func Collect(path, name string, fetches []Fetch) ([]string, error) {
	mounts := rms.NewMountTable()
	if err := mounts.Mount(device, path, false); err != nil {
		return nil, fmt.Errorf("the exchange volume %s can't be mounted: %w", rms.QuoteHost(path), err)
	}

	defer func() { _ = mounts.Dismount(device) }()

	s := rms.NewSession(mounts)
	dir := device + ":[" + strings.ToUpper(name) + "]"

	var (
		written []string
		errs    []error
	)

	copyOut := func(from, to string, binary bool) {
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			errs = append(errs, fmt.Errorf("%s can't be made: %w", rms.QuoteHost(filepath.Dir(to)), err))

			return
		}

		if _, err := s.Copy(from, false, to, true, rms.CopyOptions{Binary: binary, Quiet: true}); err != nil {
			errs = append(errs, fmt.Errorf("%s can't be fetched: %w", onVolume(from), err))

			return
		}

		written = append(written, to)
	}

	for _, f := range fetches {
		found, err := s.Search(dir + f.VMS)

		switch {
		case (err != nil || len(found) == 0) && !strings.ContainsAny(f.VMS, "*%"):
			errs = append(errs, fmt.Errorf("%s %w", onVolume(dir+f.VMS), ErrNotOnVolume))

			continue
		case err != nil || len(found) == 0:
			errs = append(errs, fmt.Errorf("no file on the exchange volume matches %s", onVolume(dir+f.VMS)))

			continue
		case !strings.ContainsAny(f.VMS, "*%"):
			copyOut(dir+f.VMS, f.Host, f.Binary)

			continue
		}

		for _, spec := range found {
			copyOut(spec, filepath.Join(f.Host, hostName(spec)), f.Binary)
		}
	}

	return written, errors.Join(errs...)
}

// onVolume is a file's name on the exchange volume as a message shows
// it: without the device, which is this package's own mount, not the one
// VMS saw ("[EXIT175]EX175.MAP").
func onVolume(spec string) string { return strings.TrimPrefix(spec, device+":") }

// hostName is a found file's host name: its NAME.TYPE, without device,
// directory, or version, in lower case.
func hostName(spec string) string {
	if i := strings.LastIndexAny(spec, "]>"); i >= 0 {
		spec = spec[i+1:]
	}

	spec, _, _ = strings.Cut(spec, ";")

	return strings.ToLower(spec)
}
