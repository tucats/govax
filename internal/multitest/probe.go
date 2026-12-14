package multitest

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/tucats/govax/internal/exchange"
	"github.com/tucats/govax/internal/termscript"
)

// Probes at govax (docs/planning/PHASE-178 - running probes.md, Decision
// 2): a probe's directory run at the console's line as `govax probe` runs
// it through the built-in govax connection, its exchange volume built
// beforehand and emptied afterwards, so that an oracle can run the very
// probe VMS ran.

// RunProbe runs the probe whose file is probeFile at the console's line,
// which needs Options.DrivenConsole, through govax's built-in connection
// (TRANSPORT GOVAX, its exchange a container on DUA1:). The exchange
// volume is built in a temporary directory with the files the probe
// sends; after the run, the files it fetches are copied off it into
// fetchInto, each FETCH's host path taken from there rather than from the
// probe's directory, so a test never writes into testdata. A probe that
// doesn't load fails the test at once; a fetch that fails is an error of
// the test. It returns the run's Result and the host files fetched.
func (s *System) RunProbe(probeFile, fetchInto string) (*termscript.Result, []string) {
	s.t.Helper()

	cf, _ := termscript.LibraryConnection("govax")

	return s.RunProbeWith(probeFile, fetchInto, cf)
}

// RunProbeWith is RunProbe through the connection cf, which must be by
// TRANSPORT GOVAX. Through one whose exchange is typed, nothing is built:
// the files go in and come back at the terminal, a FETCH's host path
// from fetchInto all the same.
func (s *System) RunProbeWith(probeFile, fetchInto string, cf *termscript.ConnectionFile) (*termscript.Result, []string) {
	s.t.Helper()

	src, err := os.ReadFile(probeFile)
	if err != nil {
		s.t.Fatal(err)
	}

	vol := filepath.Join(s.t.TempDir(), "exchange.dsk")

	lp, err := termscript.LoadProbe(termscript.ProbeFile{Name: probeFile, Src: string(src)},
		termscript.LoadOptions{Connection: cf, Console: "SYSTEM", Exchange: vol, FetchDir: fetchInto})
	if err != nil {
		var se *termscript.SyntaxError
		if errors.As(err, &se) {
			s.t.Fatalf("%v: %s", err, se.Reason)
		}

		s.t.Fatal(err)
	}

	p := lp.Probe
	dir := filepath.Dir(probeFile)

	if lp.Connection.Exchange == termscript.ExchangeTyped {
		res := s.drive(filepath.Base(probeFile), func(sess *termscript.Session) error {
			lp.Run(sess)

			return nil
		})

		var written []string

		for _, f := range p.Fetches {
			if host := fromDir(fetchInto, f.Host); !f.Wildcard() {
				if _, err := os.Stat(host); err == nil {
					written = append(written, host)
				}
			} else {
				// The matches, named in lower case: the wildcard's own
				// pattern, % a single character as ? is to Glob.
				pattern := strings.ReplaceAll(strings.ToLower(f.VMS), "%", "?")
				found, _ := filepath.Glob(filepath.Join(host, pattern))
				written = append(written, found...)
			}
		}

		return res, written
	}

	sends := make([]exchange.Send, len(p.Sends))
	for i, f := range p.Sends {
		sends[i] = exchange.Send{Host: fromDir(dir, f.Host), VMS: f.VMS, Binary: f.Binary}
	}

	err = exchange.Build(vol, termscript.ExchangeLabel, uint32(lp.Connection.ExchangeBlocks),
		[]exchange.Probe{{Name: p.Name, Sends: sends}})
	if err != nil {
		s.t.Fatal(err)
	}

	res := s.drive(filepath.Base(probeFile), func(sess *termscript.Session) error {
		lp.Run(sess)

		return nil
	})

	fetches := make([]exchange.Fetch, len(p.Fetches))
	for i, f := range p.Fetches {
		fetches[i] = exchange.Fetch{VMS: f.VMS, Host: fromDir(fetchInto, f.Host), Binary: f.Binary}
	}

	written, err := exchange.Collect(vol, p.Name, fetches)
	if err != nil {
		s.t.Errorf("multitest: the probe's fetches: %v", err)
	}

	return res, written
}

// fromDir is a probe file's host path from a directory, unless it is
// absolute.
func fromDir(dir, path string) string {
	if filepath.IsAbs(path) {
		return path
	}

	return filepath.Join(dir, filepath.FromSlash(path))
}
