package multitest

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/tucats/govax/internal/exchange"
	"github.com/tucats/govax/internal/termscript"
)

// Probes at govax (docs/planning/PHASE-178 - running probes.md, Decision
// 2): a probe's directory run at the console's line as `govax probe` runs
// it through the built-in govax connection, its exchange volume built
// beforehand and emptied afterwards, so that an oracle can run the very
// probe VMS ran.

// RunProbe runs the probe whose file is probeFile at the console's line,
// which needs Options.DrivenConsole, or Options.ConsoleDialog with the
// console logged in as the probe's account, through govax's built-in connection
// (TRANSPORT GOVAX, its exchange a container on DUA1:). The exchange
// volume is built in a temporary directory with the files the probe
// sends; after the run, the files it fetches are copied off it into
// fetchInto, each FETCH's host path taken from there rather than from the
// probe's directory, so a test never writes into testdata. Its reels
// (TAPE) are made in the same temporary directory and come back into
// fetchInto too. A probe that
// doesn't load fails the test at once; a fetch that fails is an error of
// the test. It returns the run's Result and the host files fetched.
func (s *System) RunProbe(probeFile, fetchInto string) (*termscript.Result, []string) {
	s.t.Helper()

	cf, _ := termscript.LibraryConnection("govax")

	return s.RunProbeWith(probeFile, fetchInto, cf)
}

// RunProbeSelecting is RunProbe running only the cases sel chooses, as
// `govax probe --cases` and `--rerun` choose them: for a probe with a case
// only a person at the VAX can run (an INTERACT), left out.
func (s *System) RunProbeSelecting(probeFile, fetchInto string, sel termscript.Selection) (*termscript.Result, []string) {
	s.t.Helper()

	cf, _ := termscript.LibraryConnection("govax")

	return s.runProbe(probeFile, fetchInto, cf, sel)
}

// RunProbeSelectingWith is RunProbeWith running only the cases sel
// chooses: for a long probe that a test runs in parts.
func (s *System) RunProbeSelectingWith(probeFile, fetchInto string, cf *termscript.ConnectionFile, sel termscript.Selection) (*termscript.Result, []string) {
	s.t.Helper()

	return s.runProbe(probeFile, fetchInto, cf, sel)
}

// RunProbeWith is RunProbe through the connection cf, which must be by
// TRANSPORT GOVAX. Through one whose exchange is typed, nothing is built:
// the files go in and come back at the terminal, a FETCH's host path
// from fetchInto all the same.
func (s *System) RunProbeWith(probeFile, fetchInto string, cf *termscript.ConnectionFile) (*termscript.Result, []string) {
	s.t.Helper()

	return s.runProbe(probeFile, fetchInto, cf, termscript.Selection{})
}

// runProbe is RunProbeWith running the cases sel chooses.
func (s *System) runProbe(probeFile, fetchInto string, cf *termscript.ConnectionFile, sel termscript.Selection) (*termscript.Result, []string) {
	s.t.Helper()

	src, err := os.ReadFile(probeFile)
	if err != nil {
		s.t.Fatal(err)
	}

	vol := filepath.Join(s.t.TempDir(), "exchange.dsk")

	lp, err := termscript.LoadProbe(termscript.ProbeFile{Name: probeFile, Src: string(src)},
		termscript.LoadOptions{Connection: cf, Console: "SYSTEM", Exchange: vol, FetchDir: fetchInto,
			TapeDir: filepath.Dir(vol)})
	if err != nil {
		var se *termscript.SyntaxError
		if errors.As(err, &se) {
			s.t.Fatalf("%v: %s", err, se.Reason)
		}

		s.t.Fatal(err)
	}

	if err := lp.Select(sel); err != nil {
		s.t.Fatal(err)
	}

	p := lp.Probe
	dir := filepath.Dir(probeFile)

	// The probe's reels and disks (its TAPE and DISK lines), made beside
	// the exchange volume
	// and brought back into fetchInto after the run, each AS path from
	// there, as the FETCHes are.
	if err := p.MakeReels(); err != nil {
		s.t.Fatalf("multitest: the probe's reels: %v", err)
	}

	reels := func() []string {
		written, err := p.FetchReels(fetchInto)
		if err != nil {
			s.t.Errorf("multitest: the probe's reels: %v", err)
		}

		return written
	}

	if lp.Connection.Exchange == termscript.ExchangeTyped {
		res := s.driveProbe(filepath.Base(probeFile), func(sess *termscript.Session) error {
			lp.Run(sess)

			return nil
		})

		return res, append(p.Fetched(fetchInto), reels()...)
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

	// The volume is in the exchange's drive before the probe runs, as
	// the connection's --attach puts it there (docs/planning/PHASE-191 -
	// containers and devices.md, Decision 14), and comes out after.
	if err := s.C.Commands().AttachStanding(lp.Connection.ExchangeDevice, vol, true, false); err != nil {
		s.t.Fatalf("multitest: the exchange volume: %v", err)
	}

	res := s.driveProbe(filepath.Base(probeFile), func(sess *termscript.Session) error {
		lp.Run(sess)

		return nil
	})

	if _, mounted := s.C.Mounts.Lookup(lp.Connection.ExchangeDevice); !mounted {
		_ = s.C.Mounts.Detach(lp.Connection.ExchangeDevice)
	}

	fetches := make([]exchange.Fetch, len(p.Fetches))
	for i, f := range p.Fetches {
		fetches[i] = exchange.Fetch{VMS: f.VMS, Host: fromDir(fetchInto, f.Host), Binary: f.Binary}
	}

	written, err := exchange.Collect(vol, p.Name, fetches)
	if err != nil {
		s.fetchErrors(err)
	}

	return res, append(written, reels()...)
}

// driveProbe runs steps at the console: a multiuser one's
// (Options.ConsoleDialog), where its session must be logged in already as
// the probe's account, or single-user govax's (Options.DrivenConsole).
func (s *System) driveProbe(name string, steps func(*termscript.Session) error) *termscript.Result {
	s.t.Helper()

	if s.console != nil {
		return s.console.driveWith(name, termscript.Options{Name: name, Passwords: s.ProbePasswords}, steps)
	}

	return s.drive(name, steps)
}

// fromDir is a probe file's host path from a directory, unless it is
// absolute.
func fromDir(dir, path string) string {
	if filepath.IsAbs(path) {
		return path
	}

	return filepath.Join(dir, filepath.FromSlash(path))
}

// fetchErrors reports Collect's err: each of its errors an error of the
// test, but a missing file's only logged with s.FetchesMayBeMissing.
func (s *System) fetchErrors(err error) {
	s.t.Helper()

	errs := []error{err}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		errs = joined.Unwrap()
	}

	for _, e := range errs {
		if s.FetchesMayBeMissing && errors.Is(e, exchange.ErrNotOnVolume) {
			s.t.Logf("multitest: the probe's fetch: %v", e)

			continue
		}

		s.t.Errorf("multitest: the probe's fetches: %v", e)
	}
}
