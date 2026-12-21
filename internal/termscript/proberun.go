package termscript

import (
	"fmt"
	"slices"
)

// Running probes (docs/planning/PHASE-178 - running probes.md, Decisions
// 2 and 4). A probe runs as a script does, on a Session, its own steps
// around its scripts:
//
//	CONNECT                 the connection's
//	mount                   a container exchange mounted
//	probe in                the probe's directory the default (typed: its files sent)
//	each script, its CLEANUP after it
//	probe out               (typed: its files fetched) the directory put away
//	dismount                the container dismounted
//	DISCONNECT              the connection's
//
// Several probes may run in one session (`govax probe --keep-connected`,
// or every run at govax, whose connection has no CONNECT to repeat):
// CONNECT before the first and DISCONNECT after the last. Each probe has
// its own exchange, mounted and dismounted around it, unless the run
// shares one (ProbeRun.Shared): one volume holding every probe's
// directory, mounted before the first probe and dismounted after the
// last. Each probe's part of the session is its own Result, with its own
// failures, cases, and capture.

// A ProbeRun is probes run one after another in one session.
type ProbeRun struct {
	Probes []*LoadedProbe

	// Shared says the probes share one exchange (--keep-connected): the
	// first probe's mount runs and the last's dismount, and no other's.
	// Each probe must have been loaded with that volume as its exchange
	// (LoadOptions.Exchange).
	Shared bool

	// Begin, if set, is called as each probe begins, with its index,
	// once the capture so far has been written and flushed: the caller's
	// chance to give the capture that follows to the probe's own file.
	// The first probe's capture opens with the connection's CONNECT, and
	// the last's ends with its DISCONNECT.
	Begin func(i int)
}

// ProbeEndText is a probe's last capture event: "probe NAME ended, N
// failures".
func ProbeEndText(name string, failures int) string {
	plural := "s"
	if failures == 1 {
		plural = ""
	}

	return fmt.Sprintf("probe %s ended, %d failure%s", name, failures, plural)
}

// Run carries out the probe on s, as Script.Run carries out a script,
// and returns the result: a ProbeRun of one probe. The session's name is
// the probe file's unless Options.Name gave one.
func (lp *LoadedProbe) Run(s *Session) *Result {
	if s.opts.Name == "" {
		s.opts.Name = lp.Probe.File
	}

	return (&ProbeRun{Probes: []*LoadedProbe{lp}}).run(s, true)[0]
}

// Run carries out the probes in turn on s and returns each one's Result,
// in order. Each probe's name in its capture and failures is its file's.
//
// A failure in CONNECT ends the run: no probe runs, and each says so. A
// failure in a probe's mount or probe in means its scripts don't run. A
// script ends as it would alone, and the next one runs unless the
// operator stopped the run or the session ended; so does the next probe.
// Probe out runs however the scripts ended, as CLEANUP does, so that what
// a failed probe made still comes back, and the dismount after it; like
// CLEANUP and DISCONNECT they run under Options.Abort. When the run stops
// early, the probes not reached say so. The settings a script makes (SET
// KEYDELAY, SET TIMEOUT, ...) hold for the scripts after it, in this
// probe and the next, as they would for its own later statements.
func (pr *ProbeRun) Run(s *Session) []*Result { return pr.run(s, false) }

// run is Run; keepName says the session's name stays as the caller set
// it (LoadedProbe.Run's), rather than becoming each probe's file.
func (pr *ProbeRun) run(s *Session, keepName bool) []*Result {
	probes := pr.Probes
	results := make([]*Result, len(probes))

	if len(probes) == 0 {
		s.finished = true

		return results
	}

	// The session's cases are every script's of every probe, in order;
	// first[i] is where probe i's begin, bases[i][j] where its script
	// j's do.
	s.cases = nil
	first := make([]int, len(probes)+1)
	bases := make([][]int, len(probes))

	for i, lp := range probes {
		first[i] = len(s.cases)
		bases[i] = make([]int, len(lp.Scripts))

		for j, sc := range lp.Scripts {
			bases[i][j] = len(s.cases)

			for _, sp := range sc.cases {
				s.cases = append(s.cases, CaseResult{Case: sp.c, Outcome: NotRun})
			}
		}
	}

	first[len(probes)] = len(s.cases)

	ctx := s.ctx
	s.connection = probes[0].Connection

	var connected, mounted, ending bool

	for i, lp := range probes {
		if i > 0 {
			s.Pump()
			s.flushTo(len(s.raw))
			_ = s.capture.Flush()
		}

		if pr.Begin != nil {
			pr.Begin(i)
		}

		if !keepName {
			s.opts.Name = lp.Probe.File
		}

		failStart, textStart, rawStart := len(s.failures), s.text.Len(), len(s.raw)

		s.event("probe " + s.opts.Name + " started")

		if i == 0 {
			connected = s.connect()

			if connected && len(lp.Scripts) > 0 {
				s.loggedIn = lp.Scripts[0].loggedIn
			}
		}

		switch {
		case !connected:
			if i > 0 {
				s.event("the connection " + s.connection.Name + "'s CONNECT failed, so the probe doesn't run")
			}
		case ending && s.halted:
			s.event("the target has halted, so the probe doesn't run")
		case ending:
			s.event("the run has stopped, so the probe doesn't run")
		default:
			mounted = pr.runProbe(s, lp, bases[i], mounted, i == len(probes)-1)
			s.ctx = ctx
			ending = ctx.Err() != nil || s.term.Ended() || s.halted
		}

		// The run's DISCONNECT ends the last probe's capture; it runs
		// after a CONNECT that failed too, which may have left something
		// to undo.
		if i == len(probes)-1 {
			s.ctx = s.abortContext()
			s.disarmConnectionWatches()
			s.disconnect()
		}

		results[i] = s.probeEnd(failStart, textStart, rawStart, s.cases[first[i]:first[i+1]], i == len(probes)-1)
	}

	return results
}

// runProbe runs one probe's steps and scripts, mounted saying whether
// the run's shared exchange is mounted already, last whether this is the
// run's last probe. It returns whether the shared exchange is still
// mounted afterwards.
func (pr *ProbeRun) runProbe(s *Session, lp *LoadedProbe, bases []int, mounted, last bool) bool {
	ok := true

	// A probe's own exchange is mounted for it, and a shared one by the
	// first probe that runs.
	if !mounted && len(lp.Mount) > 0 {
		if ok = runList(s, lp.Mount) == goOn; ok {
			mounted = true
		}
	}

	if ok {
		ok = runList(s, lp.In) == goOn
	}

	switch {
	case ok:
		lp.runScripts(s, bases)
	case !s.stopped && !s.term.Ended() && s.ctx.Err() == nil:
		s.event("the probe's steps before its scripts failed, so its scripts don't run")
	}

	// Probe out, and the dismount after it, run however the scripts
	// ended, as CLEANUP does: under Options.Abort, the scripts' watches
	// dropped.
	s.ctx = s.abortContext()
	s.dropWatches()

	alive := func() bool { return !s.term.Ended() && s.ctx.Err() == nil && !s.halted }

	if s.halted && (len(lp.Out) > 0 || mounted) {
		s.event("the target has halted, so the probe's steps after its scripts don't run")
	}

	if len(lp.Out) > 0 && alive() {
		if runList(s, lp.Out) != goOn && alive() {
			s.event("the probe's steps after its scripts failed")
		}

		s.dropWatches()
	}

	// A shared exchange stays mounted for the next probe, unless this
	// probe is the last or the run is ending.
	ending := s.stopped || s.term.Ended() || s.halted
	if mounted && (!pr.Shared || last || ending) && alive() {
		if runList(s, lp.Dismount) != goOn && alive() {
			s.event("the exchange volume couldn't be dismounted")
		}

		mounted = false
		s.dropWatches()
	}

	return mounted
}

// runScripts runs a probe's scripts in turn, each followed by its
// CLEANUP, until the operator stops the run, the session ends, or the
// target halts (a connection's WATCH ... HALTED).
func (lp *LoadedProbe) runScripts(s *Session, bases []int) {
	for i, sc := range lp.Scripts {
		if s.ctx.Err() != nil || s.term.Ended() {
			return
		}

		if s.halted {
			s.event("the target has halted, so the script " + sc.Name + " doesn't run")

			continue
		}

		s.event("script " + sc.Name + " started")

		(&runner{sc: sc, s: s, caseBase: bases[i]}).all()

		// The CLEANUP runs under Options.Abort, as it does at a script's
		// end, and the next script under the run's own context again.
		ctx := s.ctx
		s.ctx = s.abortContext()
		s.dropWatches()

		s.cleanup(sc)

		s.ctx = ctx
	}
}

// probeEnd ends a probe's part of the session: its last events (the
// end, and its cases' counts), the capture flushed, and its Result, made
// of what the session gathered since failStart, textStart, and rawStart.
// last says it is the run's last probe, after which the session is
// finished.
func (s *Session) probeEnd(failStart, textStart, rawStart int, cases []CaseResult, last bool) *Result {
	s.Pump()

	if last && !s.capOn && s.capSkip > 0 {
		s.event(fmt.Sprintf("%d bytes of output left out", s.capSkip))
	}

	failures := slices.Clone(s.failures[failStart:])

	s.event(ProbeEndText(s.opts.Name, len(failures)))

	if counts := CaseCounts(cases); counts != "" {
		s.event(counts)
	}

	_ = s.capture.Flush()

	if last {
		s.finished = true
	}

	return &Result{
		Script:   s.opts.Name,
		Failures: failures,
		Cases:    slices.Clone(cases),
		Stopped:  s.stopped,
		Capture:  s.text.String()[textStart:],
		Output:   slices.Clone(s.raw[rawStart:]),
		Screen:   s.screen,
	}
}
