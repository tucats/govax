// Command testtimes reads the output of `go test -json` and lists the tests that
// ran longer than a limit, slowest first. It is the check behind the PL/I
// program's 30-second rule (docs/planning/PHASE-119 - PLI support.md, Decision
// 20): no single test or subtest should run longer than 30 seconds on the
// development machine, so that the suite stays quick when it runs in parallel.
//
//	go test -json -count=1 ./internal/pli/... | go run ./tools/testtimes
//	go run ./tools/testtimes -limit 10s -top 20 results.json
//	go run ./tools/testtimes -fail results.json   # exit 1 if any test is over
//
// Each line of `go test -json` is a JSON object (a test2json event) such as
//
//	{"Action":"pass","Package":"github.com/tucats/govax/internal/pli","Test":"TestCompile/empty","Elapsed":0.01}
//
// The events that matter here are "run", when a test starts, and "pass",
// "fail", and "skip", when it ends; an ending event carries the test's time in
// seconds. A subtest's name is its parent's, a slash, and its own.
//
// A test that has subtests is left out unless -parents is given: its time
// includes the time it spent waiting for its subtests, so it says nothing about
// any one piece of work. A test that started and never ended (the package timed
// out, or the test binary died) is listed apart, since its time is unknown;
// -fail counts it as over the limit.
//
// Lines that aren't JSON (a build failure printed by an older Go, say) are
// skipped and counted. Use -count=1 when the results matter: a cached package's
// events repeat the times of the run that was cached.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
)

// event is the part of a test2json event this tool reads. Fields the JSON
// doesn't have are left at their zero values.
type event struct {
	Action  string
	Package string
	Test    string
	Elapsed float64 // seconds; set on "pass", "fail", and "skip"
}

// key names one test: its package and its full name (with subtests' slashes).
type key struct {
	Package string
	Test    string
}

// result is what the events said about one test.
type result struct {
	key
	Action  string        // "pass", "fail", "skip", or "" if it never ended
	Elapsed time.Duration // its time, if it ended
	Parent  bool          // it has subtests
}

// summary is everything read from one run's events.
type summary struct {
	Results []result // in the order the tests started
	Skipped int      // lines that weren't JSON events
}

// read collects the tests from streams of test2json events, read one after
// another (each file named on the command line is a stream).
func read(streams ...io.Reader) (summary, error) {
	var s summary

	// index finds a test's place in s.Results, so a test seen again (its end
	// after its start) updates the same entry.
	index := map[key]int{}

	find := func(k key) *result {
		i, ok := index[k]
		if !ok {
			i = len(s.Results)
			index[k] = i
			s.Results = append(s.Results, result{key: k})
		}

		return &s.Results[i]
	}

	for _, stream := range streams {
		if err := readStream(stream, &s, find); err != nil {
			return s, err
		}
	}

	return s, nil
}

// readStream reads one stream's events into s, finding each test's entry with
// find.
func readStream(r io.Reader, s *summary, find func(key) *result) error {
	scanner := bufio.NewScanner(r)

	// A line of output from a test can be long; allow up to 16 MB per line
	// rather than bufio's default 64 KB.
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		var e event
		if !strings.HasPrefix(line, "{") || json.Unmarshal([]byte(line), &e) != nil {
			s.Skipped++

			continue
		}

		// Events without a test name are the package's own (its output and
		// its overall pass or fail); they name no test.
		if e.Test == "" {
			continue
		}

		switch e.Action {
		case "run":
			find(key{e.Package, e.Test})

			// Every test above this one has a subtest. Mark them all, in case
			// an event for a level in between never came.
			name := e.Test
			for {
				slash := strings.LastIndex(name, "/")
				if slash < 0 {
					break
				}

				name = name[:slash]
				find(key{e.Package, name}).Parent = true
			}

		case "pass", "fail", "skip":
			r := find(key{e.Package, e.Test})
			r.Action = e.Action
			r.Elapsed = time.Duration(e.Elapsed * float64(time.Second))
		}
	}

	return scanner.Err()
}

// options are the command line's choices.
type options struct {
	Limit   time.Duration // list tests that took longer than this
	Top     int           // list at most this many (0: all)
	Parents bool          // also judge tests that have subtests
}

// report is what one run's events come to under the options.
type report struct {
	Over       []result // tests over the limit, slowest first
	Unfinished []result // tests that started and never ended
	Judged     int      // tests judged against the limit
}

// judge picks out the tests over the limit and those that never ended.
func judge(s summary, o options) report {
	var rep report

	for _, r := range s.Results {
		if r.Parent && !o.Parents {
			continue
		}

		if r.Action == "" {
			rep.Unfinished = append(rep.Unfinished, r)

			continue
		}

		rep.Judged++

		if r.Elapsed > o.Limit {
			rep.Over = append(rep.Over, r)
		}
	}

	// Slowest first; ties by package and name, so the order is the same on
	// every run.
	sort.SliceStable(rep.Over, func(i, j int) bool {
		a, b := rep.Over[i], rep.Over[j]
		if a.Elapsed != b.Elapsed {
			return a.Elapsed > b.Elapsed
		}

		if a.Package != b.Package {
			return a.Package < b.Package
		}

		return a.Test < b.Test
	})

	return rep
}

// write prints a report.
func write(w io.Writer, s summary, rep report, o options) {
	what := "tests"
	if o.Parents {
		what = "tests (parents included)"
	}

	shown := rep.Over
	if o.Top > 0 && len(shown) > o.Top {
		shown = shown[:o.Top]
	}

	if len(shown) > 0 {
		fmt.Fprintf(w, "Tests over %v, slowest first:\n", o.Limit)

		for _, r := range shown {
			status := ""
			if r.Action != "pass" {
				status = "  (" + r.Action + ")"
			}

			fmt.Fprintf(w, "  %8.2fs  %s  %s%s\n", r.Elapsed.Seconds(), r.Package, r.Test, status)
		}

		if len(shown) < len(rep.Over) {
			fmt.Fprintf(w, "  ... and %d more\n", len(rep.Over)-len(shown))
		}

		fmt.Fprintln(w)
	}

	if len(rep.Unfinished) > 0 {
		fmt.Fprintln(w, "Tests that started and never ended:")

		for _, r := range rep.Unfinished {
			fmt.Fprintf(w, "  %s  %s\n", r.Package, r.Test)
		}

		fmt.Fprintln(w)
	}

	fmt.Fprintf(w, "%d of %d %s over %v", len(rep.Over), rep.Judged, what, o.Limit)

	if len(rep.Unfinished) > 0 {
		fmt.Fprintf(w, "; %d never ended", len(rep.Unfinished))
	}

	if s.Skipped > 0 {
		fmt.Fprintf(w, "; %d lines weren't test events", s.Skipped)
	}

	fmt.Fprintln(w, ".")
}

// failed says whether -fail should end with a nonzero status.
func (rep report) failed() bool {
	return len(rep.Over) > 0 || len(rep.Unfinished) > 0
}

// run is the command, apart from os.Exit, so tests can call it. It returns the
// exit status: 0, 1 if -fail found a test over the limit, 2 for a usage or read
// error.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("testtimes", flag.ContinueOnError)
	flags.SetOutput(stderr)

	var o options

	flags.DurationVar(&o.Limit, "limit", 30*time.Second, "list tests that ran longer than this")
	flags.IntVar(&o.Top, "top", 0, "list at most this many tests (0: all)")
	flags.BoolVar(&o.Parents, "parents", false, "also judge tests that have subtests")
	fail := flags.Bool("fail", false, "exit with status 1 if any test is over the limit or never ended")

	flags.Usage = func() {
		fmt.Fprintln(stderr, "usage: testtimes [-limit 30s] [-top n] [-parents] [-fail] [file ...]")
		fmt.Fprintln(stderr, "Reads `go test -json` output from the files, or standard input.")
		flags.PrintDefaults()
	}

	if err := flags.Parse(args); err != nil {
		return 2
	}

	// The input is every file named, one after another, or standard input.
	var readers []io.Reader

	for _, name := range flags.Args() {
		f, err := os.Open(name)
		if err != nil {
			fmt.Fprintln(stderr, "testtimes:", err)

			return 2
		}

		defer f.Close()

		readers = append(readers, f)
	}

	if len(readers) == 0 {
		readers = append(readers, stdin)
	}

	s, err := read(readers...)
	if err != nil {
		fmt.Fprintln(stderr, "testtimes:", err)

		return 2
	}

	rep := judge(s, o)
	write(stdout, s, rep, o)

	if *fail && rep.failed() {
		return 1
	}

	return 0
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
