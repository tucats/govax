package corevms

import (
	"strings"

	"github.com/tucats/govax/internal/jobqueue"
)

// $GETQUI's items of printer queues, print jobs, their files, and forms
// (docs/planning/PHASE-161 - print queues.md, subtask 14), as VMS 7.1
// answered them (testdata/prt161: the first run's Q02 and services 3 to
// 22, the second run's M02, M07, M09A, and services 7 to 17). Each item
// comes back in its own size whatever the buffer: a form's length and
// top and bottom margins a byte, its width and left and right margins a
// word; JOB_COPIES, JOB_COPIES_DONE, and FILE_COPIES a byte;
// FILE_IDENTIFICATION 28 bytes.

// quiFormItems are a form's items.
var quiFormItems = map[uint16]func(quiObject) itemValue{
	quiCode("FORM_NAME"):          func(o quiObject) itemValue { return itemString(o.form.Name) },
	quiCode("FORM_NUMBER"):        func(o quiObject) itemValue { return itemLong(uint32(o.form.Number)) },
	quiCode("FORM_LENGTH"):        func(o quiObject) itemValue { return itemByte(uint8(o.form.Length)) },
	quiCode("FORM_WIDTH"):         func(o quiObject) itemValue { return itemWord(uint16(o.form.Width)) },
	quiCode("FORM_MARGIN_TOP"):    func(o quiObject) itemValue { return itemByte(uint8(o.form.MarginTop)) },
	quiCode("FORM_MARGIN_BOTTOM"): func(o quiObject) itemValue { return itemByte(uint8(o.form.MarginBottom)) },
	quiCode("FORM_MARGIN_LEFT"):   func(o quiObject) itemValue { return itemWord(uint16(o.form.MarginLeft)) },
	quiCode("FORM_MARGIN_RIGHT"):  func(o quiObject) itemValue { return itemWord(uint16(o.form.MarginRight)) },
	quiCode("FORM_STOCK"):         func(o quiObject) itemValue { return itemString(o.form.Stock) },
	quiCode("FORM_DESCRIPTION"):   func(o quiObject) itemValue { return itemString(o.form.Description) },
	quiCode("FORM_FLAGS"):         func(o quiObject) itemValue { return itemLong(formFlags(o.form)) },
	// govax has no device control library (Decision 1): no setup
	// modules.
	quiCode("FORM_SETUP_MODULES"): func(quiObject) itemValue { return itemString("") },
	quiCode("PAGE_SETUP_MODULES"): func(quiObject) itemValue { return itemString("") },
}

// formFlags is a form's FORM_FLAGS: SHEET_FEED, TRUNCATE, WRAP (DEFAULT's
// 2, a /WRAP form's 4: M02).
func formFlags(f *jobqueue.Form) uint32 {
	return maskIf(f.SheetFeed, "FORM_SHEET_FEED") | maskIf(f.Truncate, "FORM_TRUNCATE") | maskIf(f.Wrap, "FORM_WRAP")
}

// maskIf is the QUI$M_ mask name when on is true, else 0.
func maskIf(on bool, name string) uint32 {
	if on {
		return quiMask(name)
	}

	return 0
}

// pagesMask is the QUI$M_ bits for a /FLAG, /BURST, or /TRAILER setting
// (each =ALL or =ONE): the name's bit for ALL, its _ONE for ONE, none for
// no setting or the negative.
func pagesMask(p jobqueue.Pages, name string) uint32 {
	switch p {
	case jobqueue.PagesAll:
		return quiMask(name)
	case jobqueue.PagesOne:
		return quiMask(name + "_ONE")
	}

	return 0
}

// printingQueueFlags is the part of a printer or generic queue's
// QUEUE_FLAGS its printing options give: its kind (PRINTER, and for a
// generic printer queue GENERIC too: G02's 29499904);
// /DEFAULT's FEED (FILE_PAGINATE) and file pages (FILE_FLAG,
// FILE_FLAG_ONE, ...); /SEPARATE's job pages (JOB_FLAG, ...);
// RECORD_BLOCKING and JOB_SIZE_SCHED unless turned off; and
// a printer queue's GENERIC_SELECTION unless /NOENABLE_GENERIC. A new printer queue's was
// %X01C22400 (Q02's 29500416), a generic queue's %X01C22200 (service
// 18), M05's queue's 25386312.
func printingQueueFlags(q *jobqueue.Queue) uint32 {
	flags := maskIf(q.Kind.Printing(), "QUEUE_PRINTER") |
		maskIf(q.Kind == jobqueue.KindGeneric, "QUEUE_GENERIC") |
		maskIf(!q.Defaults.NoFeed, "QUEUE_FILE_PAGINATE") |
		pagesMask(q.Defaults.Flag, "QUEUE_FILE_FLAG") |
		pagesMask(q.Defaults.Burst, "QUEUE_FILE_BURST") |
		pagesMask(q.Defaults.Trailer, "QUEUE_FILE_TRAILER") |
		maskIf(q.Separate.Flag, "QUEUE_JOB_FLAG") |
		maskIf(q.Separate.Burst, "QUEUE_JOB_BURST") |
		maskIf(q.Separate.Trailer, "QUEUE_JOB_TRAILER") |
		maskIf(!q.NoRecordBlocking, "QUEUE_RECORD_BLOCKING") |
		maskIf(!q.NoSizeSchedule, "QUEUE_JOB_SIZE_SCHED") |
		maskIf(q.Kind == jobqueue.KindPrinter && !q.NoEnableGeneric, "QUEUE_GENERIC_SELECTION")

	return flags | quiMask("QUEUE_SWAP")
}

// formName is a printing queue's form, the mounted or the default one: a
// generic queue has none of its own, and VMS 7.1 gave DEFAULT for both
// (service 18).
func formName(q *jobqueue.Queue, name string) string {
	if name == "" && q.Kind.Printing() {
		return jobqueue.DefaultFormName
	}

	return name
}

// stockOf is the stock of the form called name, "" for no form.
func (o quiObject) stockOf(name string) itemValue {
	if f := o.d.Form(name); f != nil {
		return itemString(f.Stock)
	}

	return itemString("")
}

// genericTarget is a generic queue's GENERIC_TARGET: its printer queues'
// names (VMS 7.1's one name, service 18; several separated by commas,
// govax's choice, unconfirmed).
func genericTarget(q *jobqueue.Queue) string {
	if q.Kind != jobqueue.KindGeneric {
		return ""
	}

	return strings.Join(q.Generic, ",")
}

// pendingBlocks is a queue's PENDING_JOB_BLOCK_COUNT: its pending jobs'
// sizes, summed (a batch job's size is 0).
func (o quiObject) pendingBlocks() itemValue {
	n := 0

	for _, j := range o.d.QueueJobs(o.queue.Name) {
		if j.Status == jobqueue.JobPending {
			n += o.jobSize(j)
		}
	}

	return itemLong(uint32(n))
}

// printQueueItems are the queue items a printer or generic queue gives
// its own values for (quiQueueItems has the rest, and a batch queue's).
var printQueueItems = map[uint16]func(quiObject) itemValue{
	quiCode("DEVICE_NAME"):        func(o quiObject) itemValue { return itemString(o.queue.Device) },
	quiCode("FORM_NAME"):          func(o quiObject) itemValue { return itemString(formName(o.queue, o.queue.Form)) },
	quiCode("FORM_STOCK"):         func(o quiObject) itemValue { return o.stockOf(formName(o.queue, o.queue.Form)) },
	quiCode("DEFAULT_FORM_NAME"):  func(o quiObject) itemValue { return itemString(formName(o.queue, o.queue.DefaultForm)) },
	quiCode("DEFAULT_FORM_STOCK"): func(o quiObject) itemValue { return o.stockOf(formName(o.queue, o.queue.DefaultForm)) },
	quiCode("PROCESSOR"):          func(o quiObject) itemValue { return itemString(o.queue.Processor) },
	quiCode("JOB_SIZE_MINIMUM"):   func(o quiObject) itemValue { return itemLong(uint32(o.queue.BlockMinimum)) },
	quiCode("JOB_SIZE_MAXIMUM"):   func(o quiObject) itemValue { return itemLong(uint32(o.queue.BlockMaximum)) },
	quiCode("GENERIC_TARGET"):     func(o quiObject) itemValue { return itemString(genericTarget(o.queue)) },
	quiCode("JOB_RESET_MODULES"):  func(quiObject) itemValue { return itemString("") },
}

// jobSize is a job's JOB_SIZE: a print job's blocks, its files' times
// their copies, times its job count (M09A's 24); a batch job's 0.
func (o quiObject) jobSize(j *jobqueue.Job) int {
	if !o.printJob(j) {
		return 0
	}

	return j.Size()
}

// printJob reports whether j is a print job: PRINT's, or one in a
// printer or generic queue.
func (o quiObject) printJob(j *jobqueue.Job) bool {
	if j.Print {
		return true
	}

	q := o.d.Queue(j.Queue)

	return q != nil && q.Kind.Printing()
}

// switchMask is the QUI$M_ bits for a /[NO]FEED-like setting: the name's
// bit and its _EXP (explicitly given) for the positive, _EXP alone for
// the negative, none when not given.
func switchMask(s jobqueue.Switch, name string) uint32 {
	switch s {
	case jobqueue.SwitchOn:
		return quiMask(name) | quiMask(name+"_EXP")
	case jobqueue.SwitchOff:
		return quiMask(name + "_EXP")
	}

	return 0
}

// pagesExpMask is pagesMask with the _EXP bit of a setting given: VMS
// 7.1's job with its files' /BURST, /FLAG, and /TRAILER had each bit and
// its _EXP (service 21's JOB_FLAGS %X0010A2DA).
func pagesExpMask(p jobqueue.Pages, name string) uint32 {
	if p == jobqueue.PagesDefault {
		return 0
	}

	return pagesMask(p, name) | quiMask(name+"_EXP")
}

// printJobFlags is the part of a print job's JOB_FLAGS its printing
// options give: /LOWERCASE, and the file options given before the files
// (/FEED's JOB_FILE_PAGINATE, /FLAG's JOB_FILE_FLAG, ...), each with its
// _EXP.
func printJobFlags(j *jobqueue.Job) uint32 {
	return maskIf(j.Lowercase, "JOB_LOWERCASE") |
		switchMask(j.Feed, "JOB_FILE_PAGINATE") |
		pagesExpMask(j.Flag, "JOB_FILE_FLAG") |
		pagesExpMask(j.Burst, "JOB_FILE_BURST") |
		pagesExpMask(j.Trailer, "JOB_FILE_TRAILER")
}

// printJobItems are the job items of a print job (and a batch job's
// value of each: none, 0, or a copy).
var printJobItems = map[uint16]func(quiObject) itemValue{
	quiCode("JOB_COPIES"):       func(o quiObject) itemValue { return itemByte(uint8(o.job.Count())) },
	quiCode("JOB_COPIES_DONE"):  func(quiObject) itemValue { return itemByte(0) },
	quiCode("FORM_NAME"):        func(o quiObject) itemValue { return itemString(o.job.Form) },
	quiCode("FORM_STOCK"):       func(o quiObject) itemValue { return o.stockOf(o.job.Form) },
	quiCode("OPERATOR_REQUEST"): func(o quiObject) itemValue { return itemString(o.job.Operator) },
	quiCode("CHARACTERISTICS"): func(o quiObject) itemValue {
		return itemString(string(characteristicMask(o.job.Characteristics)))
	},
}

// fileFlags is a job's file's FILE_FLAGS: its own /BURST, /FLAG, and
// /TRAILER, each with its _EXP; /DELETE (a batch job's /DELETE too);
// /SPACE, /HEADER, /PASSALL; and PAGINATE when it is paginated (its own
// /FEED, else its job's, else its queue's /DEFAULT), with _EXP when it
// says so itself. M09A's /COPIES=2/FLAG file was 560, its
// /HEADER/PAGES=(1,1)/SPACE file 776. (Whether a flag page its job or
// queue gives it sets FILE_FLAG is unconfirmed: govax's doesn't.)
func (o quiObject) fileFlags() uint32 {
	f := &o.job.Files[o.file]

	flags := switchMask(f.Burst, "FILE_BURST") | switchMask(f.Flag, "FILE_FLAG") |
		switchMask(f.Trailer, "FILE_TRAILER") |
		maskIf(f.Delete || o.job.Delete, "FILE_DELETE") |
		maskIf(f.Space, "FILE_DOUBLE_SPACE") | maskIf(f.Header, "FILE_PAGE_HEADER") |
		maskIf(f.Passall, "FILE_PASSALL")

	if !o.printJob(o.job) {
		return flags
	}

	feed := f.Feed
	if feed == jobqueue.SwitchDefault {
		feed = o.job.Feed
	}

	if feed == jobqueue.SwitchDefault {
		if q := o.queue; q != nil && q.Defaults.NoFeed {
			feed = jobqueue.SwitchOff
		} else {
			feed = jobqueue.SwitchOn
		}
	}

	flags |= maskIf(feed == jobqueue.SwitchOn, "FILE_PAGINATE")
	flags |= maskIf(f.Feed != jobqueue.SwitchDefault, "FILE_PAGINATE_EXP")

	return flags
}

// fileIdentification is a file's FILE_IDENTIFICATION, NAM$T_DVI,
// NAM$W_FID, and NAM$W_DID together (28 bytes): its device's name,
// counted, in 16 bytes ("\x0C_GOVAX$DUA0"), its file ID, and its
// directory's (service 8: "_SIMVAX$DUA1", (21,1,0), (12,1,0)).
func fileIdentification(f *jobqueue.File) itemValue {
	device := f.Spec
	if i := strings.IndexByte(device, ':'); i >= 0 {
		device = device[:i]
	}

	device = device[:min(len(device), 15)]

	var b strings.Builder

	b.WriteByte(byte(len(device)))
	b.WriteString(device)
	b.WriteString(strings.Repeat("\x00", 15-len(device)))

	for _, id := range []jobqueue.FileID{f.ID, f.Directory} {
		b.WriteString(littleEndian(uint64(id.Number&0xFFFF), 2))
		b.WriteString(littleEndian(uint64(id.Sequence), 2))
		b.WriteString(littleEndian(uint64(uint16(id.RVN&0xFF)|uint16(id.Number>>16)<<8), 2))
	}

	return itemString(b.String())
}
