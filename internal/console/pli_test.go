package console

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vmserrors"
)

// The PLI command (docs/planning/PHASE-119 - PLI support.md, subtask 2),
// through DCL: it reads a PL/I source from the host or a volume and writes
// a MACRO file, its code with the source's lines as comments, which MACRO
// assembles without a message. The command's own cases are internal/dclcmd's
// pli_test.go; these are the grammar and the console's binding.

// pliSource is a small program.
const pliSource = "METRIC: PROCEDURE OPTIONS(MAIN);\n" +
	"    /* Convert a length */\n" +
	"    PUT SKIP LIST('Hello');\n" +
	"END METRIC;\n"

// checkPLIMACRO checks a MACRO file the PL/I compiler wrote and assembles
// it with MACRO, which must say nothing.
func checkPLIMACRO(t *testing.T, c *Console, buf interface {
	Reset()
	String() string
}, loc rms.FileLocation, module string,
) {
	t.Helper()

	lines := readMACRO(t, c, loc)
	if len(lines) == 0 || lines[0] != "\t.TITLE\t"+module {
		t.Fatalf("%s: first line %q, want .TITLE %s", loc.Name, lines[:min(1, len(lines))], module)
	}

	text := strings.Join(lines, "\n")
	for _, want := range []string{";    1  METRIC: PROCEDURE OPTIONS(MAIN);", ";    4  END METRIC;", "\t.END"} {
		if !strings.Contains(text, want) {
			t.Errorf("%s doesn't hold %q", loc.Name, want)
		}
	}

	buf.Reset()

	if err := c.cmd().Macro(dclcmd.MacroOptions{Source: loc.Name, SourceHost: loc.Host, NoObject: true}); err != nil {
		t.Errorf("MACRO of %s: %v", loc.Name, err)
	}

	if out := buf.String(); out != "" {
		t.Errorf("MACRO of %s said:\n%s", loc.Name, out)
	}
}

// TestDispatch_pli runs PLI through DCL: a volume source by its bare name,
// its object alone by default, /MACRO, /NOMACRO, /MACRO=, /OBJECT= and
// /NOOBJECT, + and /LIBRARY's grammar, a list with a failure in it, and
// $STATUS.
func TestDispatch_pli(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	d, c, buf := newCommandDispatcher(t)
	mountFreshContainer(t, c, "DUA0")

	if err := c.cmd().SetDefault("DUA0:[000000]"); err != nil {
		t.Fatal(err)
	}

	s := c.ContainerSession
	for _, name := range []string{"METRIC.PLI", "B.PLI"} {
		if _, err := s.CreateRecordFile(rms.FileLocation{Name: "DUA0:[000000]" + name}, rms.TextRecords, splitSource(pliSource)); err != nil {
			t.Fatal(err)
		}
	}

	// C.PLI is only a comment, to be joined to METRIC by +: a program is
	// one procedure (a second is NOTIMPL until Phase 125).
	if _, err := s.CreateRecordFile(rms.FileLocation{Name: "DUA0:[000000]C.PLI"}, rms.TextRecords, splitSource("/* The end. */\n")); err != nil {
		t.Fatal(err)
	}

	if err := d.Dispatch("PLI METRIC"); err != nil {
		t.Fatalf("PLI: %v", err)
	}

	if buf.Len() != 0 {
		t.Errorf("PLI said:\n%s", buf.String())
	}

	if status := c.Status() &^ stsInhibitMsg; status != 1 {
		t.Errorf("$STATUS after a clean compilation = %%X%08X, want SS$_NORMAL", status)
	}

	exists := func(name string) bool {
		_, _, err := s.ReadRecordFile(rms.FileLocation{Name: "DUA0:[000000]" + name}, rms.TextRecords)

		return err == nil
	}

	if !exists("METRIC.OBJ;1") || exists("METRIC.MAR") {
		t.Error("PLI didn't write METRIC.OBJ alone")
	}

	if err := d.Dispatch("PLI/MACRO METRIC"); err != nil {
		t.Fatalf("PLI/MACRO: %v", err)
	}

	if !exists("METRIC.OBJ;2") {
		t.Error("PLI/MACRO wrote no object")
	}

	checkPLIMACRO(t, c, buf, rms.FileLocation{Name: "DUA0:[000000]METRIC.MAR;1"}, "METRIC")

	if err := d.Dispatch("PLI/NOMACRO/NOOBJECT METRIC"); err != nil {
		t.Fatalf("PLI/NOMACRO/NOOBJECT: %v", err)
	}

	if exists("METRIC.MAR;2") || exists("METRIC.OBJ;4") {
		t.Error("/NOMACRO/NOOBJECT wrote a file")
	}

	if err := d.Dispatch("PLI/OBJECT=OTHER METRIC"); err != nil {
		t.Fatalf("PLI/OBJECT=OTHER: %v", err)
	}

	if !exists("OTHER.OBJ;1") || exists("METRIC.OBJ;4") {
		t.Error("/OBJECT=OTHER didn't write OTHER.OBJ")
	}

	// /LIST and /SHOW (Phase 132's subtask 4): the listing beside the
	// source, the statistics in it; /NOLIST none.
	if err := d.Dispatch("PLI/LIST/SHOW=(STAT,NOSOURCE)/NOOBJECT METRIC"); err != nil {
		t.Fatalf("PLI/LIST/SHOW: %v", err)
	}

	if text := strings.Join(readMACRO(t, c, rms.FileLocation{Name: "DUA0:[000000]METRIC.LIS;1"}), "\n"); !strings.Contains(text, "COMPILER STATISTICS") ||
		strings.Contains(text, "PROCEDURE") {
		t.Errorf("METRIC.LIS is\n%s", text)
	}

	if err := d.Dispatch("PLI/CROSS_REFERENCE/NOOBJECT METRIC"); err != nil {
		t.Fatalf("PLI/CROSS_REFERENCE: %v", err)
	}

	if text := strings.Join(readMACRO(t, c, rms.FileLocation{Name: "DUA0:[000000]METRIC.LIS;2"}), "\n"); !strings.Contains(text, "PROCEDURE DEFINITION MAP") {
		t.Errorf("PLI/CROSS_REFERENCE's METRIC.LIS is\n%s", text)
	}

	if err := d.Dispatch("PLI/NOLIST/NOOBJECT METRIC"); err != nil {
		t.Fatalf("PLI/NOLIST: %v", err)
	}

	if exists("METRIC.LIS;3") {
		t.Error("/NOLIST wrote a listing")
	}

	hostMAR := filepath.Join(t.TempDir(), "metric.mar")
	if err := d.Dispatch(`PLI METRIC+C/MACRO="` + hostMAR + `"`); err != nil {
		t.Fatalf("PLI A+C/MACRO=: %v", err)
	}

	checkPLIMACRO(t, c, buf, rms.FileLocation{Host: true, Name: hostMAR}, "METRIC")

	if text := strings.Join(readMACRO(t, c, rms.FileLocation{Host: true, Name: hostMAR}), "\n"); !strings.Contains(text, "; and DUA0:[000000]C.PLI;1") {
		t.Errorf("A+C's MACRO file doesn't name C:\n%s", text)
	}

	// A list with a missing file in it: its failure shown, the others
	// compiled, $STATUS the failure's.
	buf.Reset()

	if err := d.Dispatch("PLI/MACRO METRIC,NONE,B"); err != nil {
		t.Fatalf("PLI of a list: %v", err)
	}

	if !strings.Contains(buf.String(), "NONE.PLI") || strings.Count(buf.String(), "%") != 1 {
		t.Errorf("the list's output = %q, want the one failure", buf.String())
	}

	checkPLIMACRO(t, c, buf, rms.FileLocation{Name: "DUA0:[000000]B.MAR;1"}, "B")

	if status := c.Status(); status&stsInhibitMsg == 0 || status&^stsInhibitMsg == 1 {
		t.Errorf("$STATUS after the list = %%X%08X, want the failure's", status)
	}

	// /VARIANT: an unquoted value in capitals, a quoted one as typed, none
	// the empty string; VARIANT() returns it (Phase 122's subtask 8).
	if _, err := s.CreateRecordFile(rms.FileLocation{Name: "DUA0:[000000]V.PLI"}, rms.TextRecords,
		splitSource("%WARN 'V=' || VARIANT();\n"+pliSource)); err != nil {
		t.Fatal(err)
	}

	for command, want := range map[string]string{
		"PLI/NOMACRO V/VARIANT=special":   "%PLIG-W-USERDIAG, V=SPECIAL\n",
		`PLI/NOMACRO V/VARIANT="special"`: "%PLIG-W-USERDIAG, V=special\n",
		"PLI/NOMACRO V/VARIANT":           "%PLIG-W-USERDIAG, V=\n",
		"PLI/NOMACRO V":                   "%PLIG-W-USERDIAG, V=\n",
	} {
		buf.Reset()

		if err := d.Dispatch(command); err != nil {
			t.Errorf("%s: %v", command, err)
		}

		if !strings.HasPrefix(buf.String(), want) {
			t.Errorf("%s said %q, want %q first", command, buf.String(), want)
		}
	}

	// /LIBRARY on a file that isn't a text library.
	buf.Reset()

	if err := d.Dispatch("PLI METRIC+B.PLI/LIBRARY"); !errors.Is(err, vmserrors.New(vmserrors.CLI_LIBRARY)) {
		t.Errorf("a source as a library: %v, want CLI_LIBRARY", err)
	}
}
