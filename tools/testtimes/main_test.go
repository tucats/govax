package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// events is a small run in test2json's form: a package with a test that has
// two subtests (one slow), a slow test that failed, a fast skipped one, a test
// that never ended, the package's own events, and a line that isn't JSON.
const events = `{"Action":"start","Package":"example/p"}
{"Action":"run","Package":"example/p","Test":"TestShards"}
{"Action":"run","Package":"example/p","Test":"TestShards/a"}
{"Action":"run","Package":"example/p","Test":"TestShards/b"}
{"Action":"output","Package":"example/p","Test":"TestShards/a","Output":"=== RUN   TestShards/a\n"}
{"Action":"pass","Package":"example/p","Test":"TestShards/a","Elapsed":3.5}
{"Action":"pass","Package":"example/p","Test":"TestShards/b","Elapsed":41.25}
{"Action":"pass","Package":"example/p","Test":"TestShards","Elapsed":44.8}
{"Action":"run","Package":"example/p","Test":"TestSlow"}
{"Action":"fail","Package":"example/p","Test":"TestSlow","Elapsed":31}
{"Action":"run","Package":"example/p","Test":"TestQuick"}
{"Action":"skip","Package":"example/p","Test":"TestQuick","Elapsed":0}
{"Action":"run","Package":"example/p","Test":"TestHung"}
FAIL	example/p	600.0s
{"Action":"fail","Package":"example/p","Elapsed":600}
`

func TestRead(t *testing.T) {
	t.Parallel()

	s, err := read(strings.NewReader(events))
	if err != nil {
		t.Fatal(err)
	}

	if s.Skipped != 1 {
		t.Errorf("skipped %d lines, want 1", s.Skipped)
	}

	want := []result{
		{key{"example/p", "TestShards"}, "pass", 44800 * time.Millisecond, true},
		{key{"example/p", "TestShards/a"}, "pass", 3500 * time.Millisecond, false},
		{key{"example/p", "TestShards/b"}, "pass", 41250 * time.Millisecond, false},
		{key{"example/p", "TestSlow"}, "fail", 31 * time.Second, false},
		{key{"example/p", "TestQuick"}, "skip", 0, false},
		{key{"example/p", "TestHung"}, "", 0, false},
	}

	if len(s.Results) != len(want) {
		t.Fatalf("got %d results, want %d: %+v", len(s.Results), len(want), s.Results)
	}

	for i, w := range want {
		if s.Results[i] != w {
			t.Errorf("result %d is %+v, want %+v", i, s.Results[i], w)
		}
	}
}

// A subtest's run event marks every level above it a parent, even a level whose
// own run event never came.
func TestParentsWithoutEvents(t *testing.T) {
	t.Parallel()

	s, err := read(strings.NewReader(
		`{"Action":"run","Package":"p","Test":"A/B/C"}` + "\n" +
			`{"Action":"pass","Package":"p","Test":"A/B/C","Elapsed":1}` + "\n"))
	if err != nil {
		t.Fatal(err)
	}

	parents := map[string]bool{}
	for _, r := range s.Results {
		parents[r.Test] = r.Parent
	}

	if !parents["A"] || !parents["A/B"] || parents["A/B/C"] {
		t.Errorf("parents are %v, want A and A/B only", parents)
	}
}

func TestJudge(t *testing.T) {
	t.Parallel()

	s, err := read(strings.NewReader(events))
	if err != nil {
		t.Fatal(err)
	}

	rep := judge(s, options{Limit: 30 * time.Second})

	if names := testNames(rep.Over); names != "TestShards/b TestSlow" {
		t.Errorf("over the limit: %s", names)
	}

	if names := testNames(rep.Unfinished); names != "TestHung" {
		t.Errorf("unfinished: %s", names)
	}

	// Four leaves ended: TestShards/a, TestShards/b, TestSlow, TestQuick.
	if rep.Judged != 4 {
		t.Errorf("judged %d tests, want 4", rep.Judged)
	}

	// With -parents, TestShards itself is judged, and is the slowest.
	rep = judge(s, options{Limit: 30 * time.Second, Parents: true})
	if names := testNames(rep.Over); names != "TestShards TestShards/b TestSlow" {
		t.Errorf("over the limit with parents: %s", names)
	}

	// A limit of 0 lists every test that took any time at all.
	rep = judge(s, options{})
	if names := testNames(rep.Over); names != "TestShards/b TestSlow TestShards/a" {
		t.Errorf("over no limit: %s", names)
	}
}

func testNames(rs []result) string {
	var names []string
	for _, r := range rs {
		names = append(names, r.Test)
	}

	return strings.Join(names, " ")
}

func TestRunReport(t *testing.T) {
	t.Parallel()

	var out, errs bytes.Buffer

	status := run(nil, strings.NewReader(events), &out, &errs)
	if status != 0 {
		t.Errorf("status %d, want 0; stderr: %s", status, errs.String())
	}

	want := `Tests over 30s, slowest first:
     41.25s  example/p  TestShards/b
     31.00s  example/p  TestSlow  (fail)

Tests that started and never ended:
  example/p  TestHung

2 of 4 tests over 30s; 1 never ended; 1 lines weren't test events.
`
	if out.String() != want {
		t.Errorf("report:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestRunTop(t *testing.T) {
	t.Parallel()

	var out, errs bytes.Buffer

	run([]string{"-limit", "1s", "-top", "1"}, strings.NewReader(events), &out, &errs)

	if !strings.Contains(out.String(), "TestShards/b\n  ... and 2 more\n") {
		t.Errorf("report:\n%s", out.String())
	}
}

func TestRunFail(t *testing.T) {
	t.Parallel()

	var out, errs bytes.Buffer

	if status := run([]string{"-fail"}, strings.NewReader(events), &out, &errs); status != 1 {
		t.Errorf("-fail over the limit: status %d, want 1", status)
	}

	// Nothing over a long limit, and nothing unfinished: status 0.
	quick := `{"Action":"run","Package":"p","Test":"T"}` + "\n" +
		`{"Action":"pass","Package":"p","Test":"T","Elapsed":2}` + "\n"
	out.Reset()

	if status := run([]string{"-fail"}, strings.NewReader(quick), &out, &errs); status != 0 {
		t.Errorf("-fail under the limit: status %d, want 0", status)
	}

	if out.String() != "0 of 1 tests over 30s.\n" {
		t.Errorf("report: %q", out.String())
	}
}

// Files named on the command line are read one after another, each on its own,
// so a file whose last line has no newline doesn't run into the next.
func TestRunFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	first := filepath.Join(dir, "first.json")
	second := filepath.Join(dir, "second.json")

	if err := os.WriteFile(first, []byte(`{"Action":"pass","Package":"p","Test":"A","Elapsed":40}`), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(second, []byte(`{"Action":"pass","Package":"p","Test":"B","Elapsed":50}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out, errs bytes.Buffer

	run([]string{first, second}, strings.NewReader(""), &out, &errs)

	if !strings.Contains(out.String(), "2 of 2 tests over 30s.") {
		t.Errorf("report:\n%s", out.String())
	}

	if status := run([]string{filepath.Join(dir, "missing.json")}, nil, &out, &errs); status != 2 {
		t.Errorf("a missing file: status %d, want 2", status)
	}
}

func TestRunUsage(t *testing.T) {
	t.Parallel()

	var out, errs bytes.Buffer

	if status := run([]string{"-limit", "soon"}, nil, &out, &errs); status != 2 {
		t.Errorf("a bad flag: status %d, want 2", status)
	}

	if !strings.Contains(errs.String(), "usage: testtimes") {
		t.Errorf("stderr: %s", errs.String())
	}
}
