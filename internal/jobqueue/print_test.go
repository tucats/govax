package jobqueue

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Tests of Version 2's printing (docs/planning/PHASE-161 - print
// queues.md, Decision 12): forms, printer and generic queues, print jobs,
// and the loading of a Version 1 file.

// withPrinter is a database with a printer queue, PRT161_A, on LPA0:,
// started.
func withPrinter(t *testing.T) *Database {
	t.Helper()

	d := New()
	if _, _, err := d.CreateQueueOf("PRT161_A", KindPrinter, func(q *Queue) { q.Device = "LPA0:" }); err != nil {
		t.Fatal(err)
	}

	if err := d.StartQueue("PRT161_A", "GOVAX"); err != nil {
		t.Fatal(err)
	}

	return d
}

// printJob is a job printing one file of blocks blocks on queue.
func printJob(name, queue string, blocks int) *Job {
	j := testJob(name, queue)
	j.Files[0].Spec = "_GOVAX$DUA1:[000000]" + name + ".TXT;1"
	j.Files[0].Blocks = blocks
	j.Restart = true

	return j
}

// TestPrintRefusalNamesExist: every condition Version 2's rules refuse
// with is in vmsdef.
func TestPrintRefusalNamesExist(t *testing.T) {
	for _, n := range []string{
		"JBC$_INCQUETYP", "JBC$_NOSUCHFORM", "JBC$_DUPFORM", "JBC$_DUPFORMNAME", "JBC$_INVFORNAM",
		"JBC$_INCFORMPAR", "JBC$_STKNOTCHANGE", "JBC$_NODSTQUE", "SS$_IVDEVNAM", "SS$_DEVALLOC",
	} {
		if (&Refusal{Name: n}).Code() == 0 {
			t.Errorf("%s isn't in vmsdef.Symbols", n)
		}
	}

	for _, n := range []string{
		"PEND_CHAR_MISMATCH", "PEND_STOCK_MISMATCH", "PEND_LOWERCASE_MISMATCH", "PEND_JOB_SIZE_MAX",
		"PEND_JOB_SIZE_MIN", "PEND_QUEUE_STATE", "PEND_QUEUE_BUSY",
	} {
		if quiMask(n) == 0 {
			t.Errorf("QUI$M_%s isn't in vmsdef.Symbols", n)
		}
	}
}

// TestForms: DEFAULT as VMS 7.1 showed it, and DEFINE/FORM's and
// DELETE/FORM's answers (the probe's F01 to F22, M02 to M04).
func TestForms(t *testing.T) {
	d := New()

	def := d.Form("default")
	if def == nil || *def != (Form{
		Name: "DEFAULT", Number: 0, Description: "System-defined default", Length: 66, Width: 132,
		MarginBottom: 6, Stock: "DEFAULT", Truncate: true,
	}) || def.Lines() != 60 || def.Columns() != 132 {
		t.Fatalf("DEFAULT %+v", def)
	}

	// F02: every attribute, /WRAP; F03: /TRUNCATE; F04: none.
	created, err := d.DefineForm("prt161_f", 161, func(f *Form) {
		f.Length, f.Width = 20, 60
		f.MarginTop, f.MarginBottom, f.MarginLeft, f.MarginRight = 1, 2, 3, 4
		f.Stock, f.Description = "PRT161_STOCK", "Phase 161 form"
		f.SetWrap(true)
	})
	if err != nil || !created {
		t.Fatalf("F02: %v %v", created, err)
	}

	if f := d.Form("PRT161_F"); f.Truncate || !f.Wrap || f.Lines() != 17 || f.Columns() != 53 {
		t.Errorf("F02: %+v", f)
	}

	if _, err := d.DefineForm("PRT161_T", 162, func(f *Form) { f.Length, f.Width = 20, 60 }); err != nil {
		t.Fatal(err)
	}

	if _, err := d.DefineForm("PRT161_N", 163, nil); err != nil {
		t.Fatal(err)
	}

	if f := d.Form("PRT161_N"); *f != (Form{
		Name: "PRT161_N", Number: 163, Description: "PRT161_N", Length: 66, Width: 132,
		MarginBottom: 6, Stock: "PRT161_N", Truncate: true,
	}) {
		t.Errorf("F04: %+v", f)
	}

	if f := d.Form("PRT161_T"); f.Lines() != 14 || !f.Truncate {
		t.Errorf("F03: %+v", f)
	}

	// F08: the name with its own number changes the form, keeping the rest.
	created, err = d.DefineForm("PRT161_N", 163, func(f *Form) { f.Length, f.Description = 30, "CHANGED" })
	if err != nil || created {
		t.Errorf("F08: %v %v", created, err)
	}

	if f := d.Form("PRT161_N"); f.Length != 30 || f.Description != "CHANGED" || f.Stock != "PRT161_N" || f.Lines() != 24 {
		t.Errorf("F08: %+v", f)
	}

	refused := []struct {
		name   string
		form   string
		number int
		set    func(*Form)
		want   string
	}{
		{"F06 a name with another number", "PRT161_F", 164, nil, "JBC$_DUPFORMNAME"},
		{"F07 a number another name has", "PRT161_X", 161, nil, "JBC$_DUPFORM"},
		{"F12 number 0", "PRT161_Z", 0, nil, "JBC$_DUPFORM"},
		{"F14 a 32-character name", "PRT161_FORM_NAME_OF_32_CHARACTERS", 166, nil, "JBC$_INVFORNAM"},
		{"a name of no letter", "1_2", 166, nil, "JBC$_INVFORNAM"},
		{"a number past 9999", "PRT161_Z", 10000, nil, "JBC$_INVPARVAL"},
		{"F09 length 0", "PRT161_Z", 165, func(f *Form) { f.Length = 0 }, "JBC$_INVPARVAL"},
		{"F10 width 0", "PRT161_Z", 165, func(f *Form) { f.Width = 0 }, "JBC$_INVPARVAL"},
		{"length 256", "PRT161_Z", 165, func(f *Form) { f.Length = 256 }, "JBC$_INVPARVAL"},
		{"F11 margins past the page", "PRT161_Z", 165, func(f *Form) {
			f.Length, f.MarginTop, f.MarginBottom = 20, 15, 10
		}, "JBC$_INCFORMPAR"},
		{"margins filling the page", "PRT161_Z", 165, func(f *Form) { f.MarginLeft = 132 }, "JBC$_INCFORMPAR"},
		{"wrap and truncate", "PRT161_Z", 165, func(f *Form) { f.SetWrap(true); f.Truncate = true }, "JBC$_INCFORMPAR"},
		{"a bad stock", "PRT161_Z", 165, func(f *Form) { f.Stock = "A-B" }, "JBC$_INVFORNAM"},
	}

	for _, c := range refused {
		before := slices.Clone(d.Forms)

		if _, err := d.DefineForm(c.form, c.number, c.set); !refusedWith(err, c.want) {
			t.Errorf("%s: %v, want %s", c.name, err, c.want)
		}

		if !slices.Equal(before, d.Forms) {
			t.Errorf("%s: the forms changed", c.name)
		}
	}

	// F15: neither wrapping nor truncating, and a sheet feed.
	if _, err := d.DefineForm("PRT161_S", 167, func(f *Form) { f.SetWrap(false); f.Truncate, f.SheetFeed = false, true }); err != nil {
		t.Errorf("F15: %v", err)
	}

	// The forms are in order of name, as SHOW QUEUE/FORM lists them.
	var names []string
	for _, f := range d.Forms {
		names = append(names, f.Name)
	}

	if want := []string{"DEFAULT", "PRT161_F", "PRT161_N", "PRT161_S", "PRT161_T"}; !slices.Equal(names, want) {
		t.Errorf("forms %v, want %v", names, want)
	}

	// A form in use: its stock can't change, nor can it be deleted.
	_, _, _ = d.CreateQueueOf("PRT161_E", KindPrinter, func(q *Queue) { q.Form = "PRT161_T" })

	if _, err := d.DefineForm("PRT161_T", 162, func(f *Form) { f.Stock = "OTHER" }); !refusedWith(err, "JBC$_STKNOTCHANGE") {
		t.Errorf("a used form's stock: %v", err)
	}

	if _, err := d.DefineForm("PRT161_T", 162, func(f *Form) { f.Length = 22 }); err != nil {
		t.Errorf("a used form's length: %v", err)
	}

	for name, want := range map[string]string{
		"NOSUCH161": "JBC$_NOSUCHFORM", "DEFAULT": "JBC$_REFERENCED", "PRT161_T": "JBC$_REFERENCED", "PRT161_S": "",
	} {
		err := d.DeleteForm(name)
		if want == "" && err != nil || want != "" && !refusedWith(err, want) {
			t.Errorf("DELETE/FORM %s: %v, want %q", name, err, want)
		}
	}

	if d.Form("PRT161_S") != nil || d.Check() != nil {
		t.Errorf("after DELETE/FORM: %v %v", d.Form("PRT161_S"), d.Check())
	}
}

// TestPrinterQueues: a printer queue's defaults and kind; one started
// queue to a printer; generic queues' lists (the probe's QUEUES and
// GENERIC).
func TestPrinterQueues(t *testing.T) {
	d := New()

	q, created, err := d.CreateQueueOf("PRT161_A", KindPrinter, nil)
	if err != nil || !created {
		t.Fatal(created, err)
	}

	if q.Form != "DEFAULT" || q.DefaultForm != "DEFAULT" || q.JobLimit != 1 || q.BasePriority != 4 ||
		q.Protection != DefaultProtection || q.Owner != SystemUIC || q.State != QueueStopped {
		t.Errorf("new printer queue %+v", q)
	}

	// No /ON: made, and START is SS$_IVDEVNAM.
	if err := d.StartQueue("PRT161_A", "GOVAX"); !refusedWith(err, "SS$_IVDEVNAM") {
		t.Errorf("start with no device: %v", err)
	}

	if _, _, err := d.CreateQueueOf("PRT161_A", KindPrinter, func(q *Queue) { q.Device = "LPA0:" }); err != nil {
		t.Fatal(err)
	}

	// INITIALIZE/QUEUE/BATCH of a printer queue.
	if _, _, err := d.CreateQueue("PRT161_A", nil); !refusedWith(err, "JBC$_INCQUETYP") {
		t.Errorf("batch over printer: %v", err)
	}

	bad := map[string]struct {
		set  func(*Queue)
		want string
	}{
		"a missing mounted form": {func(q *Queue) { q.Form = "NOSUCH161" }, "JBC$_NOSUCHFORM"},
		"a missing default form": {func(q *Queue) { q.DefaultForm = "NOSUCH161" }, "JBC$_NOSUCHFORM"},
		"no form":                {func(q *Queue) { q.Form = "" }, "JBC$_INVPARVAL"},
		"a job limit":            {func(q *Queue) { q.JobLimit = 2 }, "JBC$_ITMREMOVED"},
		"a CPU default":          {func(q *Queue) { q.CPUDefault = 100 }, "JBC$_ITMREMOVED"},
		"a working set":          {func(q *Queue) { q.WSDefault = 100 }, "JBC$_ITMREMOVED"},
		"a generic list":         {func(q *Queue) { q.Generic = []string{"X"} }, "JBC$_INVPARVAL"},
		"block limit reversed":   {func(q *Queue) { q.BlockMinimum, q.BlockMaximum = 10, 5 }, "JBC$_INVPARVAL"},
		"the kind":               {func(q *Queue) { q.Kind = KindBatch; q.Device = "" }, ""},
	}

	for name, c := range bad {
		before := *d.Queue("PRT161_A")

		err := d.SetQueue("PRT161_A", c.set)
		if c.want == "" && err != nil || c.want != "" && !refusedWith(err, c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}

		// A batch queue's items are removed (JBC$_ITMREMOVED), the
		// rest of the change made.
		if q := d.Queue("PRT161_A"); q.Kind != KindPrinter || c.want != "" && q.Form != before.Form ||
			q.JobLimit != 1 || q.CPUDefault != 0 || q.WSDefault != 0 {
			t.Errorf("%s: the queue changed: %+v", name, q)
		}

		_ = d.SetQueue("PRT161_A", func(q *Queue) { *q = before })
	}

	// A batch queue takes none of a printer queue's options: they are
	// removed, the rest of the change made (JBC$_ITMREMOVED).
	_, _, _ = d.CreateQueue("PRT161_X", nil)
	if err := d.SetQueue("PRT161_X", func(q *Queue) { q.Device, q.Description = "LPA0:", "X" }); !refusedWith(err, "JBC$_ITMREMOVED") ||
		!IsKept(err) || d.Queue("PRT161_X").Device != "" || d.Queue("PRT161_X").Description != "X" {
		t.Errorf("a batch queue's device: %v %+v", err, d.Queue("PRT161_X"))
	}

	// One started queue to a printer: the second's START is DEVALLOC
	// until the first stops.
	_, _, _ = d.CreateQueueOf("PRT161_B", KindPrinter, func(q *Queue) { q.Device = "lpa0:" })

	if err := d.StartQueue("PRT161_A", "GOVAX"); err != nil {
		t.Fatal(err)
	}

	if d.DeviceQueue("LPA0:") != d.Queue("PRT161_A") {
		t.Errorf("DeviceQueue %v", d.DeviceQueue("LPA0:"))
	}

	if err := d.StartQueue("PRT161_B", "GOVAX"); !refusedWith(err, "SS$_DEVALLOC") {
		t.Errorf("a second queue on LPA0: %v", err)
	}

	_ = d.PauseQueue("PRT161_A")

	if err := d.StartQueue("PRT161_B", "GOVAX"); !refusedWith(err, "SS$_DEVALLOC") {
		t.Errorf("a second queue on a paused one's printer: %v", err)
	}

	if err := d.StartQueue("PRT161_A", "GOVAX"); err != nil {
		t.Errorf("continuing a paused queue: %v", err)
	}

	_, _ = d.ResetQueue("PRT161_A")

	if err := d.StartQueue("PRT161_B", "GOVAX"); err != nil {
		t.Errorf("the second queue, the first stopped: %v", err)
	}

	// Generic queues.
	for name, c := range map[string]struct {
		list []string
		want string
	}{
		"a missing queue": {[]string{"NOSUCH161"}, "JBC$_NODSTQUE"},
		"a batch queue":   {[]string{"PRT161_X"}, "JBC$_INCQUETYP"},
		"a bad name":      {[]string{"A-B"}, "JBC$_INVPARVAL"},
	} {
		_, _, err := d.CreateQueueOf("PRT161_G", KindGeneric, func(q *Queue) { q.Generic = c.list })
		if !refusedWith(err, c.want) || d.Queue("PRT161_G") != nil {
			t.Errorf("generic, %s: %v, want %s", name, err, c.want)
		}
	}

	g, _, err := d.CreateQueueOf("PRT161_G", KindGeneric, func(q *Queue) { q.Generic = []string{"PRT161_A"} })
	if err != nil || g.Form != "" || g.Device != "" {
		t.Fatalf("generic: %+v %v", g, err)
	}

	if err := d.StartQueue("PRT161_G", "GOVAX"); err != nil {
		t.Errorf("starting a generic queue: %v", err)
	}

	if err := d.SetQueue("PRT161_G", func(q *Queue) { q.Device = "LPA1:" }); !refusedWith(err, "JBC$_ITMREMOVED") ||
		d.Queue("PRT161_G").Device != "" {
		t.Errorf("a generic queue's device: %v", err)
	}

	_, _ = d.ResetQueue("PRT161_A")

	if err := d.DeleteQueue("PRT161_A"); !refusedWith(err, "JBC$_REFERENCED") {
		t.Errorf("deleting a generic queue's queue: %v", err)
	}

	if err := d.Check(); err != nil {
		t.Error(err)
	}
}

// TestPrintJobs: a print job's form, size, and the order a printer queue
// takes its jobs in; why a job waits (the probe's J01, J14, J16, J23,
// J46, and P70).
func TestPrintJobs(t *testing.T) {
	d := withPrinter(t)
	_, _ = d.DefineForm("PRT161_F", 161, func(f *Form) { f.Stock = "PRT161_STOCK" })
	_, _ = d.DefineForm("PRT161_D", 162, func(f *Form) { f.Stock = "DEFAULT"; f.Length = 30 })

	j := printJob("PLAIN", "prt161_a", 3)
	j.Files[0].Copies = 2
	j.JobCount = 2
	submit(t, d, j, false)

	if j.Form != "DEFAULT" || j.Queue != "PRT161_A" || j.Size() != 12 {
		t.Errorf("form %q queue %q size %d", j.Form, j.Queue, j.Size())
	}

	missing := printJob("MISSING", "PRT161_A", 1)
	missing.Form = "NOSUCH161"

	if err := d.Submit(missing, false, t0); !refusedWith(err, "JBC$_NOSUCHFORM") || missing.Form != "NOSUCH161" || len(d.Jobs) != 1 {
		t.Errorf("a missing form: %v", err)
	}

	// A job PRINTed to a batch queue has no form (A.4's J10).
	_, _, _ = d.CreateQueue("PRT161_X", nil)
	if b := submit(t, d, printJob("BATCH", "PRT161_X", 1), false); b.Form != "" {
		t.Errorf("a batch queue's job has form %q", b.Form)
	}

	// The queue is busy with PLAIN; the rest wait in order.
	if next := d.NextJob("PRT161_A"); next != j {
		t.Fatalf("next %v", next)
	}

	_, _ = d.StartJob(j.Entry, t0)

	small := submit(t, d, printJob("SMALL", "PRT161_A", 1), false)
	big := submit(t, d, printJob("BIG", "PRT161_A", 24), false)
	urgent := submit(t, d, printJob("URGENT", "PRT161_A", 50), false)
	urgent.Priority = 200

	stock := printJob("STOCK", "PRT161_A", 1)
	stock.Form = "PRT161_F"
	submit(t, d, stock, false)

	sameStock := printJob("SAMESTOCK", "PRT161_A", 1)
	sameStock.Form = "PRT161_D"
	submit(t, d, sameStock, false)

	char := printJob("CHAR", "PRT161_A", 1)
	char.Characteristics = []int{101}
	submit(t, d, char, false)

	lower := printJob("LOWER", "PRT161_A", 1)
	lower.Lowercase = true
	submit(t, d, lower, false)

	reasons := map[*Job]string{
		small: "PEND_QUEUE_BUSY", big: "PEND_QUEUE_BUSY", sameStock: "PEND_QUEUE_BUSY",
		stock: "PEND_STOCK_MISMATCH", char: "PEND_CHAR_MISMATCH", lower: "PEND_LOWERCASE_MISMATCH",
	}

	for job, want := range reasons {
		if got := d.PendingReasons(job); got != quiMask(want) {
			t.Errorf("%s waits for %#x, want %s", job.Name, got, want)
		}
	}

	if d.PendingReasons(j) != 0 {
		t.Errorf("an executing job waits for %#x", d.PendingReasons(j))
	}

	// SHOW QUEUE's order: executing; pending by priority, then size, then
	// entry, those waiting for their stock last.
	var order []string
	for _, x := range d.Order("PRT161_A") {
		order = append(order, x.Name)
	}

	if want := []string{"PLAIN", "URGENT", "SMALL", "SAMESTOCK", "CHAR", "LOWER", "BIG", "STOCK"}; !slices.Equal(order, want) {
		t.Errorf("order %v, want %v", order, want)
	}

	// /SCHEDULE=NOSIZE: the order submitted.
	_ = d.SetQueue("PRT161_A", func(q *Queue) { q.NoSizeSchedule = true })

	order = order[:0]
	for _, x := range d.Order("PRT161_A") {
		order = append(order, x.Name)
	}

	if want := []string{"PLAIN", "URGENT", "SMALL", "BIG", "SAMESTOCK", "CHAR", "LOWER", "STOCK"}; !slices.Equal(order, want) {
		t.Errorf("order without size %v, want %v", order, want)
	}

	_ = d.SetQueue("PRT161_A", func(q *Queue) { q.NoSizeSchedule = false })

	// The queue's next jobs, PLAIN done: those it suits, in order.
	d.Finish(j.Entry, 1, t0)

	var ran []string

	for next := d.NextJob("PRT161_A"); next != nil; next = d.NextJob("PRT161_A") {
		ran = append(ran, next.Name)
		_, _ = d.StartJob(next.Entry, t0)
		d.Finish(next.Entry, 1, t0)
	}

	if want := []string{"URGENT", "SMALL", "SAMESTOCK", "BIG"}; !slices.Equal(ran, want) {
		t.Errorf("ran %v, want %v", ran, want)
	}

	// The queue given lower case, characteristic 101, and PRT161_F's
	// stock: STOCK runs, and CHAR and LOWER, of form DEFAULT, wait for
	// their stock alone.
	_ = d.SetQueue("PRT161_A", func(q *Queue) {
		q.Form, q.Lowercase = "PRT161_F", true
		q.SetCharacteristics([]int{101})
	})

	mismatch := quiMask("PEND_STOCK_MISMATCH")
	if d.PendingReasons(lower) != mismatch || d.PendingReasons(char) != mismatch || d.PendingReasons(stock) != 0 {
		t.Errorf("after mounting: %#x %#x %#x", d.PendingReasons(lower), d.PendingReasons(char), d.PendingReasons(stock))
	}

	// A stopped queue: a mismatch is named before the queue's state
	// (J14, J23), and a job it suits waits for the state (J01).
	_, _ = d.ResetQueue("PRT161_A")

	if d.PendingReasons(stock) != quiMask("PEND_QUEUE_STATE") || d.PendingReasons(char) != quiMask("PEND_STOCK_MISMATCH") {
		t.Errorf("stopped: %#x %#x", d.PendingReasons(stock), d.PendingReasons(char))
	}

	// /BLOCK_LIMIT.
	_ = d.SetQueue("PRT161_A", func(q *Queue) { q.BlockMinimum, q.BlockMaximum = 2, 10 })

	if d.PendingReasons(stock) != quiMask("PEND_JOB_SIZE_MIN") {
		t.Errorf("below the limit: %#x", d.PendingReasons(stock))
	}

	_ = d.AlterJob(stock.Entry, t0, func(j *Job) { j.Files[0].Blocks = 11 })

	if d.PendingReasons(stock) != quiMask("PEND_JOB_SIZE_MAX") {
		t.Errorf("above the limit: %#x", d.PendingReasons(stock))
	}

	// SET ENTRY/FORM of a missing form.
	if err := d.AlterJob(stock.Entry, t0, func(j *Job) { j.Form = "NOSUCH161" }); !refusedWith(err, "JBC$_NOSUCHFORM") || stock.Form != "PRT161_F" {
		t.Errorf("SET ENTRY/FORM: %v", err)
	}

	if err := d.Check(); err != nil {
		t.Error(err)
	}
}

// TestPrintJobMoves: a print job moves among printer and generic queues,
// never to a batch queue (A.4's SET ENTRY/REQUEUE, JBC$_INCQUETYP).
func TestPrintJobMoves(t *testing.T) {
	d := withPrinter(t)
	_, _, _ = d.CreateQueue("PRT161_X", nil)
	_, _, _ = d.CreateQueueOf("PRT161_G", KindGeneric, nil)

	j := submit(t, d, printJob("J", "PRT161_A", 1), true)

	if err := d.MoveJob(j.Entry, "PRT161_X", t0); !refusedWith(err, "JBC$_INCQUETYP") || j.Queue != "PRT161_A" {
		t.Errorf("to a batch queue: %v", err)
	}

	if err := d.MoveJob(j.Entry, "PRT161_G", t0); err != nil || j.Queue != "PRT161_G" {
		t.Errorf("to a generic queue: %v", err)
	}

	b := submit(t, d, testJob("B", "PRT161_X"), true)
	if err := d.MoveJob(b.Entry, "PRT161_A", t0); !refusedWith(err, "JBC$_INCQUETYP") {
		t.Errorf("a batch job to a printer queue: %v", err)
	}

	// STOP/QUEUE/REQUEUE=batch queue of a printing job.
	p := submit(t, d, printJob("P", "PRT161_A", 1), false)
	_, _ = d.StartJob(p.Entry, t0)

	if _, err := d.RequeueJob(p.Entry, "", Requeue{Queue: "PRT161_X"}, t0); !refusedWith(err, "JBC$_INCQUETYP") || p.Requeue != nil {
		t.Errorf("requeue to a batch queue: %v", err)
	}

	// A generic queue starts nothing itself.
	_ = d.StartQueue("PRT161_G", "GOVAX")
	if next := d.NextJob("PRT161_G"); next != nil {
		t.Errorf("a generic queue's next job %v", next)
	}
}

// TestPrinterReset: STOP/QUEUE/RESET of a printer queue puts its printing
// job back, pending, to print again from its start (A.5's M26), where a
// batch queue's ends with JBC$_QUERESET.
func TestPrinterReset(t *testing.T) {
	d := withPrinter(t)
	_ = d.SetQueue("PRT161_A", func(q *Queue) { q.Retain = RetainAlways })

	j := submit(t, d, printJob("J", "PRT161_A", 1), false)
	_, _ = d.StartJob(j.Entry, t0)

	ending, err := d.ResetQueue("PRT161_A")
	if err != nil || len(ending) != 1 || ending[0] != j || j.Requeue == nil || j.Ending != 0 {
		t.Fatalf("reset: %v %v %+v", ending, err, j)
	}

	if got := d.Finish(j.Entry, code("JBC$_QUERESET"), t0); got != j || j.Status != JobPending ||
		len(j.Conditions) != 0 || !j.Completed.IsZero() {
		t.Errorf("after the reset: %+v", j)
	}

	if d.PendingReasons(j) != quiMask("PEND_QUEUE_STATE") {
		t.Errorf("reason %#x", d.PendingReasons(j))
	}
}

// TestConditionVector: a job keeps up to three conditions, as SHOW ENTRY
// showed a failed print job's (A.6's C03); the reason it was ended
// replaces them; a status of 0 is none.
func TestConditionVector(t *testing.T) {
	openin, fnf, nosuchfile := uint32(0x0106109A), code("RMS$_FNF"), uint32(0x910)

	cases := []struct {
		name   string
		vector []uint32
		abort  bool
		want   []uint32
	}{
		{"three", []uint32{openin, fnf, nosuchfile}, false, []uint32{openin, fnf, nosuchfile}},
		{"four, cut to three", []uint32{openin, fnf, nosuchfile, 4}, false, []uint32{openin, fnf, nosuchfile}},
		{"aborted", []uint32{openin, fnf}, true, []uint32{code("JBC$_JOBABORT")}},
		{"zero", []uint32{0}, false, nil},
	}

	for _, c := range cases {
		d := withPrinter(t)
		_ = d.SetQueue("PRT161_A", func(q *Queue) { q.Retain = RetainAlways })

		j := submit(t, d, printJob("J", "PRT161_A", 1), false)
		_, _ = d.StartJob(j.Entry, t0)

		if c.abort {
			_, _ = d.AbortJob(j.Entry, "", t0)
		}

		got := d.FinishVector(j.Entry, c.vector, t0)
		if got == nil || !slices.Equal(got.Conditions, c.want) {
			t.Errorf("%s: %+v", c.name, got)

			continue
		}

		if want := c.want != nil && c.want[0]&7 != 1 && c.want[0]&7 != 0; got.RetainedOnError() != want {
			t.Errorf("%s: on error %v", c.name, got.RetainedOnError())
		}
	}
}

// version1File is a Version 1 file as Phase 98's govax wrote it: a batch
// queue, and a retained job with its one condition.
const version1File = `{
  "version": 1,
  "manager": {
    "state": "STARTED",
    "started": "2026-11-16T11:24:43Z"
  },
  "next_entry": 3,
  "next_sequence": 3,
  "queues": [
    {
      "name": "SYS$BATCH",
      "state": "STARTED",
      "node": "GOVAX",
      "job_limit": 2,
      "base_priority": 4,
      "owner": "[1,4]",
      "protection": "(S:M,O:D,G:R,W:S)",
      "retain": "ERROR"
    }
  ],
  "jobs": [
    {
      "entry": 2,
      "sequence": 2,
      "name": "FAILED",
      "queue": "SYS$BATCH",
      "user": "SYSTEM",
      "owner": "[1,4]",
      "status": "RETAINED",
      "files": [
        {
          "spec": "_GOVAX$DUA1:[000000]FAILED.COM;1",
          "id": "(23,1,0)"
        }
      ],
      "priority": 100,
      "submitted": "2026-11-16T11:24:43Z",
      "completed": "2026-11-16T11:25:43Z",
      "completed_queue": "SYS$BATCH",
      "condition": 98962
    },
    {
      "entry": 1,
      "sequence": 1,
      "name": "WAITING",
      "queue": "SYS$BATCH",
      "user": "SYSTEM",
      "owner": "[1,4]",
      "status": "HOLDING",
      "files": [
        {
          "spec": "_GOVAX$DUA1:[000000]WAITING.COM;1",
          "id": "(24,1,0)"
        }
      ],
      "priority": 100,
      "submitted": "2026-11-16T11:24:43Z"
    }
  ]
}
`

// TestVersion1Loads: a Version 1 file reads as Version 2 (every queue a
// batch queue, form DEFAULT, a job's condition its vector's first) and is
// saved as Version 2.
func TestVersion1Loads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "qman.json")
	if err := os.WriteFile(path, []byte(version1File), fileMode); err != nil {
		t.Fatal(err)
	}

	d, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	q := d.Queue("SYS$BATCH")
	if d.Version != Version || q == nil || q.Kind != KindBatch || q.JobLimit != 2 || d.Form("DEFAULT") == nil || len(d.Forms) != 1 {
		t.Fatalf("read as %+v, queue %+v", d, q)
	}

	failed, waiting := d.Job(2), d.Job(1)
	if failed == nil || !slices.Equal(failed.Conditions, []uint32{98962}) || failed.Condition() != 98962 ||
		waiting == nil || waiting.Conditions != nil || d.Jobs[0] != waiting {
		t.Fatalf("jobs %+v %+v", failed, waiting)
	}

	if err := d.Save(path); err != nil {
		t.Fatal(err)
	}

	text, _ := os.ReadFile(path)
	for _, want := range []string{`"version": 2`, `"kind": "BATCH"`, `"conditions": [`, `"name": "DEFAULT"`} {
		if !strings.Contains(string(text), want) {
			t.Errorf("saved without %s:\n%s", want, text)
		}
	}

	if strings.Contains(string(text), `"condition"`) {
		t.Errorf("saved with Version 1's condition:\n%s", text)
	}

	back, err := Load(path)
	if err != nil || !slices.Equal(back.Job(2).Conditions, []uint32{98962}) {
		t.Errorf("read back: %v", err)
	}

	// Version 2 doesn't know Version 1's field.
	v2 := strings.Replace(version1File, `"version": 1`, `"version": 2`, 1)
	if _, err := Parse([]byte(v2)); err == nil || !strings.Contains(err.Error(), "condition") {
		t.Errorf("a Version 2 file with a condition: %v", err)
	}
}

// TestPrintRoundTrip: every Version 2 field written and read back the
// same; what Load refuses of a printer queue.
func TestPrintRoundTrip(t *testing.T) {
	d := withPrinter(t)
	_, _ = d.DefineForm("PRT161_F", 161, func(f *Form) {
		f.Length, f.Width, f.MarginTop, f.MarginLeft, f.MarginRight = 20, 60, 1, 3, 4
		f.Stock, f.Description, f.SheetFeed = "PRT161_STOCK", "Phase 161 form", true
		f.SetWrap(true)
	})
	_ = d.SetQueue("PRT161_A", func(q *Queue) {
		q.Form, q.DefaultForm = "PRT161_F", "PRT161_F"
		q.Defaults = Defaults{NoFeed: true, Flag: PagesOne, Burst: PagesAll, Trailer: PagesOne}
		q.Separate = Separate{Flag: true, Burst: true, Trailer: true}
		q.Processor, q.NoRecordBlocking, q.NoSizeSchedule, q.NoEnableGeneric = "PRTSMB", true, true, true
		q.BlockMinimum, q.BlockMaximum, q.Lowercase = 10, 1000, true
	})
	_, _, _ = d.CreateQueueOf("PRT161_G", KindGeneric, func(q *Queue) { q.Generic = []string{"PRT161_A"} })

	j := printJob("J", "PRT161_A", 3)
	j.JobCount, j.Operator, j.Lowercase, j.Characteristics = 3, "mount it", true, []int{101}
	j.Feed, j.Flag, j.Burst, j.Trailer = SwitchOff, PagesAll, PagesOne, PagesNone
	j.Files[0].Copies, j.Files[0].FirstPage, j.Files[0].LastPage = 5, 2, 4
	j.Files[0].Header, j.Files[0].Space, j.Files[0].Passall, j.Files[0].Delete = true, true, true, true
	j.Files[0].Feed, j.Files[0].Flag, j.Files[0].Burst, j.Files[0].Trailer = SwitchOn, SwitchOff, SwitchOn, SwitchOff
	submit(t, d, j, true)

	path := filepath.Join(t.TempDir(), "qman.json")
	if err := d.Save(path); err != nil {
		t.Fatal(err)
	}

	text, _ := os.ReadFile(path)

	back, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	again, _ := back.Marshal()
	if string(again) != string(text) {
		t.Errorf("read back differently:\n%s\n%s", text, again)
	}

	if bj := back.Job(j.Entry); bj.Size() != 45 || bj.Files[0] != j.Files[0] || bj.Form != "PRT161_F" {
		t.Errorf("job read back as %+v", bj)
	}

	if bq := back.Queue("PRT161_A"); bq.Defaults != d.Queue("PRT161_A").Defaults || bq.Device != "LPA0:" {
		t.Errorf("queue read back as %+v", bq)
	}

	cases := map[string]struct{ old, new string }{
		"a batch queue's device": {`"kind": "PRINTER"`, `"kind": "BATCH"`},
		"an unknown kind":        {`"kind": "PRINTER"`, `"kind": "TERMINAL"`},
		"a missing form":         {`"form": "PRT161_F"`, `"form": "NOSUCH161"`},
		"a job's missing form":   {`"name": "PRT161_F"`, `"name": "PRT161_Q"`},
		"a generic list's missing": {`"PRT161_A"
      ]`, `"NOSUCH161"
      ]`},
		"no DEFAULT number 0": {`"number": 0`, `"number": 7`},
		"a bad page choice":   {`"flag": "ALL"`, `"flag": "SOME"`},
	}

	for name, c := range cases {
		if !strings.Contains(string(text), c.old) {
			t.Errorf("%s: the file has no %s", name, c.old)

			continue
		}

		if _, err := Parse([]byte(strings.Replace(string(text), c.old, c.new, 1))); err == nil {
			t.Errorf("%s: read", name)
		}
	}

	// Two queues started on one printer.
	_, _, _ = back.CreateQueueOf("PRT161_B", KindPrinter, func(q *Queue) { q.Device = "LPA0:" })
	back.Queue("PRT161_B").State = QueueStarted

	if err := back.Check(); err == nil || !strings.Contains(err.Error(), "both started") {
		t.Errorf("two queues started on LPA0: %v", err)
	}
}

// TestStartQueueOn: a printer queue's START finds its printer by its
// device's name, and refuses as VMS 7.1 did (A.4's Q04, Q08, Q10, Q11),
// each refusal Kept, the queue stopped with the node recorded; a queue
// started holds the printer by its physical name, so another queue
// naming the printer by a logical name is DEVALLOC.
func TestStartQueueOn(t *testing.T) {
	t.Parallel()

	d := New()
	printers := map[string]PrinterInfo{
		"LPA0:":     {Name: "LPA0", Lowercase: true},
		"SYS$LPA0:": {Name: "LPA0"},
	}
	find := func(device string) (PrinterInfo, string) {
		if p, ok := printers[device]; ok {
			return p, ""
		}

		return PrinterInfo{}, "SS$_NOSUCHDEV"
	}

	for name, device := range map[string]string{"P_A": "LPA0:", "P_B": "SYS$LPA0:", "P_D": "", "P_E": "LPA9:"} {
		if _, _, err := d.CreateQueueOf(name, KindPrinter, func(q *Queue) { q.Device = device }); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}

	if err := d.StartQueueOn("P_A", "GOVAX", find); err != nil {
		t.Fatalf("P_A: %v", err)
	}

	if q := d.Queue("P_A"); q.State != QueueStarted || q.Printer != "LPA0" || !q.Lowercase || q.Node != "GOVAX" {
		t.Errorf("P_A started: %+v", q)
	}

	for name, want := range map[string]string{"P_B": "SS$_DEVALLOC", "P_D": "SS$_IVDEVNAM", "P_E": "SS$_NOSUCHDEV"} {
		err := d.StartQueueOn(name, "GOVAX", find)
		if !refusedWith(err, want) || !IsKept(err) {
			t.Errorf("%s: %v, want %s kept", name, err, want)
		}

		if q := d.Queue(name); q.State != QueueStopped || q.Node != "GOVAX" || q.Printer != "" {
			t.Errorf("%s refused: %+v", name, q)
		}
	}
}

// TestRouteGeneric: a started generic queue's pending jobs go, keeping
// their entries, to a started printer queue that runs nothing else and
// suits them (A.4's G03 to G07): the first of its list, or with none any
// printer queue /ENABLE_GENERIC; a job no queue takes stays, as do a
// stopped generic queue's.
func TestRouteGeneric(t *testing.T) {
	d := withPrinter(t)

	for _, step := range []func() error{
		func() error {
			_, _, err := d.CreateQueueOf("PRT161_B", KindPrinter, func(q *Queue) { q.Device = "LPA1:" })
			return err
		},
		func() error {
			_, _, err := d.CreateQueueOf("PRT161_G", KindGeneric, func(q *Queue) { q.Generic = []string{"PRT161_B", "PRT161_A"} })
			return err
		},
		func() error { _, _, err := d.CreateQueueOf("PRT161_H", KindGeneric, nil); return err },
		func() error { return d.StartQueue("PRT161_G", "GOVAX") },
		func() error { return d.StartQueue("PRT161_H", "GOVAX") },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}

	// PRT161_B is stopped: the first job goes to PRT161_A; the second
	// waits, PRT161_A having a job of its own to run.
	one := submit(t, d, printJob("ONE", "PRT161_G", 1), false)
	two := submit(t, d, printJob("TWO", "PRT161_G", 1), false)

	if moved := d.RouteGeneric(); len(moved) != 1 || moved[0] != one || one.Queue != "PRT161_A" || two.Queue != "PRT161_G" {
		t.Errorf("first route: %v; ONE in %s, TWO in %s", moved, one.Queue, two.Queue)
	}

	// Once PRT161_B starts, it takes the second.
	if err := d.StartQueue("PRT161_B", "GOVAX"); err != nil {
		t.Fatal(err)
	}

	if moved := d.RouteGeneric(); len(moved) != 1 || two.Queue != "PRT161_B" {
		t.Errorf("second route: %v; TWO in %s", moved, two.Queue)
	}

	// /GENERIC with no list: any printer queue but one /NOENABLE_GENERIC.
	for _, j := range []*Job{one, two} {
		_, _ = d.DeleteJob(j.Entry, "", t0)
	}

	if err := d.SetQueue("PRT161_A", func(q *Queue) { q.NoEnableGeneric = true }); err != nil {
		t.Fatal(err)
	}

	three := submit(t, d, printJob("THREE", "PRT161_H", 1), false)
	four := submit(t, d, printJob("FOUR", "PRT161_H", 1), false)

	if d.RouteGeneric(); three.Queue != "PRT161_B" || four.Queue != "PRT161_H" {
		t.Errorf("no list: THREE in %s, FOUR in %s", three.Queue, four.Queue)
	}

	// A stopped generic queue keeps its jobs.
	_, _ = d.DeleteJob(three.Entry, "", t0)

	if err := d.StopQueueNext("PRT161_H"); err != nil {
		t.Fatal(err)
	}

	if moved := d.RouteGeneric(); len(moved) != 0 || four.Queue != "PRT161_H" {
		t.Errorf("stopped: %v; FOUR in %s", moved, four.Queue)
	}
}

// TestJobFormMounted holds the queue to VMS 7.1's rule for a job on
// another form of the mounted form's stock (testdata/prt211): when the
// job starts, its form is the queue's mounted form, so the form can't be
// deleted until a job on another form has started.
func TestJobFormMounted(t *testing.T) {
	d := withPrinter(t)
	_, _ = d.DefineForm("P211N", 2111, func(f *Form) { f.Stock = "DEFAULT"; f.Width = 60 })
	_, _ = d.DefineForm("OTHER", 2112, func(f *Form) { f.Stock = "PAPER2" })

	q := d.Queue("PRT161_A")

	run := func(name, form string) {
		t.Helper()

		j := printJob(name, "PRT161_A", 1)
		j.Form = form
		submit(t, d, j, false)

		if _, err := d.StartJob(j.Entry, t0); err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		d.Finish(j.Entry, 1, t0)
	}

	run("ON_N", "P211N")

	if q.Form != "P211N" {
		t.Errorf("after a job on P211N the mounted form is %q", q.Form)
	}

	if err := d.DeleteForm("P211N"); !refusedWith(err, "JBC$_REFERENCED") {
		t.Errorf("DELETE/FORM of the mounted form: %v, want JBC$_REFERENCED", err)
	}

	run("ON_DEFAULT", "DEFAULT")

	if q.Form != "DEFAULT" {
		t.Errorf("after a job on DEFAULT the mounted form is %q", q.Form)
	}

	if err := d.DeleteForm("P211N"); err != nil {
		t.Errorf("DELETE/FORM once another form is mounted: %v", err)
	}

	// A job on a form of another stock doesn't start, and mounts nothing.
	other := printJob("ON_OTHER", "PRT161_A", 1)
	other.Form = "OTHER"
	submit(t, d, other, false)

	if next := d.NextJob("PRT161_A"); next != nil {
		t.Errorf("a job of another stock would start: %v", next.Name)
	}

	if q.Form != "DEFAULT" {
		t.Errorf("a waiting job changed the mounted form to %q", q.Form)
	}
}
