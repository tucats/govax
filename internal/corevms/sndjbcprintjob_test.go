package corevms

import (
	"testing"

	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/vmsdef"
)

// $SNDJBC's print job items (docs/planning/PHASE-161 - print queues.md,
// subtask 14A), held to VMS 7.1's services programs: the first run's
// prt161q.mar (services 20 to 39) and the second's prt161r.mar (3 to 9),
// in testdata/prt161/vax/prt161.raw and prt161b.raw.

// printJobFixture is jobServiceFixture with a printer queue PRT161_Q on
// LPA0: and a form PRT161_QF of stock PRT161_QSTOCK.
func printJobFixture(t *testing.T) (*Environment, *arena, string) {
	t.Helper()

	env, a, path := jobServiceFixture(t)

	if _, st := sndjbc(t, env, a, "CREATE_QUEUE", a.items(sjcItem(a, "QUEUE", "PRT161_Q"), sjcItem(a, "DEVICE_NAME", "LPA0:")), true); st != jbcNormal {
		t.Fatalf("CREATE_QUEUE: %#x", st)
	}

	if _, st := sndjbc(t, env, a, "DEFINE_FORM", a.items(sjcItem(a, "FORM_NAME", "PRT161_QF"), sjcItem(a, "FORM_NUMBER", 171),
		sjcItem(a, "FORM_STOCK", "PRT161_QSTOCK")), true); st != jbcNormal {
		t.Fatalf("DEFINE_FORM: %#x", st)
	}

	return env, a, path
}

// displayEntry is DISPLAY_ENTRY of the job entry, wildcard so that
// DISPLAY_FILE may follow; the search before it is cancelled first.
func displayEntry(t *testing.T, env *Environment, entry int) QueueInfo {
	t.Helper()

	env.QueueInformation(QueueQuery{Function: quiCode("CANCEL_OPERATION")})

	info, st := env.QueueInformation(QueueQuery{Function: quiCode("DISPLAY_ENTRY"), Number: entry, HasNumber: true, Flags: quiWildcard})
	if st != jbcNormal {
		t.Fatalf("DISPLAY_ENTRY %d: %#x", entry, st)
	}

	return info
}

func TestSndjbcPrintJobItems(t *testing.T) {
	env, a, path := printJobFixture(t)

	const (
		normal      = 0x00040001
		noSuchForm  = 0x0004815A
		invParVal   = 0x00048114
		restartFlag = 0x8000
	)

	job := func(entry int) *jobqueue.Job {
		d, err := jobqueue.Read(path)
		if err != nil {
			t.Fatal(err)
		}

		return d.Job(entry)
	}

	// Service 20: every file and job item, one file of a block.
	entryOut := outputItem(a, "ENTRY_NUMBER_OUTPUT", 4)

	r0, st := sndjbc(t, env, a, "ENTER_FILE", a.items(
		sjcItem(a, "QUEUE", "PRT161_Q"), sjcItem(a, "FILE_SPECIFICATION", "DUA0:[000000]BAT98OK.COM"),
		sjcItem(a, "JOB_NAME", "QJOB"), sjcItem(a, "FILE_COPIES", 2), sjcItem(a, "JOB_COPIES", 3),
		sjcItem(a, "FILE_BURST", nil), sjcItem(a, "FILE_FLAG", nil), sjcItem(a, "FILE_TRAILER", nil),
		sjcItem(a, "PAGE_HEADER", nil), sjcItem(a, "DOUBLE_SPACE", nil), sjcItem(a, "FIRST_PAGE", 2),
		sjcItem(a, "LAST_PAGE", 4), sjcItem(a, "NO_PAGINATE", nil), sjcItem(a, "PASSALL", nil),
		sjcItem(a, "NOTE", "QNOTE"), sjcItem(a, "OPERATOR_REQUEST", "QOPER"), sjcItem(a, "FORM_NAME", "PRT161_QF"),
		sjcItem(a, "HOLD", nil), sjcItem(a, "LOWERCASE", nil), sjcItem(a, "PARAMETER_1", "P1VAL"),
		sjcItem(a, "PRIORITY", 77), entryOut), true)
	if r0 != ssNormal || st != normal {
		t.Fatalf("service 20: R0 %#x IOSB %#x", r0, st)
	}

	entry := int(a.readLong(entryOut.buf))

	// Service 21: the job as $GETQUI showed it.
	info := displayEntry(t, env, entry)

	if got := quiLong(info, "JOB_FLAGS"); got != 0x0010A2DA {
		t.Errorf("service 21: JOB_FLAGS %#x, want %#x", got, 0x0010A2DA)
	}

	for name, want := range map[string]string{
		"JOB_COPIES": "\x03", "FORM_NAME": "PRT161_QF", "FORM_STOCK": "PRT161_QSTOCK", "NOTE": "QNOTE",
		"OPERATOR_REQUEST": "QOPER", "PARAMETER_1": "P1VAL", "PRIORITY": "M",
	} {
		if got := quiText(info, name); got != want {
			t.Errorf("service 21: %s %q, want %q", name, got, want)
		}
	}

	if got := quiLong(info, "JOB_SIZE"); got != 6 {
		t.Errorf("service 21: JOB_SIZE %d, want 6", got)
	}

	// The file has the file options, and, one file, the job's page
	// choices as its own.
	if j := job(entry); j == nil || len(j.Files) != 1 || !j.Print {
		t.Fatalf("service 20's job: %+v", j)
	} else if f := j.Files[0]; f.Copies != 2 || f.FirstPage != 2 || f.LastPage != 4 || !f.Header || !f.Space ||
		!f.Passall || f.Flag != jobqueue.SwitchOn || f.Burst != jobqueue.SwitchOn ||
		f.Trailer != jobqueue.SwitchOn || f.Feed != jobqueue.SwitchOff {
		t.Errorf("service 20's file: %+v", f)
	}

	// Services 33 and 34: ALTER_JOB.
	entryItem := item{code: sjcCode("ENTRY_NUMBER"), buflen: 4, buf: a.long(uint32(entry))}

	if _, st := sndjbc(t, env, a, "ALTER_JOB", a.items(sjcItem(a, "QUEUE", "PRT161_Q"), entryItem,
		sjcItem(a, "JOB_COPIES", 1), sjcItem(a, "FORM_NAME", "DEFAULT"), sjcItem(a, "NO_NOTE", nil),
		sjcItem(a, "NO_OPERATOR_REQUEST", nil), sjcItem(a, "NO_LOWERCASE", nil)), true); st != normal {
		t.Errorf("service 33: %#x", st)
	}

	info = displayEntry(t, env, entry)

	if got := quiLong(info, "JOB_FLAGS"); got != 0x001082DA {
		t.Errorf("service 34: JOB_FLAGS %#x, want %#x", got, 0x001082DA)
	}

	for name, want := range map[string]string{
		"JOB_COPIES": "\x01", "FORM_NAME": "DEFAULT", "FORM_STOCK": "DEFAULT", "NOTE": "", "OPERATOR_REQUEST": "",
	} {
		if got := quiText(info, name); got != want {
			t.Errorf("service 34: %s %q, want %q", name, got, want)
		}
	}

	if got := quiLong(info, "JOB_SIZE"); got != 2 {
		t.Errorf("service 34: JOB_SIZE %d, want 2", got)
	}

	// Services 24 to 27 (the second run's 3 to 6): CREATE_JOB, then two
	// files with their own options, the first's flag its own alone.
	created := outputItem(a, "ENTRY_NUMBER_OUTPUT", 4)

	for _, c := range []struct {
		function string
		itmlst   uint32
	}{
		{"CREATE_JOB", a.items(sjcItem(a, "QUEUE", "PRT161_Q"), sjcItem(a, "JOB_NAME", "QJOB2"), sjcItem(a, "HOLD", nil), created)},
		{"ADD_FILE", a.items(sjcItem(a, "FILE_SPECIFICATION", "DUA0:[000000]BAT98OK.COM"), sjcItem(a, "FILE_COPIES", 2),
			sjcItem(a, "FILE_FLAG", nil))},
		{"ADD_FILE", a.items(sjcItem(a, "FILE_SPECIFICATION", "DUA0:[000000]BAT98WRN.COM"), sjcItem(a, "FIRST_PAGE", 1),
			sjcItem(a, "LAST_PAGE", 1), sjcItem(a, "PAGE_HEADER", nil), sjcItem(a, "DOUBLE_SPACE", nil),
			sjcItem(a, "DELETE_FILE", nil))},
		{"CLOSE_JOB", 0},
	} {
		if _, st := sndjbc(t, env, a, c.function, c.itmlst, true); st != normal {
			t.Errorf("%s: %#x", c.function, st)
		}
	}

	second := int(a.readLong(created.buf))
	info = displayEntry(t, env, second)

	if got := quiLong(info, "JOB_FLAGS"); got != restartFlag {
		t.Errorf("the second run's service 7: JOB_FLAGS %#x, want %#x", got, restartFlag)
	}

	if got := quiLong(info, "JOB_SIZE"); got != 3 {
		t.Errorf("the second run's service 7: JOB_SIZE %d, want 3", got)
	}

	// The second run's services 8 and 9 (the second file /DELETE too).
	for i, want := range []uint32{560, 776 | quiMask("FILE_DELETE")} {
		info, st := env.QueueInformation(QueueQuery{Function: quiCode("DISPLAY_FILE")})
		if st != jbcNormal {
			t.Fatalf("DISPLAY_FILE %d: %#x", i+1, st)
		}

		if got := quiLong(info, "FILE_FLAGS"); got != want {
			t.Errorf("file %d: FILE_FLAGS %d, want %d", i+1, got, want)
		}
	}

	if j := job(second); j == nil || j.Delete || !j.Files[1].Delete || j.Files[0].Delete {
		t.Errorf("the second job's /DELETE: %+v", j)
	}

	// Services 37 to 39, and a print job's RESTART turned off.
	for _, c := range []struct {
		what   string
		items  []item
		status uint32
	}{
		{"service 37, a missing form", []item{sjcItem(a, "FORM_NAME", "NOSUCH161")}, noSuchForm},
		{"service 38, FILE_COPIES 0", []item{sjcItem(a, "FILE_COPIES", 0)}, invParVal},
		{"JOB_COPIES 256", []item{sjcItem(a, "JOB_COPIES", 256)}, invParVal},
		{"service 39, FIRST_PAGE after LAST_PAGE", []item{sjcItem(a, "FIRST_PAGE", 5), sjcItem(a, "LAST_PAGE", 2)}, normal},
		{"a characteristic not defined", []item{sjcItem(a, "CHARACTERISTIC_NAME", "NOSUCH161")}, vmsdef.Symbols["JBC$_NOSUCHCHAR"]},
		{"FILE_SETUP_MODULES", []item{sjcItem(a, "FILE_SETUP_MODULES", "M")}, jbcNotSupported},
		{"NO_RESTART", []item{sjcItem(a, "NO_RESTART", nil), sjcItem(a, "FILE_FLAG_ONE", nil)}, normal},
	} {
		out := outputItem(a, "ENTRY_NUMBER_OUTPUT", 4)
		items := append([]item{sjcItem(a, "QUEUE", "PRT161_Q"), sjcItem(a, "FILE_SPECIFICATION", "DUA0:[000000]BAT98OK.COM"),
			sjcItem(a, "HOLD", nil), out}, c.items...)

		r0, st := sndjbc(t, env, a, "ENTER_FILE", a.items(items...), true)
		if r0 != ssNormal || st != c.status {
			t.Errorf("%s: R0 %#x IOSB %#x, want IOSB %#x", c.what, r0, st, c.status)
		}

		if c.what == "NO_RESTART" {
			flags := quiLong(displayEntry(t, env, int(a.readLong(out.buf))), "JOB_FLAGS")
			if want := quiMask("JOB_FILE_FLAG_ONE") | quiMask("JOB_FILE_FLAG_EXP"); flags != want {
				t.Errorf("NO_RESTART, FILE_FLAG_ONE: JOB_FLAGS %#x, want %#x", flags, want)
			}
		}
	}

	// A batch job takes no default RESTART.
	out := outputItem(a, "ENTRY_NUMBER_OUTPUT", 4)
	if _, st := sndjbc(t, env, a, "ENTER_FILE", a.items(sjcItem(a, "QUEUE", "BAT98_Q"),
		sjcItem(a, "FILE_SPECIFICATION", "DUA0:[000000]BAT98OK.COM"), sjcItem(a, "HOLD", nil), out), true); st != normal {
		t.Fatalf("a batch job: %#x", st)
	}

	if j := job(int(a.readLong(out.buf))); j == nil || j.Restart || j.Print {
		t.Errorf("a batch job: %+v", j)
	}
}

// TestSndjbcGenericQueue: the first run's services 14, 18, 40, and 41: a
// generic queue made by CREATE_QUEUE's GENERIC_QUEUE and GENERIC_TARGET,
// its QUEUE_FLAGS and GENERIC_TARGET, and a held job entered in it,
// which stays there.
func TestSndjbcGenericQueue(t *testing.T) {
	env, a, _ := printJobFixture(t)

	if _, st := sndjbc(t, env, a, "CREATE_QUEUE", a.items(sjcItem(a, "QUEUE", "PRT161_Q3"), sjcItem(a, "GENERIC_QUEUE", nil),
		sjcItem(a, "GENERIC_TARGET", "PRT161_Q")), true); st != jbcNormal {
		t.Fatalf("service 14: %#x", st)
	}

	info, st := env.QueueInformation(QueueQuery{Function: quiCode("DISPLAY_QUEUE"), Name: "PRT161_Q3", HasName: true})
	if st != jbcNormal {
		t.Fatalf("service 18: %#x", st)
	}

	if got := quiLong(info, "QUEUE_FLAGS"); got != 0x01C22200 {
		t.Errorf("service 18: QUEUE_FLAGS %#x, want %#x", got, 0x01C22200)
	}

	if got := quiText(info, "GENERIC_TARGET"); got != "PRT161_Q" {
		t.Errorf("service 18: GENERIC_TARGET %q", got)
	}

	out := outputItem(a, "ENTRY_NUMBER_OUTPUT", 4)
	if _, st := sndjbc(t, env, a, "ENTER_FILE", a.items(sjcItem(a, "QUEUE", "PRT161_Q3"),
		sjcItem(a, "FILE_SPECIFICATION", "DUA0:[000000]BAT98OK.COM"), sjcItem(a, "HOLD", nil), out), true); st != jbcNormal {
		t.Fatalf("service 40: %#x", st)
	}

	info = displayEntry(t, env, int(a.readLong(out.buf)))
	if got := quiText(info, "QUEUE_NAME"); got != "PRT161_Q3" {
		t.Errorf("service 41: QUEUE_NAME %q", got)
	}

	// A generic batch queue is beyond this phase (Decision 1).
	if _, st := sndjbc(t, env, a, "CREATE_QUEUE", a.items(sjcItem(a, "QUEUE", "PRT161_GB"), sjcItem(a, "GENERIC_QUEUE", nil),
		sjcItem(a, "BATCH", nil)), true); st != jbcNotSupported {
		t.Errorf("a generic batch queue: %#x", st)
	}
}
