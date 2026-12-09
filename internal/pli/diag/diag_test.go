package diag

import (
	"strings"
	"testing"
)

// TestMessageString checks the printed form: the VMS-style first line,
// where the message is, the quoted line, and the pointer.
func TestMessageString(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		m    Message
		want string
	}{
		{
			"with a column",
			Message{Error, "NOTIMPL", "the GET statement is not implemented",
				Position{File: "DUA1:[WORK]METRIC.PLI;1", Line: 14, Column: 9, Text: "        GET LIST(N);"}},
			"%PLIG-E-NOTIMPL, the GET statement is not implemented\n" +
				"  at line 14 of DUA1:[WORK]METRIC.PLI;1\n" +
				"          GET LIST(N);\n" +
				"          ^",
		},
		{
			"a whole line",
			Message{Warning, "X", "text", Position{File: "a.pli", Line: 2, Text: "  X = 1;"}},
			"%PLIG-W-X, text\n  at line 2 of a.pli\n    X = 1;",
		},
		{
			"a whole file",
			Message{Fatal, "X", "text", Position{File: "a.pli"}},
			"%PLIG-F-X, text\n  in a.pli",
		},
		{
			"a host file, named in quotes",
			Message{Error, "X", "text", Position{File: "/u/a.pli", Shown: `"/u/a.pli"`, Line: 2}},
			"%PLIG-E-X, text\n  at line 2 of \"/u/a.pli\"",
		},
		{
			"a host file as a whole",
			Message{Fatal, "X", "text", Position{File: "/u/a.pli", Shown: `"/u/a.pli"`}},
			"%PLIG-F-X, text\n  in \"/u/a.pli\"",
		},
		{
			"nowhere",
			Message{Informational, "X", "text", Position{}},
			"%PLIG-I-X, text",
		},
	}

	for _, tc := range cases {
		if got := tc.m.String(); got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

// TestPointerKeepsTabs checks that the pointer copies the source line's
// tabs, so it lines up under the column however a terminal expands tabs.
func TestPointerKeepsTabs(t *testing.T) {
	t.Parallel()

	if got := pointer("\tX\t= 1;", 4); got != "\t \t^" {
		t.Errorf("pointer = %q", got)
	}

	if got := pointer("X", 1); got != "^" {
		t.Errorf("pointer at column 1 = %q", got)
	}

	// A column past the end of the line (an error at its end) still gets
	// a pointer.
	if got := pointer("AB", 4); got != "   ^" {
		t.Errorf("pointer past the end = %q", got)
	}
}

// TestListSeverities checks the List's counts, its worst severity, when a
// compilation has failed, and the summary.
func TestListSeverities(t *testing.T) {
	t.Parallel()

	var l List

	if _, reported := l.Worst(); reported || l.Failed() {
		t.Error("an empty List has a worst severity, or failed")
	}

	if _, ok := l.Summary(); ok {
		t.Error("an empty List has a summary")
	}

	m := l.Report("NOTIMPL", Position{}, "the GET statement")
	if m.Text != "the GET statement is not implemented" || m.Severity != Error {
		t.Errorf("Report = %+v", m)
	}

	if worst, _ := l.Worst(); worst != Error || !l.Failed() {
		t.Errorf("after an error: worst %v, failed %v", worst, l.Failed())
	}

	l.Report("SUMMARY", Position{}, 0, 0, 0) // an informational message, as any other

	summary, ok := l.Summary()
	if !ok {
		t.Fatal("no summary after messages")
	}

	want := "%PLIG-I-SUMMARY, Completed with 1 error(s), 0 warning(s), 1 informational message(s)"
	if got := summary.String(); got != want {
		t.Errorf("summary:\n got %q\nwant %q", got, want)
	}

	if l.Count(Error) != 1 || l.Count(Informational) != 1 || len(l.Messages()) != 2 {
		t.Errorf("counts: %d errors, %d informational, %d messages", l.Count(Error), l.Count(Informational), len(l.Messages()))
	}
}

// TestReportUnknownPanics checks that naming a message the table lacks is
// caught as the compiler's own mistake.
func TestReportUnknownPanics(t *testing.T) {
	t.Parallel()

	defer func() {
		if recover() == nil {
			t.Error("Report of an unknown message didn't panic")
		}
	}()

	var l List
	l.Report("NO_SUCH_MESSAGE", Position{})
}

// TestTable checks every entry of the real table: an identifier of
// capitals and digits, as VMS's are, and lowercase text but SUMMARY's.
func TestTable(t *testing.T) {
	t.Parallel()

	for ident, k := range messages {
		if ident == "" || strings.Trim(ident, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") != "" {
			t.Errorf("identifier %q isn't capitals and digits", ident)
		}

		if k.Format == "" || (ident != "SUMMARY" && k.Format[0] >= 'A' && k.Format[0] <= 'Z') {
			t.Errorf("%s: text %q should start in lowercase", ident, k.Format)
		}

		if sev, ok := Known(ident); !ok || sev != k.Severity {
			t.Errorf("Known(%s) = %v, %v", ident, sev, ok)
		}
	}
}

// TestSeverityStatus checks the VMS severity codes.
func TestSeverityStatus(t *testing.T) {
	t.Parallel()

	want := map[Severity]uint32{Warning: 0, Error: 2, Informational: 3, Fatal: 4}
	for s, code := range want {
		if s.Status() != code {
			t.Errorf("%v.Status() = %d, want %d", s, s.Status(), code)
		}
	}
}

// TestReportAs checks a message whose severity its statement chooses: the
// user's own, USERDIAG, counted at that severity.
func TestReportAs(t *testing.T) {
	t.Parallel()

	var l List

	m := l.ReportAs(Warning, "USERDIAG", Position{}, "look out")
	if m.String() != "%PLIG-W-USERDIAG, look out" || l.Count(Warning) != 1 || l.Count(Informational) != 0 {
		t.Errorf("ReportAs: %s, %d warnings", m, l.Count(Warning))
	}

	l.ReportAs(Fatal, "USERDIAG", Position{}, "stop")

	if worst, _ := l.Worst(); worst != Fatal || !l.Failed() {
		t.Errorf("after a fatal USERDIAG: worst %v", worst)
	}
}

// TestErrorLimit checks List's Limit: at the limit's count of errors and
// warnings ERRLIMIT is recorded, then nothing more; informational
// messages don't count.
func TestErrorLimit(t *testing.T) {
	t.Parallel()

	l := List{Limit: 2}
	l.Report("SUMMARY", Position{}, 0, 0, 0) // informational
	l.ReportAs(Warning, "USERDIAG", Position{}, "one")

	if l.Stopped() {
		t.Fatal("stopped after one warning")
	}

	l.ReportAs(Error, "USERDIAG", Position{}, "two")
	l.ReportAs(Error, "USERDIAG", Position{}, "three")

	got := l.Messages()
	if !l.Stopped() || len(got) != 4 || got[3].Ident != "ERRLIMIT" || got[3].Severity != Fatal {
		t.Errorf("messages %v, stopped %v", got, l.Stopped())
	}
}
