package console

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmserrors"
)

// logicalDispatcher returns a dispatcher over the real console grammar and
// the buffer its console writes to.
func logicalDispatcher(t *testing.T) (*Dispatcher, *Console, *bytes.Buffer) {
	t.Helper()

	d, c := newTestDispatcher(t)
	buf := c.Out.(*bytes.Buffer)
	buf.Reset()

	return d, c, buf
}

// mustDispatch runs each line, failing t on the first error.
func mustDispatch(t *testing.T, d *Dispatcher, lines ...string) {
	t.Helper()

	for _, line := range lines {
		if err := d.Dispatch(line); err != nil {
			t.Fatalf("%s: %v", line, err)
		}
	}
}

// wantDispatchStatus runs line and fails t unless it returns code.
func wantDispatchStatus(t *testing.T, d *Dispatcher, line string, code uint32) {
	t.Helper()

	err := d.Dispatch(line)
	if !errors.Is(err, vmserrors.New(code)) {
		t.Errorf("%s: err = %v, want %v", line, err, vmserrors.New(code))
	}
}

// wantOutput runs line and compares everything it printed with want.
func wantOutput(t *testing.T, d *Dispatcher, buf *bytes.Buffer, line, want string) {
	t.Helper()

	buf.Reset()
	mustDispatch(t, d, line)

	if got := buf.String(); got != want {
		t.Errorf("%s: output\n%s\nwant\n%s", line, got, want)
	}
}

func translateOne(t *testing.T, c *Console, table, name string) *lnm.Entry {
	t.Helper()

	e, err := c.Logicals.Translate(table, name, lnm.User, 0)
	if err != nil {
		t.Fatalf("Translate(%s, %s): %v", table, name, err)
	}

	return e
}

func TestShowLogical_manualExamples(t *testing.T) {
	t.Parallel()
	d, _, buf := logicalDispatcher(t)

	wantOutput(t, d, buf, "SHOW LOGICAL SYS$INPUT",
		"   \"SYS$INPUT\" = \"_GOVAX$TTA0:\" (LNM$PROCESS_TABLE)\n")

	mustDispatch(t, d, "DEFINE/SYSTEM WORK4 $255$DUA17:", "DEFINE MYDISK WORK4")
	wantOutput(t, d, buf, "SHOW LOGICAL MYDISK",
		"   \"MYDISK\" = \"WORK4\" (LNM$PROCESS_TABLE)\n"+
			"1  \"WORK4\" = \"$255$DUA17:\" (LNM$SYSTEM_TABLE)\n")

	mustDispatch(t, d, "DEFINE GETTYSBURG [JONES.HISTORY], [JONES.WORKFILES]")
	wantOutput(t, d, buf, "SHOW LOGICAL GETTYSBURG",
		"   \"GETTYSBURG\" = \"[JONES.HISTORY]\" (LNM$PROCESS_TABLE)\n"+
			"\t= \"[JONES.WORKFILES]\"\n")

	wantOutput(t, d, buf, "SHOW LOGICAL/FULL SYS$ERROR",
		"   \"SYS$ERROR\" [exec] = \"_GOVAX$TTA0:\" [concealed,terminal] (LNM$PROCESS_TABLE)\n")

	wantOutput(t, d, buf, "SHOW LOGICAL NOSUCH",
		"%SHOW-S-NOTRAN, no translation for logical name NOSUCH\n")
}

// TestShowLogical_everyTable: a name defined in more than one table is
// shown from each, in search order, as VMS showed a process SYS$SHARE
// and then the system's (testdata/link68's log, R4).
func TestShowLogical_everyTable(t *testing.T) {
	t.Parallel()
	d, _, buf := logicalDispatcher(t)

	mustDispatch(t, d, "DEFINE/SYSTEM SHARED SYS$SYSROOT:[SYSLIB]", "DEFINE SHARED DUA1:[000000.SHRDIR],SYS$SYSROOT:[SYSLIB]")
	wantOutput(t, d, buf, "SHOW LOGICAL SHARED",
		"   \"SHARED\" = \"DUA1:[000000.SHRDIR]\" (LNM$PROCESS_TABLE)\n"+
			"\t= \"SYS$SYSROOT:[SYSLIB]\"\n"+
			"   \"SHARED\" = \"SYS$SYSROOT:[SYSLIB]\" (LNM$SYSTEM_TABLE)\n")
}

func TestShowLogical_iterationStops(t *testing.T) {
	t.Parallel()
	d, _, buf := logicalDispatcher(t)

	// A circular pair prints each name once. A TERMINAL equivalence
	// isn't followed, and a trailing colon is dropped before the next
	// lookup.
	mustDispatch(t, d, "DEFINE A B", "DEFINE B A:", "DEFINE/TRANS=TERMINAL T A")
	wantOutput(t, d, buf, "SHOW LOGICAL A",
		"   \"A\" = \"B\" (LNM$PROCESS_TABLE)\n"+
			"1  \"B\" = \"A:\" (LNM$PROCESS_TABLE)\n")
	wantOutput(t, d, buf, "SHOW LOGICAL T",
		"   \"T\" = \"A\" (LNM$PROCESS_TABLE)\n")
}

func TestShowLogical_tableListing(t *testing.T) {
	t.Parallel()
	d, _, buf := logicalDispatcher(t)

	mustDispatch(t, d, "DEFINE/USER_MODE SYS$OUTPUT X.LIS")
	wantOutput(t, d, buf, "SHOW LOGICAL/TABLE=LNM$PROCESS",
		"\n(LNM$PROCESS_TABLE)\n\n"+
			"  \"SYS$COMMAND\" = \"_GOVAX$TTA0:\"\n"+
			"  \"SYS$ERROR\" = \"_GOVAX$TTA0:\"\n"+
			"  \"SYS$INPUT\" = \"_GOVAX$TTA0:\"\n"+
			"  \"SYS$OUTPUT\" [user] = \"X.LIS\"\n"+
			"  \"SYS$OUTPUT\" [super] = \"_GOVAX$TTA0:\"\n"+
			"  \"SYS$OUTPUT\" [exec] = \"_GOVAX$TTA0:\"\n"+
			"  \"TT\" = \"TTA0:\"\n")

	// Wildcards list the matches under every searched table's header,
	// after a blank line; a header with no names under it has no blank
	// line after it (VMS 7.3, testdata/dcl50's R5).
	mustDispatch(t, d, "DEFINE/SYSTEM SYS$SYSDEVICE DUA0:")
	wantOutput(t, d, buf, "SHOW LOGICAL SYS$S*",
		"\n(LNM$PROCESS_TABLE)\n\n(LNM$JOB_80000100)\n\n(LNM$GROUP_000001)\n\n(LNM$SYSTEM_TABLE)\n\n"+
			"  \"SYS$SYSDEVICE\" = \"DUA0:\"\n")

	// /GROUP selects just the group table. A table with no names is
	// NOTRAN for "*", as VMS 7.1's SHOW LOGICAL/JOB wrote of an empty job
	// table (testdata/run174's L01).
	wantOutput(t, d, buf, "SHOW LOGICAL/GROUP",
		"\n(LNM$GROUP_000001)\n%SHOW-S-NOTRAN, no translation for logical name *\n")

	// A wildcard that matches no name lists the headers, then NOTRAN, as
	// VMS 7.1's SHOW LOGICAL/FULL SHUTDOWN$* did (testdata/fit184's S00),
	// the system and group tables' attributes saying which they are.
	wantOutput(t, d, buf, "SHOW LOGICAL/FULL/GROUP SHUTDOWN$*",
		"\n(LNM$GROUP_000001)\t[kernel]  [shareable,group]\n"+
			"\t\t\t[Protection=(RWCD,R,R,)]  [Owner=[1,*]]\n"+
			"%SHOW-S-NOTRAN, no translation for logical name SHUTDOWN$*\n")
	wantOutput(t, d, buf, "SHOW LOGICAL/FULL/SYSTEM SHUTDOWN$*",
		"\n(LNM$SYSTEM_TABLE)\t[kernel]  [shareable,system]\n"+
			"\t\t\t[Protection=(RWC,RWC,R,R)]  [Owner=[SYSTEM]]\n"+
			"%SHOW-S-NOTRAN, no translation for logical name SHUTDOWN$*\n")

	// A directory lists its table names.
	buf.Reset()
	mustDispatch(t, d, "SHOW LOGICAL/TABLE=LNM$PROCESS_DIRECTORY")

	if !strings.Contains(buf.String(), "  \"LNM$PROCESS_TABLE\" [table] = \"\"\n") {
		t.Errorf("directory listing = %q", buf.String())
	}

	wantDispatchStatus(t, d, "SHOW LOGICAL/TABLE=NOSUCH", vmserrors.SS_NOLOGTAB)
}

func TestDefine_andAssign(t *testing.T) {
	t.Parallel()
	d, c, buf := logicalDispatcher(t)

	// DEFINE keeps a trailing colon on the name; ASSIGN removes one.
	mustDispatch(t, d, "DEFINE DISK: DUA1:", "ASSIGN DUA2:, DUA3: DISK:")

	if e := translateOne(t, c, "LNM$PROCESS", "DISK:"); e.Equivalences[0].Value != "DUA1:" {
		t.Errorf("DISK: = %+v", e.Equivalences)
	}

	if e := translateOne(t, c, "LNM$PROCESS", "DISK"); len(e.Equivalences) != 2 || e.Equivalences[1].Value != "DUA3:" {
		t.Errorf("DISK = %+v", e.Equivalences)
	}

	// Redefining at the same mode reports the supersede unless /NOLOG.
	buf.Reset()
	mustDispatch(t, d, "DEFINE DISK DUA4:")

	if got := buf.String(); got != "%DCL-I-SUPERSEDE, previous value of DISK has been superseded\n" {
		t.Errorf("supersede message = %q", got)
	}

	buf.Reset()
	mustDispatch(t, d, "DEFINE/NOLOG DISK DUA5:")

	if buf.Len() != 0 {
		t.Errorf("/NOLOG printed %q", buf.String())
	}

	// Quoted values keep their case; the table and mode qualifiers apply.
	mustDispatch(t, d, `DEFINE/SYSTEM/EXECUTIVE_MODE/TRANSLATION=(CONCEALED,TERMINAL) HOME "dua0:[Tom]"`)

	e := translateOne(t, c, "LNM$SYSTEM", "HOME")
	if e.Mode != lnm.Executive || e.Table.Name != lnm.SystemTableName ||
		e.Equivalences[0] != (lnm.Equivalence{Value: "dua0:[Tom]", Attrs: lnm.AttrConcealed | lnm.AttrTerminal}) {
		t.Errorf("HOME = %+v in %s at %s", e.Equivalences, e.Table.Name, e.Mode)
	}

	mustDispatch(t, d, "DEFINE/GROUP G X", "DEFINE/TABLE=LNM$GROUP_000001 H Y")

	for _, n := range []string{"G", "H"} {
		if e := translateOne(t, c, "LNM$FILE_DEV", n); e.Table.Name != "LNM$GROUP_000001" {
			t.Errorf("%s is in %s", n, e.Table.Name)
		}
	}

	wantDispatchStatus(t, d, "DEFINE/TABLE=NOSUCH X Y", vmserrors.SS_NOLOGTAB)

	// Several tables or modes: the last one typed counts, as VMS 7.1 took
	// them (testdata/dcl211's C04 to C08).
	mustDispatch(t, d, "DEFINE/PROCESS/JOB LAST1 A", "DEFINE/JOB/PROCESS LAST2 B", "DEFINE/TABLE=LNM$JOB/PROCESS LAST3 C",
		"DEFINE/USER_MODE/SUPERVISOR_MODE LAST4 D", "DEFINE/SUPERVISOR_MODE/USER_MODE LAST5 E")

	for name, want := range map[string]struct {
		table string
		mode  lnm.Mode
	}{
		"LAST1": {c.Logicals.JobTableName, lnm.Supervisor},
		"LAST2": {lnm.ProcessTableName, lnm.Supervisor},
		"LAST3": {lnm.ProcessTableName, lnm.Supervisor},
		"LAST4": {lnm.ProcessTableName, lnm.Supervisor},
		"LAST5": {lnm.ProcessTableName, lnm.User},
	} {
		if e := translateOne(t, c, "LNM$FILE_DEV", name); e.Table.Name != want.table || e.Mode != want.mode {
			t.Errorf("%s is in %s at %s, want %s at %s", name, e.Table.Name, e.Mode, want.table, want.mode)
		}
	}

	mustDispatch(t, d, "DEFINE/JOB LAST2 B2", "DEASSIGN/PROCESS/JOB LAST2")

	if e := translateOne(t, c, "LNM$FILE_DEV", "LAST2"); e.Table.Name != lnm.ProcessTableName {
		t.Errorf("after DEASSIGN/PROCESS/JOB, LAST2 is in %s, want the process table's left", e.Table.Name)
	}

	// DEFINE/DEVICE still reaches its own syntax.
	mustDispatch(t, d, "DEFINE/DEVICE DKA9")

	if _, ok := c.Devices.Find("DKA9"); !ok {
		t.Error("DEFINE/DEVICE DKA9 didn't define the device")
	}
}

func TestDeassign(t *testing.T) {
	t.Parallel()
	d, c, _ := logicalDispatcher(t)

	mustDispatch(t, d, "DEFINE DISK DUA1:", "DEFINE WORK DUA2:", "DEFINE/SYSTEM SYSWORK DUA3:")

	// DEASSIGN removes one trailing colon, as ASSIGN does.
	mustDispatch(t, d, "DEASSIGN DISK:")

	if _, err := c.Logicals.Translate("LNM$PROCESS", "DISK", lnm.User, 0); err == nil {
		t.Error("DISK survived DEASSIGN DISK:")
	}

	wantDispatchStatus(t, d, "DEASSIGN DISK", vmserrors.SS_NOLOGNAM)

	// Process-permanent names are executive mode: a default DEASSIGN
	// can't remove them, and DEASSIGN/ALL leaves them behind. (SYS$OUTPUT
	// has DCL's supervisor-mode name too, which it can.)
	wantDispatchStatus(t, d, "DEASSIGN SYS$INPUT", vmserrors.SS_NOLOGNAM)
	mustDispatch(t, d, "DEASSIGN/ALL")

	if _, err := c.Logicals.Translate("LNM$PROCESS", "WORK", lnm.User, 0); err == nil {
		t.Error("WORK survived DEASSIGN/ALL")
	}

	translateOne(t, c, "LNM$PROCESS", "SYS$OUTPUT")
	translateOne(t, c, "LNM$SYSTEM", "SYSWORK")

	mustDispatch(t, d, "DEASSIGN/SYSTEM SYSWORK")

	wantDispatchStatus(t, d, "DEASSIGN", vmserrors.CLI_MISSINGPARAMETER)
	wantDispatchStatus(t, d, "DEASSIGN/ALL X", vmserrors.CLI_EXTRAPARAMETER)
}

func TestCreateNameTable(t *testing.T) {
	t.Parallel()
	d, c, buf := logicalDispatcher(t)

	// User's Manual §11.10.1's TAX example.
	mustDispatch(t, d, "CREATE/NAME_TABLE TAX", "DEFINE/TABLE=TAX CREDIT [ACCOUNTS.CURRENT]CREDIT.DAT")
	wantOutput(t, d, buf, "SHOW LOGICAL/TABLE=TAX CREDIT",
		"   \"CREDIT\" = \"[ACCOUNTS.CURRENT]CREDIT.DAT\" (TAX)\n")

	tables, err := c.Logicals.ResolveTables("TAX", lnm.User)
	if err != nil {
		t.Fatal(err)
	}

	if tables[0].Parent != c.Logicals.ProcessDirectory || tables[0].Shareable || tables[0].Mode != lnm.Supervisor {
		t.Errorf("TAX: parent %s, shareable %v, mode %s", tables[0].Parent.Name, tables[0].Shareable, tables[0].Mode)
	}

	// §11.10.2: a shareable table under the system directory.
	mustDispatch(t, d, "CREATE/NAME_TABLE/PARENT_TABLE=LNM$SYSTEM_DIRECTORY NEWTAB")
	wantOutput(t, d, buf, "SHOW LOGICAL/STRUCTURE",
		"(LNM$PROCESS_DIRECTORY)\n"+
			"    (LNM$PROCESS_TABLE)\n"+
			"    (TAX)\n"+
			"(LNM$SYSTEM_DIRECTORY)\n"+
			"    (LNM$SYSTEM_TABLE)\n"+
			"    (LNM$GROUP_000001)\n"+
			"    (LNM$JOB_80000100)\n"+
			"    (LNM$DT_FORMAT_TABLE)\n"+
			"    (NEWTAB)\n")

	// Re-creating supersedes (and so empties) the table.
	wantOutput(t, d, buf, "CREATE/NAME_TABLE TAX",
		"%DCL-I-SUPERSEDE, previous value of TAX has been superseded\n")

	// §11.12: DEASSIGN/TABLE=directory deletes a table.
	mustDispatch(t, d, "DEASSIGN/TABLE=LNM$PROCESS_DIRECTORY TAX")

	if _, err := c.Logicals.ResolveTables("TAX", lnm.User); err == nil {
		t.Error("TAX survived DEASSIGN/TABLE=LNM$PROCESS_DIRECTORY TAX")
	}

	wantDispatchStatus(t, d, "CREATE/NAME_TABLE/USER/EXEC T", vmserrors.CLI_CONFLICT)
	// A bare CREATE makes a file (createfile_test.go), and needs its name.
	wantDispatchStatus(t, d, "CREATE", vmserrors.CLI_INSFPRM)
}

func TestShowTranslation(t *testing.T) {
	t.Parallel()
	d, _, buf := logicalDispatcher(t)

	mustDispatch(t, d, "DEFINE/SYSTEM WORK4 $255$DUA17:", "DEFINE MYDISK WORK4")

	wantOutput(t, d, buf, "SHOW TRANSLATION MYDISK", "  MYDISK = \"WORK4\"  (LNM$PROCESS_TABLE)\n")
	wantOutput(t, d, buf, "SHOW TRANSLATION/TABLE=LNM$SYSTEM WORK4", "  WORK4 = \"$255$DUA17:\"  (LNM$SYSTEM_TABLE)\n")
	wantOutput(t, d, buf, "SHOW TRANSLATION/TABLE=LNM$SYSTEM MYDISK",
		"%SHOW-S-NOTRAN, no translation for logical name MYDISK\n")
	wantDispatchStatus(t, d, "SHOW TRANSLATION/TABLE=NOSUCH X", vmserrors.SS_NOLOGTAB)
}

// TestShowLogical_permanentFile: SHOW LOGICAL and SHOW TRANSLATION show a
// process-permanent file's string without its prefix, as VMS does
// (testdata/ppf71's "SYS$OUTPUT" [exec] = "_SIMVAX$OPA0:"
// [concealed,terminal]), and SHOW LOGICAL doesn't follow the device name
// as another logical name.
func TestShowLogical_permanentFile(t *testing.T) {
	t.Parallel()
	d, c, buf := logicalDispatcher(t)

	eqv := []lnm.Equivalence{{Value: lnm.PermanentFileString(0x8106, "_GOVAX$DUA1"), Attrs: lnm.AttrTerminal}}
	if _, err := c.Logicals.Define(lnm.ProcessTableName, "PPF_OUT", lnm.Supervisor, lnm.AttrConfine, eqv); err != nil {
		t.Fatal(err)
	}

	wantOutput(t, d, buf, "SHOW TRANSLATION PPF_OUT", "  PPF_OUT = \"_GOVAX$DUA1\"  (LNM$PROCESS_TABLE)\n")
	wantOutput(t, d, buf, "SHOW LOGICAL/FULL PPF_OUT",
		"   \"PPF_OUT\" [super,confine] = \"_GOVAX$DUA1\" [terminal] (LNM$PROCESS_TABLE)\n")

	// A copy of the string ($CRELNM given it whole, the probe's O13)
	// without TERMINAL still ends there.
	eqv = []lnm.Equivalence{{Value: lnm.PermanentFileString(0x8106, "GOVAX_DISK")}}
	if _, err := c.Logicals.Define(lnm.ProcessTableName, "PPF_COPY", lnm.User, 0, eqv); err != nil {
		t.Fatal(err)
	}

	mustDispatch(t, d, "DEFINE GOVAX_DISK DUA1:")
	wantOutput(t, d, buf, "SHOW LOGICAL PPF_COPY",
		"   \"PPF_COPY\" = \"GOVAX_DISK\" (LNM$PROCESS_TABLE)\n")
}

func TestLogicals_trace(t *testing.T) {
	t.Parallel()
	d, c, buf := logicalDispatcher(t)

	c.CPU.SetDebugWriter(buf)
	c.CPU.SetDebug(registers.DebugLogicals)
	mustDispatch(t, d, "DEFINE FOO BAR")

	if !strings.Contains(buf.String(), "DEBUG: LNM: define FOO [super] in LNM$PROCESS_TABLE") {
		t.Errorf("trace = %q", buf.String())
	}

	buf.Reset()
	c.CPU.SetDebug(0)
	mustDispatch(t, d, "DEFINE/NOLOG FOO BAZ")

	if buf.Len() != 0 {
		t.Errorf("trace with DEBUG LOGICALS clear = %q", buf.String())
	}
}

func TestLogicals_beforeInit(t *testing.T) {
	t.Parallel()
	c := New(&bytes.Buffer{})

	// Logical names don't need INIT; the trace hook must cope with no CPU.
	if err := c.cmd().DefineLogicalName("LNM$PROCESS", "FOO", []string{"BAR"}, lnm.Supervisor, 0, true); err != nil {
		t.Fatal(err)
	}
}

// TestLogical_jobTable: DEFINE/JOB, SHOW LOGICAL/JOB, and DEASSIGN/JOB
// work on the job table, which LNM$FILE_DEV searches after the process
// table (docs/planning/PHASE-45 - create and delete process.md, subtask 3).
func TestLogical_jobTable(t *testing.T) {
	t.Parallel()
	d, _, buf := logicalDispatcher(t)

	mustDispatch(t, d, "DEFINE/JOB WORKAREA DUA1:[WORK]")
	wantOutput(t, d, buf, "SHOW LOGICAL/JOB",
		"\n(LNM$JOB_80000100)\n\n"+
			"  \"WORKAREA\" = \"DUA1:[WORK]\"\n")
	wantOutput(t, d, buf, "SHOW TRANSLATION WORKAREA",
		"  WORKAREA = \"DUA1:[WORK]\"  (LNM$JOB_80000100)\n")

	mustDispatch(t, d, "DEASSIGN/JOB WORKAREA")
	wantOutput(t, d, buf, "SHOW LOGICAL/JOB",
		"\n(LNM$JOB_80000100)\n%SHOW-S-NOTRAN, no translation for logical name *\n")
}

// TestShowLogical_fullTableHeader: with /FULL a table's header adds its
// access mode and a protection line, as VMS 7.3's SHOW LOGICAL/FULL of
// the process table showed them (testdata/mp/probe5/vax, step 12).
func TestShowLogical_fullTableHeader(t *testing.T) {
	t.Parallel()
	d, _, buf := logicalDispatcher(t)

	mustDispatch(t, d, "DEFINE/SUPERVISOR P5_SUPER X")
	wantOutput(t, d, buf, "SHOW LOGICAL/FULL/PROCESS P5_*",
		"\n(LNM$PROCESS_TABLE)\t[kernel]\n\t\t\t[no protection information]\n\n"+
			"  \"P5_SUPER\" [super] = \"X\"\n")
}

// TestUserModeNameEndsWithUtility: a command VMS runs as an image ends a
// user-mode name as an image's exit would, though govax does it in Go (seen for
// MACRO in VMS's run of testdata/for83). One of DCL's own commands leaves it, and
// SHOW TRANSLATION, which is one, shows it for the image to come.
func TestUserModeNameEndsWithUtility(t *testing.T) {
	t.Parallel()
	d, _, buf := logicalDispatcher(t)

	mustDispatch(t, d, "DEFINE/USER_MODE USERNAME A")
	mustDispatch(t, d, "DEFINE/SUPERVISOR_MODE KEPT B")
	mustDispatch(t, d, "SET DEFAULT [000000]")
	translated := func(name, want string) bool {
		t.Helper()
		buf.Reset()
		mustDispatch(t, d, "SHOW TRANSLATION "+name)

		return strings.Contains(buf.String(), `= "`+want+`"`)
	}

	if !translated("USERNAME", "A") {
		t.Errorf("before TYPE, SHOW TRANSLATION said %q", buf.String())
	}

	// A utility: this one fails, there being no such file, which is an
	// image's exit like any other.
	_ = d.Dispatch("TYPE NOSUCH.TXT")

	if translated("USERNAME", "A") {
		t.Errorf("after TYPE, SHOW TRANSLATION said %q", buf.String())
	}

	if !translated("KEPT", "B") {
		t.Errorf("a supervisor-mode name after TYPE: %q", buf.String())
	}
}
