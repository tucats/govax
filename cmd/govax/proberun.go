package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/tucats/govax/internal/credential"
	"github.com/tucats/govax/internal/exchange"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/vmserrors"
)

// `govax probe`'s run (docs/planning/PHASE-178 - running probes.md,
// Decisions 4, 5, and 9). Every probe is loaded first (probe.go), and
// every account's password asked once; only then does anything connect.
//
// Each probe has a session of its own: its exchange volume built (a
// container's, in the root's exchange directory), the connection's
// transport started, the probe run on it (termscript's ProbeRun: CONNECT,
// the probe's steps and scripts, DISCONNECT), and, once the transport has
// ended, the files it fetched copied off the volume, which is then
// removed (kept, with a message, when a fetch fails, so nothing is lost).
// With --keep-connected every probe runs in one session, CONNECT once
// and DISCONNECT once, in one container holding every probe's directory.
// Through a connection by TRANSPORT GOVAX, govax boots once for the run
// and every probe runs in that session, each with its own exchange
// unless --keep-connected shares one.
//
// Each probe's capture is its own (its CAPTURE, vax/NAME.capture by
// default, or --output's for a run of one probe): the first's opens with the connection's CONNECT, and the
// last's ends with its DISCONNECT. Each probe's end is PROBEEND, with
// its cases' counts, and the files it fetched PROBEFETCHED; a run of
// several probes ends with PROBESRUN. The status is 0 when every probe
// passed, 1 otherwise.

// sharedExchange is the name of the exchange volume the probes of a
// --keep-connected run share: probes.dsk in the root's exchange
// directory.
const sharedExchange = "probes"

// probeSession is one session of a `govax probe` run: its probes, in
// turn, and what each left.
type probeSession struct {
	probes    []*termscript.LoadedProbe
	conn      *termscript.Connection // the run's connection, loaded alone
	shared    bool                   // the probes share one container (--keep-connected)
	passwords *credential.Store      // the run's, nil when it types none
	hostOut   io.Writer              // govax's standard output, or a test's writer
	messages  io.Writer              // where the operator's messages go (operatorWriter)

	volumes  []string             // each probe's exchange volume, "" when it has none
	results  []*termscript.Result // each probe's, once the session is over
	captures *probeCaptures
	stopped  bool // the operator stopped the run
}

// runLoadedProbes runs probes, every one loaded with the run's connection
// (conn, as loaded alone), and reports each to hostOut. It returns nil
// when every probe passed, and an error whose message has been shown,
// for exit status 1.
func runLoadedProbes(probes []*termscript.LoadedProbe, conn *termscript.Connection, hostOut io.Writer) error {
	choice := caseChoice{cases: probeOptions.cases, from: probeOptions.from}
	if choice.given() {
		sel, _ := choice.selection()
		if err := probes[0].Select(sel); err != nil {
			return scriptFailure(vmserrors.Wrap(vmserrors.GOVAX_PROBESEL, vmserrors.Reason(err.Error()), probes[0].Probe.File))
		}
	}

	if conn.Transport == termscript.TransportCommand && runtime.GOOS == "windows" {
		return errors.New("probe: a host program needs a host with pseudo-terminals (macOS or Linux)")
	}

	// The passwords, each account's once, before anything starts.
	var accounts []string

	for _, lp := range probes {
		for _, a := range lp.Passwords() {
			if !slices.Contains(accounts, a) {
				accounts = append(accounts, a)
			}
		}
	}

	passwords, err := askAccounts(probes[0].Connection, accounts)
	if err != nil {
		return scriptFailure(vmserrors.Wrap(vmserrors.GOVAX_PROBEPWD, vmserrors.Reason(err.Error()), probeNames(probes)))
	}

	if passwords != nil {
		defer passwords.Forget()
	}

	// The sessions: one for the run with --keep-connected or at govax,
	// and otherwise one for each probe.
	var sessions [][]*termscript.LoadedProbe

	if probeOptions.keep || conn.Transport == termscript.TransportGovax {
		sessions = [][]*termscript.LoadedProbe{probes}
	} else {
		for _, lp := range probes {
			sessions = append(sessions, []*termscript.LoadedProbe{lp})
		}
	}

	passed, failed := 0, 0
	report := operatorWriter(hostOut)

	for i, group := range sessions {
		ps := &probeSession{probes: group, conn: conn, passwords: passwords, hostOut: hostOut, messages: report,
			shared: sharedExchangeRun(conn) && conn.Exchange == termscript.ExchangeContainer}

		p, f := ps.run()
		passed += p
		failed += f

		// The operator's stop ends the run: the probes after don't run.
		if ps.stopped {
			for _, lp := range slices.Concat(sessions[i+1:]...) {
				fmt.Fprintln(report, "govax: the run was stopped, so probe "+lp.Probe.File+" didn't run")

				failed++
			}

			break
		}
	}

	if len(probes) > 1 {
		fmt.Fprintln(report, "%"+vmserrors.New(vmserrors.GOVAX_PROBESRUN,
			counted(len(probes), "probe"), fmt.Sprint(passed), fmt.Sprint(failed)).Error())
	}

	if failed > 0 {
		return vmserrors.InhibitMessage(errors.New("a probe failed"))
	}

	return nil
}

// probeNames are the probes' files, for a message about the run.
func probeNames(probes []*termscript.LoadedProbe) string {
	names := make([]string, len(probes))
	for i, lp := range probes {
		names[i] = lp.Probe.File
	}

	return strings.Join(names, ", ")
}

// run carries out the session: the exchange built, the transport
// started and the probes run on it, their files collected, and each
// probe reported. It returns how many probes passed and how many failed.
func (ps *probeSession) run() (passed, failed int) {
	if err := ps.build(); err != nil {
		_ = scriptFailure(err)

		return 0, len(ps.probes)
	}

	if err := ps.transport(); err != nil {
		_ = scriptFailure(err)
	}

	return ps.report()
}

// build makes the session's exchange volumes, when the connection's
// exchange is a container: one for each probe, or, shared, one holding
// every probe's directory. Each probe's volume path is the one its steps
// were loaded with.
func (ps *probeSession) build() error {
	ps.volumes = make([]string, len(ps.probes))

	// Each probe's reels and disks (its TAPE and DISK lines), blank or
	// copies of fixtures, in the root's exchange directory beside the
	// volumes.
	for _, lp := range ps.probes {
		if err := lp.Probe.MakeReels(); err != nil {
			return fmt.Errorf("probe %s: %w", lp.Probe.File, err)
		}
	}

	if ps.conn.Exchange != termscript.ExchangeContainer {
		return nil
	}

	blocks := uint32(ps.probes[0].Connection.ExchangeBlocks)

	var all []exchange.Probe

	for i, lp := range ps.probes {
		p := exchangeProbe(lp)
		ps.volumes[i] = probeVolume(probeBase(lp.Probe.File), ps.shared)

		if ps.shared {
			all = append(all, p)

			continue
		}

		if err := buildVolume(ps.volumes[i], blocks, []exchange.Probe{p}); err != nil {
			return err
		}
	}

	if ps.shared {
		return buildVolume(ps.volumes[0], blocks, all)
	}

	return nil
}

// exchangeProbe is a probe's directory on an exchange volume: its name
// and the files it sends, each host path from the probe's directory.
func exchangeProbe(lp *termscript.LoadedProbe) exchange.Probe {
	dir := filepath.Dir(lp.Probe.File)
	sends := make([]exchange.Send, len(lp.Probe.Sends))

	for i, f := range lp.Probe.Sends {
		sends[i] = exchange.Send{Host: probePath(dir, f.Host), VMS: f.VMS, Binary: f.Binary}
	}

	return exchange.Probe{Name: lp.Probe.Name, Sends: sends}
}

// sharedExchangeRun reports whether the probes of a run share one
// exchange volume: with --keep-connected, and always at govax booted in
// this process (TRANSPORT GOVAX), whose boot puts the one volume in the
// exchange's drive (--attach's way, docs/planning/PHASE-191 - containers
// and devices.md, Decision 14), so that EXCHANGE_MOUNT mounts it by its
// label, as at VMS.
func sharedExchangeRun(conn *termscript.Connection) bool {
	return probeOptions.keep || conn.Transport == termscript.TransportGovax
}

// probeVolume is the exchange volume a probe's run uses: its own, or,
// shared, the run's.
func probeVolume(name string, shared bool) string {
	if shared {
		return exchangePath(sharedExchange)
	}

	return exchangePath(name)
}

// buildVolume builds an exchange volume at path, its directory made
// first.
func buildVolume(path string, blocks uint32, probes []exchange.Probe) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("the exchange directory %s can't be made", rms.QuoteHost(filepath.Dir(path)))
	}

	if err := exchange.Build(path, termscript.ExchangeLabel, blocks, probes); err != nil {
		return fmt.Errorf("the exchange volume %s can't be built: %w", rms.QuoteHost(path), lockedError(err, path))
	}

	return nil
}

// probePath is a probe file's host path from the probe's directory,
// unless it is absolute.
func probePath(dir, path string) string {
	path = filepath.FromSlash(path)
	if filepath.IsAbs(path) {
		return path
	}

	return filepath.Join(dir, path)
}

// transport starts the connection's transport and runs the probes on it
// until the session is over: a host program on a pseudo-terminal, or
// govax booted in this process.
func (ps *probeSession) transport() error {
	r := ps.scriptRun()

	if ps.conn.Transport == termscript.TransportGovax {
		saved := scriptOptions

		defer func() { scriptOptions = saved }()

		scriptOptions = saved
		scriptOptions.prepared = r

		// The exchange volume is in its drive from the boot, as the
		// connection's VMS has it attached.
		if ps.conn.Exchange == termscript.ExchangeContainer && len(ps.volumes) > 0 {
			savedMounts := mountRequests

			defer func() { mountRequests = savedMounts }()

			mountRequests = append(slices.Clone(savedMounts), mountRequest{
				device: ps.conn.ExchangeDevice, path: ps.volumes[0], write: true, attachOnly: true,
			})
		}

		return run(loadConfigPaths(paths), instructionLimit, timeLimit, ps.hostOut, nil, nil)
	}

	command := ps.probes[0].Connection.Command

	host, err := termscript.StartHost(exec.Command("/bin/sh", "-c", command), scriptTerminalWidth, scriptTerminalRows)
	if err != nil {
		_ = ps.captures.close()

		return errors.New("probe: the command can't be started: " + err.Error())
	}

	r.host = host

	defer r.catchStops()()

	r.startWith(host)

	return r.finish()
}

// scriptRun is the session's run as --script's machinery runs one: the
// operator's view, the stops, the passwords, and the captures, each
// probe's own; its run is the probes', and its end records what they
// left.
func (ps *probeSession) scriptRun() *scriptRun {
	ctx, cancel := context.WithCancel(context.Background())
	abort, cancelAbort := context.WithCancel(context.Background())

	paths := make([]string, len(ps.probes))
	for i, lp := range ps.probes {
		paths[i] = probePath(filepath.Dir(lp.Probe.File), lp.Probe.Capture)
	}

	// --output, for a run of one probe, is its capture instead, a path
	// from the current directory as govax script's --output is.
	if probeOptions.output != "" && len(paths) == 1 {
		paths[0] = probeOptions.output
	}

	ps.captures = &probeCaptures{paths: paths}

	r := &scriptRun{
		name:            ps.probes[0].Probe.File,
		capture:         bufio.NewWriter(ps.captures),
		report:          ps.hostOut,
		ctx:             ctx,
		cancel:          cancel,
		abort:           abort,
		cancelAbort:     cancelAbort,
		result:          make(chan *termscript.Result, 1),
		passwords:       ps.passwords,
		sharedPasswords: true,
		closeCapture:    ps.captures.close,
	}

	r.watchOperator()

	r.runs = func(sess *termscript.Session) *termscript.Result {
		pr := &termscript.ProbeRun{Probes: ps.probes, Shared: ps.shared, Begin: func(i int) {
			_ = r.capture.Flush()
			ps.captures.open(i)
		}}

		ps.results = pr.Run(sess)

		return sess.Finish()
	}

	r.ended = func(*termscript.Result) error {
		ps.stopped = r.stops.Load() > 0
		r.crlf = false // the operator's terminal is as it was

		return nil
	}

	return r
}

// report collects each probe's fetched files and reports it: PROBEEND,
// with its cases' counts, and PROBEFETCHED, or PROBEFETCH when the files
// can't all be copied off its volume, which is then kept. A volume whose
// files all came back is removed. It returns how many probes passed and
// how many failed.
func (ps *probeSession) report() (passed, failed int) {
	keep := false

	for _, msg := range ps.captures.failed {
		fmt.Fprintln(ps.messages, "govax: the capture "+rms.QuoteHost(msg)+" can't be written")
	}

	for i, lp := range ps.probes {
		var res *termscript.Result
		if i < len(ps.results) {
			res = ps.results[i]
		}

		// A probe that ran has its files collected; one that didn't (its
		// transport didn't start) has none to collect.
		var (
			fetched []string
			err     error
		)

		if res != nil {
			fetched, err = ps.collect(i)
		}

		// The reels come back however the probe ended, as VMS left them;
		// one that can't be copied stays where it is, and its fetch
		// failed.
		reels, rerr := lp.Probe.FetchReels(filepath.Dir(lp.Probe.File))
		fetched = append(fetched, reels...)

		if rerr != nil {
			fmt.Fprintln(ps.messages, "%"+vmserrors.Wrap(vmserrors.GOVAX_PROBEREEL, vmserrors.Reason(rerr.Error()),
				lp.Probe.File, lp.Probe.WorkDir()).Error())

			if err == nil {
				err = rerr
			}
		}

		if err != nil {
			keep = true

			fmt.Fprintln(ps.messages, "%"+vmserrors.Wrap(vmserrors.GOVAX_PROBEFETCH, vmserrors.Reason(err.Error()),
				lp.Probe.File, ps.volumes[i]).Error())
		}

		if len(fetched) > 0 {
			fmt.Fprintln(ps.messages, "%"+vmserrors.New(vmserrors.GOVAX_PROBEFETCHED, lp.Probe.File, counted(len(fetched), "file")).Error())
		}

		// A probe that never ran (its transport didn't start) failed.
		failures := "not run"
		ok := false

		if res != nil {
			failures = counted(len(res.Failures), "failure")
			ok = res.OK()
		}

		end := vmserrors.New(vmserrors.GOVAX_PROBEEND, lp.Probe.File, failures)
		if res != nil {
			if counts := termscript.CaseCounts(res.Cases); counts != "" {
				end = vmserrors.Wrap(vmserrors.GOVAX_PROBEEND, vmserrors.New(vmserrors.GOVAX_SCRIPTCASES, counts), lp.Probe.File, failures)
			}
		}

		fmt.Fprintln(ps.messages, "%"+end.Error())

		if ok && err == nil {
			passed++
		} else {
			failed++
		}

		if !ps.shared && ps.volumes[i] != "" && err == nil {
			_ = exchange.Remove(ps.volumes[i])
		}
	}

	if ps.shared && ps.volumes[0] != "" && !keep {
		_ = exchange.Remove(ps.volumes[0])
	}

	return passed, failed
}

// collect is the files probe i fetched: copied off its container, each
// into its host path from the probe's directory, or, typed, those
// RECEIVE FILE wrote. The error is a container's fetch that failed.
func (ps *probeSession) collect(i int) ([]string, error) {
	p := ps.probes[i].Probe
	dir := filepath.Dir(p.File)

	if ps.volumes[i] == "" {
		return p.Fetched(dir), nil
	}

	if len(p.Fetches) == 0 {
		return nil, nil
	}

	fetches := make([]exchange.Fetch, len(p.Fetches))
	for j, f := range p.Fetches {
		fetches[j] = exchange.Fetch{VMS: f.VMS, Host: probePath(dir, f.Host), Binary: f.Binary}
	}

	return exchange.Collect(ps.volumes[i], p.Name, fetches)
}

// probeCaptures is a session's captures, each probe's its own file, as
// one writer: what is written goes to the file of the probe that is
// running (open).
type probeCaptures struct {
	paths  []string
	file   *os.File
	failed []string // the captures that couldn't be written
}

// Write writes to the capture open, or nowhere when none is.
func (c *probeCaptures) Write(p []byte) (int, error) {
	if c.file == nil {
		return len(p), nil
	}

	if _, err := c.file.Write(p); err != nil {
		c.failed = append(c.failed, c.file.Name())
		_ = c.file.Close()
		c.file = nil
	}

	return len(p), nil
}

// open closes the capture open and opens probe i's, its directory made
// if it isn't there.
func (c *probeCaptures) open(i int) {
	_ = c.close()

	path := c.paths[i]
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		c.failed = append(c.failed, path)

		return
	}

	f, err := os.Create(path)
	if err != nil {
		c.failed = append(c.failed, path)

		return
	}

	c.file = f
}

// close closes the capture open, if one is.
func (c *probeCaptures) close() error {
	if c.file == nil {
		return nil
	}

	err := c.file.Close()
	if err != nil {
		c.failed = append(c.failed, c.file.Name())
	}

	c.file = nil

	return err
}
