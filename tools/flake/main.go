//go:build unix

// Command flake runs one test many times under stress, to reproduce a
// failure that only a loaded host brings (docs/planning/PHASE-208 - flaky
// tests.md):
//
//	go run ./tools/flake -run '^TestName$' ./internal/webline
//
// It builds the package's test binary once and runs copies of it side by
// side (-p at a time, -n in all). Copies beyond the host's processors give
// load. With -stall, each copy and its child processes are also stopped
// (SIGSTOP) for that long at random moments and continued, as a busy host
// does to a process it has no processor for; with -hog, that many
// goroutines of flake's own spin beside them.
//
// It writes a line for each failure and a summary, and keeps every failed
// copy's output in a directory (-out). Its exit status is 1 if any failed.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

var (
	runPattern = flag.String("run", "", "the tests to run, as go test's -run")
	copies     = flag.Int("n", 100, "how many copies to run in all")
	parallel   = flag.Int("p", runtime.NumCPU(), "how many copies to run at once")
	stall      = flag.Duration("stall", 0, "stop each copy for up to this long, again and again")
	every      = flag.Duration("every", 200*time.Millisecond, "about how often a copy is stalled, with -stall")
	hogs       = flag.Int("hog", 0, "goroutines that spin beside the copies")
	limit      = flag.Duration("timeout", 5*time.Minute, "how long one copy may take")
	race       = flag.Bool("race", false, "build with the race detector")
	outDir     = flag.String("out", "", "where failures' output goes (default a new temporary directory)")
	procs      = flag.Int("procs", 0, "GOMAXPROCS for each copy (default the host's)")
	first      = flag.Bool("first", false, "stop at the first failure")
)

func main() {
	flag.Parse()

	if flag.NArg() != 1 || *runPattern == "" {
		fmt.Fprintln(os.Stderr, "usage: flake -run PATTERN [options] PACKAGE")
		flag.PrintDefaults()
		os.Exit(2)
	}

	failed, err := stress(flag.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "flake:", err)
		os.Exit(2)
	}

	if failed > 0 {
		os.Exit(1)
	}
}

// stress builds pkg's test binary, runs its copies, and returns how many
// failed.
func stress(pkg string) (int, error) {
	dir, err := exec.Command("go", "list", "-f", "{{.Dir}}", pkg).Output()
	if err != nil {
		return 0, fmt.Errorf("go list %s: %w", pkg, err)
	}

	if *outDir == "" {
		if *outDir, err = os.MkdirTemp("", "flake-"); err != nil {
			return 0, err
		}
	} else if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return 0, err
	}

	binary, err := filepath.Abs(filepath.Join(*outDir, "test.bin"))
	if err != nil {
		return 0, err
	}

	args := []string{"test", "-c", "-o", binary}
	if *race {
		args = append(args, "-race")
	}

	build := exec.Command("go", append(args, pkg)...)
	build.Stderr = os.Stderr

	if err := build.Run(); err != nil {
		return 0, fmt.Errorf("building the tests: %w", err)
	}

	for range *hogs {
		go func() {
			// A hog's whole purpose is to take a processor.
			for { //nolint:staticcheck // SA5002: the loop is meant to spin
			}
		}()
	}

	var (
		mu               sync.Mutex
		ran, failures    int
		longest          time.Duration
		wg               sync.WaitGroup
		ctx, stopRunning = context.WithCancel(context.Background())
		slots            = make(chan struct{}, *parallel)
	)
	defer stopRunning()

	start := time.Now()

	for i := range *copies {
		slots <- struct{}{}

		if ctx.Err() != nil {
			break
		}

		wg.Go(func() {
			defer func() { <-slots }()

			output, took, err := runCopy(ctx, binary, strings.TrimSpace(string(dir)))

			mu.Lock()
			defer mu.Unlock()

			// A copy ended because another failed (-first) says nothing.
			if ctx.Err() != nil {
				return
			}

			ran++
			longest = max(longest, took)

			if err == nil {
				return
			}

			failures++

			file := filepath.Join(*outDir, fmt.Sprintf("fail-%04d.log", i))
			_ = os.WriteFile(file, output, 0o644)
			fmt.Printf("%s after %v: %v: %s\n", file, took.Round(time.Millisecond), err, failure(output))

			if *first {
				stopRunning()
			}
		})
	}

	wg.Wait()
	fmt.Printf("%d run, %d failed, the longest %v, %v in all\n",
		ran, failures, longest.Round(time.Millisecond), time.Since(start).Round(time.Second))

	return failures, nil
}

// runCopy runs the test binary once in its package's directory, in a
// process group of its own so that stalls and the kill at the time limit
// reach the processes it starts.
func runCopy(ctx context.Context, binary, dir string) ([]byte, time.Duration, error) {
	var output bytes.Buffer

	cmd := exec.Command(binary, "-test.run", *runPattern, "-test.count=1", "-test.v")
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = &output, &output
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// A child that outlives the test must not hold the copy open.
	cmd.WaitDelay = 5 * time.Second

	if *procs > 0 {
		cmd.Env = append(os.Environ(), fmt.Sprintf("GOMAXPROCS=%d", *procs))
	}

	start := time.Now()

	if err := cmd.Start(); err != nil {
		return nil, 0, err
	}

	group := -cmd.Process.Pid
	done := make(chan error, 1)

	go func() { done <- cmd.Wait() }()

	over := time.After(*limit)

	for {
		var next <-chan time.Time
		if *stall > 0 {
			next = time.After(rand.N(2 * *every))
		}

		select {
		case err := <-done:
			if err == nil && !bytes.Contains(output.Bytes(), []byte("--- PASS")) {
				err = errors.New("no test ran, or it was skipped")
			}

			return output.Bytes(), time.Since(start), err

		case <-next:
			_ = syscall.Kill(group, syscall.SIGSTOP)
			time.Sleep(rand.N(*stall))
			_ = syscall.Kill(group, syscall.SIGCONT)

		case <-ctx.Done():
			_ = syscall.Kill(group, syscall.SIGKILL)

			return nil, time.Since(start), <-done

		case <-over:
			// The goroutines' stacks first, then the end of it.
			_ = syscall.Kill(cmd.Process.Pid, syscall.SIGQUIT)
			time.Sleep(time.Second)
			_ = syscall.Kill(group, syscall.SIGKILL)
			<-done

			return output.Bytes(), time.Since(start), fmt.Errorf("not done in %v", *limit)
		}
	}
}

// message matches a line of a test's log, a panic, or the race
// detector's report.
var message = regexp.MustCompile(`(?m)^\s+\w+_test\.go:\d+: .*$|^panic: .*$|^WARNING: DATA RACE$`)

// failedTest matches the line that names a failed test.
var failedTest = regexp.MustCompile(`(?m)^\s*--- FAIL: (\S+)`)

// failure is what a failed copy's output says went wrong: the failed
// test's name and the last message logged before the line that names it
// (a test's log is written just above that line), or with no such line
// the first message of all (a panic, a race).
func failure(output []byte) string {
	text, name := output, ""

	if at := failedTest.FindSubmatchIndex(output); at != nil {
		text, name = output[:at[0]], string(output[at[2]:at[3]])+": "
	}

	var m []byte

	if all := message.FindAll(text, -1); len(all) > 0 {
		m = all[0]

		if name != "" {
			m = all[len(all)-1]
		}
	}

	if len(m) > 300 {
		m = m[:300]
	}

	return name + string(bytes.TrimSpace(m))
}
