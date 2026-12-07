package sshline_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/sshline"
	"github.com/tucats/govax/internal/testproc"
)

// The load measurement (docs/planning/PHASE-151 - multiuser close-out.md,
// Decision D.4, subtask 7): eight users at SSH clients on the loopback,
// four of them running a CPU-bound image, four typing SHOW TIME now and
// then, each command timed on the host's clock from the Return sent to
// the prompt after it, as a person at a terminal would see it. The
// numbers depend on the host and on what else it is doing, so the test
// runs only when GOVAX_LOAD is set:
//
//	GOVAX_LOAD=1 go test ./internal/sshline -run TestLoad -v
//
// GOVAX_LOAD=idle is the baseline: the computing users build their
// image but don't run it.
//
// It fails only past five times the targets (loadMedian, loadWorst), so
// that a busy host doesn't fail it; the numbers it logs, and the
// method, are docs/PERFORMANCE.md's study.

// The targets: a short command's median and worst response times while
// four users compute (Decision D.4).
const (
	loadMedian = 100 * time.Millisecond
	loadWorst  = 250 * time.Millisecond
)

// loadCommands is how many commands each typing user types, and
// loadPause the range of the pause before each, as a person thinks.
// They type loadMix's commands in turn: one of DCL's own, one that
// reads the volume, and a small image, which must win the CPU from the
// computing users' images to run.
const (
	loadCommands = 30
	loadPauseMin = 200 * time.Millisecond
	loadPauseMax = 1200 * time.Millisecond
)

// loadAccounts are the six users besides ALICE and BOB (whom
// newSSHSystem adds): ALICE, BOB, CAROL, and DAVE compute; the rest
// type.
var loadAccounts = []corevms.UserAccount{
	{Name: "CAROL", UIC: 0o200<<16 | 0o3},
	{Name: "DAVE", UIC: 0o200<<16 | 0o4},
	{Name: "ERIN", UIC: 0o200<<16 | 0o5},
	{Name: "FRANK", UIC: 0o200<<16 | 0o6},
	{Name: "GRACE", UIC: 0o200<<16 | 0o7},
	{Name: "HEIDI", UIC: 0o200<<16 | 0o10},
}

var (
	loadComputing = []string{"ALICE", "BOB", "CAROL", "DAVE"}
	loadTyping    = []string{"ERIN", "FRANK", "GRACE", "HEIDI"}
	loadMix       = []string{"SHOW TIME", "DIRECTORY", "RUN HELLO"}
)

// loadHello is the typing users' small image.
var loadHello = []string{
	"        .TITLE  HELLO",
	"        .PSECT  DATA,NOEXE,WRT",
	"TEXT:   .ASCID  /HELLO/",
	"        .PSECT  CODE,EXE,NOWRT",
	"        .ENTRY  START,^M<>",
	"        PUSHAQ  TEXT",
	"        CALLS   #1,G^LIB$PUT_OUTPUT",
	"        RET",
	"        .END    START",
}

// loadSpin is the computing users' image: it says it has started, then
// counts down from a billion without a wait, longer than the
// measurement lasts.
var loadSpin = []string{
	"        .TITLE  LSPIN",
	"        .PSECT  DATA,NOEXE,WRT",
	"STARTED:",
	"        .ASCID  /LSPIN STARTED/",
	"        .PSECT  CODE,EXE,NOWRT",
	"        .ENTRY  START,^M<R2>",
	"        PUSHAQ  STARTED",
	"        CALLS   #1,G^LIB$PUT_OUTPUT",
	"        MOVL    #1000000000,R2",
	"10$:    SOBGTR  R2,10$",
	"        MOVL    #1,R0",
	"        RET",
	"        .END    START",
}

func TestLoad(t *testing.T) {
	if os.Getenv("GOVAX_LOAD") == "" {
		t.Skip("set GOVAX_LOAD=1 to measure response times under load")
	}

	if testproc.Isolate(t) {
		return
	}

	// The host's clock drives the interval timer, as at an interactive
	// multiuser govax.
	ss := newSSHSystem(t, multitest.Options{
		Homes:    true,
		Accounts: loadAccounts,
		Limit:    10,
		Budget:   5 * time.Minute,
		Settings: map[string]string{"vax.hardware.clock": "true"},
	}, sshline.Config{})

	for _, name := range loadComputing {
		ss.sys.WriteFile("DUA1:["+name+"]LSPIN.MAR", loadSpin...)
	}

	for _, name := range loadTyping {
		ss.sys.WriteFile("DUA1:["+name+"]HELLO.MAR", loadHello...)
	}

	users := map[string]*scripted{}

	for _, name := range append(slices.Clone(loadComputing), loadTyping...) {
		users[name] = &scripted{c: ss.login(strings.ToLower(name))}
	}

	idle := os.Getenv("GOVAX_LOAD") == "idle"

	for _, name := range loadComputing {
		users[name].lines = []string{"MACRO LSPIN", "LINK LSPIN", "RUN LSPIN"}
		if idle {
			users[name].lines = users[name].lines[:2]
		}
	}

	for _, name := range loadTyping {
		users[name].lines = []string{"MACRO HELLO", "LINK HELLO"}
	}

	// Once the four images run, each typing user types on a goroutine of
	// its own, as a client would, and times each command.
	var (
		mu    sync.Mutex
		times = map[string][]time.Duration{}
		wg    sync.WaitGroup
		fail  error
	)

	started, finished := false, make(chan struct{})

	typist := func(c *client, seed uint64) {
		defer wg.Done()

		r := rand.New(rand.NewPCG(seed, 151))

		for i := range loadCommands {
			command := loadMix[i%len(loadMix)]

			time.Sleep(loadPauseMin + time.Duration(r.Int64N(int64(loadPauseMax-loadPauseMin))))

			mark := len(c.text())
			sent := time.Now()

			if _, err := c.in.Write([]byte(command + "\r")); err != nil {
				mu.Lock()
				fail = err
				mu.Unlock()

				return
			}

			for {
				text := c.text()
				if len(text) > mark && strings.HasSuffix(text, "$ ") && strings.Contains(text[mark:], "\n") {
					break
				}

				if time.Since(sent) > time.Minute {
					mu.Lock()
					fail = fmt.Errorf("no prompt a minute after %s:\n%s", command, text[mark:])
					mu.Unlock()

					return
				}

				time.Sleep(200 * time.Microsecond)
			}

			mu.Lock()
			times[command] = append(times[command], time.Since(sent))
			mu.Unlock()
		}
	}

	// ready reports whether the four images run and the typing users wait
	// at their prompts, their images built.
	ready := func() bool {
		for _, name := range loadComputing {
			if !idle && !strings.Contains(users[name].c.text(), "LSPIN STARTED") {
				return false
			}
		}

		for _, name := range loadTyping {
			if u := users[name]; len(u.lines) > 0 || !u.atNewPrompt() {
				return false
			}
		}

		return true
	}

	var measured time.Duration

	begun := time.Time{}
	engine := ss.sys.C.Engine

	var first, last int

	err := ss.sys.RunUntil(func() bool {
		if !started {
			for _, u := range users {
				u.step(t)
			}
		}

		if !started && ready() {
			started = true
			begun = time.Now()
			first = engine.InstructionCount()

			for i, name := range loadTyping {
				wg.Add(1)

				go typist(users[name].c, uint64(i))
			}

			go func() {
				wg.Wait()
				close(finished)
			}()
		}

		select {
		case <-finished:
			measured = time.Since(begun)
			last = engine.InstructionCount()

			return true
		default:
			return false
		}
	})
	if err != nil {
		t.Fatal(err)
	}

	if fail != nil {
		t.Fatal(fail)
	}

	// Every computing image still ran: the load lasted the measurement.
	for _, name := range loadComputing {
		if text := users[name].c.text(); !idle && strings.HasSuffix(text, "$ ") {
			t.Errorf("%s's image ended before the measurement did:\n%s", name, text)
		}
	}

	all := []time.Duration{}

	computing := len(loadComputing)
	if idle {
		computing = 0
	}

	for _, command := range loadMix {
		median, p95, worst := loadSummary(times[command])
		t.Logf("%-9s %3d: median %s, 95th percentile %s, worst %s", command, len(times[command]), median, p95, worst)

		all = append(all, times[command]...)
	}

	median, p95, worst := loadSummary(all)
	t.Logf("all       %3d: median %s, 95th percentile %s, worst %s, in %s with %d users computing",
		len(all), median, p95, worst, measured.Round(time.Millisecond), computing)
	t.Logf("the machine ran %.1f million instructions a second meanwhile", float64(last-first)/measured.Seconds()/1e6)
	t.Logf("targets: median %s, worst %s; fails past five times either", loadMedian, loadWorst)

	if median > 5*loadMedian {
		t.Errorf("median %s, past five times the target, %s", median, loadMedian)
	}

	if worst > 5*loadWorst {
		t.Errorf("worst %s, past five times the target, %s", worst, loadWorst)
	}
}

// loadSummary sorts times and returns their median, 95th percentile,
// and worst, each to a tenth of a millisecond.
func loadSummary(times []time.Duration) (median, p95, worst time.Duration) {
	slices.Sort(times)

	n := len(times)
	if n == 0 {
		return 0, 0, 0
	}

	r := func(d time.Duration) time.Duration { return d.Round(100 * time.Microsecond) }

	return r(times[n/2]), r(times[n*95/100]), r(times[n-1])
}
