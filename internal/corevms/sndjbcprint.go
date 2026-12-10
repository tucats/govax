package corevms

import (
	"maps"
	"strings"

	"github.com/tucats/govax/internal/jobqueue"
)

// $SNDJBC's printer queue and form items (docs/planning/PHASE-161 -
// print queues.md, subtask 8), the System Services manual's, as VMS 7.1
// took them (testdata/prt161's prt161q.mar and prt161r.mar, A.4 and
// A.5):
//
//   - a queue's kind, PRINTER (CREATE_QUEUE's default: VMS 7.1 made a
//     printer queue of a request with no kind), and its printer,
//     DEVICE_NAME;
//   - its forms, mounted (FORM_NAME, FORM_NUMBER) and default
//     (DEFAULT_FORM_NAME, DEFAULT_FORM_NUMBER);
//   - /DEFAULT's options (PAGINATE, FILE_FLAG, FILE_FLAG_ONE, ...), and
//     /SEPARATE's (JOB_FLAG, JOB_BURST, JOB_TRAILER), each with its NO_;
//   - PROCESSOR (PRTSMB, the only one govax has), RECORD_BLOCKING,
//     JOB_SIZE_SCHEDULING, JOB_SIZE_MINIMUM and _MAXIMUM, and
//     GENERIC_SELECTION, each with its NO_;
//   - DEFINE_FORM's FORM_NAME and FORM_NUMBER, the form's size, margins,
//     stock, description, and FORM_TRUNCATE, FORM_WRAP, FORM_SHEET_FEED,
//     each with its NO_.
//
// govax has no device control library (Decision 1), so a
// LIBRARY_SPECIFICATION, JOB_RESET_MODULES, FORM_SETUP_MODULES, or
// PAGE_SETUP_MODULES that names one, and a PROCESSOR other than PRTSMB,
// is JBC$_NOTSUPPORTED; each NO_ is taken. ALTER_QUEUE refuses
// LIBRARY_SPECIFICATION, NO_LIBRARY_SPECIFICATION, and PROCESSOR with
// JBC$_INVITMCOD, as VMS 7.1's did (A.5).

func init() {
	maps.Copy(sjcItems, printerQueueItems)
	maps.Copy(sjcItems, formItems)
}

// sjcDefineForm is DEFINE_FORM: the form FORM_NAME and FORM_NUMBER name
// (JBC$_MISREQPAR without both), with the form items' changes.
func sjcDefineForm(env *Environment, r *sjcRequest) uint32 {
	switch {
	case r.unsupported:
		return jbcNotSupported
	case !r.hasFormName || !r.hasFormNum:
		return jbcMisReqPar
	}

	return sjcStatus(env.DefineForm(r.formName, r.formNumber, func(f *jobqueue.Form) {
		for _, s := range r.formSets {
			s(f)
		}
	}))
}

// sjcDeleteForm is DELETE_FORM: the form FORM_NAME names, or FORM_NUMBER
// numbers (JBC$_MISREQPAR without either).
func sjcDeleteForm(env *Environment, r *sjcRequest) uint32 {
	name := r.formName

	switch {
	case r.hasFormName:
	case r.hasFormNum:
		n, err := env.FormNamed(r.formNumber)
		if err != nil {
			return sjcStatus(err)
		}

		name = n
	default:
		return jbcMisReqPar
	}

	return sjcStatus(env.DeleteForm(name))
}

// sjcItemFn is how a $SNDJBC item is read into the request.
type sjcItemFn = func(env *Environment, e itemListEntry, r *sjcRequest) uint32

// sjcText makes an item whose value is text, handed to take.
func sjcText(take func(r *sjcRequest, text string)) sjcItemFn {
	return func(env *Environment, e itemListEntry, r *sjcRequest) uint32 {
		data, st := env.itemBytes(e)
		if st != 0 {
			return st
		}

		take(r, string(data))

		return 0
	}
}

// sjcLongword makes an item whose value is a longword, handed to take.
func sjcLongword(take func(r *sjcRequest, v int)) sjcItemFn {
	return func(env *Environment, e itemListEntry, r *sjcRequest) uint32 {
		v, st := env.itemNumber(e, 4)
		if st != 0 {
			return st
		}

		take(r, signed(uint32(v)))

		return 0
	}
}

// sjcAlways makes an item with no value that changes the request.
func sjcAlways(take func(r *sjcRequest)) sjcItemFn {
	return func(_ *Environment, _ itemListEntry, r *sjcRequest) uint32 {
		take(r)

		return 0
	}
}

// sjcDefaults makes an item that changes a printer queue's /DEFAULT.
func sjcDefaults(apply func(o *jobqueue.Defaults)) sjcItemFn {
	return sjcFlag(func(q *jobqueue.Queue) { apply(&q.Defaults) })
}

// sjcSeparate makes an item that changes a printer queue's /SEPARATE.
func sjcSeparate(apply func(o *jobqueue.Separate)) sjcItemFn {
	return sjcFlag(func(q *jobqueue.Queue) { apply(&q.Separate) })
}

// sjcFormNumber makes an item that names one of a queue's forms by its
// number: the form's name is looked up when the function runs
// (JBC$_NOSUCHFORM if none has it), and set gives it to the queue. To
// DELETE_FORM, FORM_NUMBER is the form to delete (mine).
func sjcFormNumber(set func(q *jobqueue.Queue, name string), mine bool) sjcItemFn {
	return sjcLongword(func(r *sjcRequest, n int) {
		if mine {
			r.formNumber, r.hasFormNum = n, true
		}

		r.formNumbers = append(r.formNumbers, func(env *Environment) error {
			name, err := env.FormNamed(n)
			if err == nil {
				r.sets = append(r.sets, func(q *jobqueue.Queue) { set(q, name) })
			}

			return err
		})
	})
}

// sjcNoLibrary makes an item naming a device control module or library,
// which govax doesn't have: one that names nothing is taken, anything
// else is JBC$_NOTSUPPORTED (Decision 1). alter says whether ALTER_QUEUE
// takes it.
func sjcNoLibrary(alter bool) sjcItemFn {
	return sjcText(func(r *sjcRequest, text string) {
		if strings.TrimSpace(text) != "" {
			r.unsupported = true
		}

		r.notAlterable = r.notAlterable || !alter
	})
}

// printerQueueItems are a printer queue's items.
var printerQueueItems = map[uint16]sjcItemFn{
	sjcCode("PRINTER"): sjcAlways(func(r *sjcRequest) { r.kind = jobqueue.KindPrinter }),
	sjcCode("DEVICE_NAME"): sjcText(func(r *sjcRequest, text string) {
		device := strings.ToUpper(strings.TrimSpace(text))
		r.sets = append(r.sets, func(q *jobqueue.Queue) { q.Device = device })
	}),
	sjcCode("FORM_NAME"): sjcText(func(r *sjcRequest, text string) {
		name := strings.ToUpper(strings.TrimSpace(text))
		r.formName, r.hasFormName = name, true
		r.sets = append(r.sets, func(q *jobqueue.Queue) { q.Form = name })
	}),
	sjcCode("FORM_NUMBER"): sjcFormNumber(func(q *jobqueue.Queue, name string) { q.Form = name }, true),
	sjcCode("DEFAULT_FORM_NAME"): sjcText(func(r *sjcRequest, text string) {
		name := strings.ToUpper(strings.TrimSpace(text))
		r.sets = append(r.sets, func(q *jobqueue.Queue) { q.DefaultForm = name })
	}),
	sjcCode("DEFAULT_FORM_NUMBER"): sjcFormNumber(func(q *jobqueue.Queue, name string) { q.DefaultForm = name }, false),

	sjcCode("PAGINATE"):          sjcDefaults(func(o *jobqueue.Defaults) { o.NoFeed = false }),
	sjcCode("NO_PAGINATE"):       sjcDefaults(func(o *jobqueue.Defaults) { o.NoFeed = true }),
	sjcCode("FILE_FLAG"):         sjcDefaults(func(o *jobqueue.Defaults) { o.Flag = jobqueue.PagesAll }),
	sjcCode("FILE_FLAG_ONE"):     sjcDefaults(func(o *jobqueue.Defaults) { o.Flag = jobqueue.PagesOne }),
	sjcCode("NO_FILE_FLAG"):      sjcDefaults(func(o *jobqueue.Defaults) { o.Flag = jobqueue.PagesDefault }),
	sjcCode("FILE_BURST"):        sjcDefaults(func(o *jobqueue.Defaults) { o.Burst = jobqueue.PagesAll }),
	sjcCode("FILE_BURST_ONE"):    sjcDefaults(func(o *jobqueue.Defaults) { o.Burst = jobqueue.PagesOne }),
	sjcCode("NO_FILE_BURST"):     sjcDefaults(func(o *jobqueue.Defaults) { o.Burst = jobqueue.PagesDefault }),
	sjcCode("FILE_TRAILER"):      sjcDefaults(func(o *jobqueue.Defaults) { o.Trailer = jobqueue.PagesAll }),
	sjcCode("FILE_TRAILER_ONE"):  sjcDefaults(func(o *jobqueue.Defaults) { o.Trailer = jobqueue.PagesOne }),
	sjcCode("NO_FILE_TRAILER"):   sjcDefaults(func(o *jobqueue.Defaults) { o.Trailer = jobqueue.PagesDefault }),
	sjcCode("JOB_FLAG"):          sjcSeparate(func(o *jobqueue.Separate) { o.Flag = true }),
	sjcCode("NO_JOB_FLAG"):       sjcSeparate(func(o *jobqueue.Separate) { o.Flag = false }),
	sjcCode("JOB_BURST"):         sjcSeparate(func(o *jobqueue.Separate) { o.Burst = true }),
	sjcCode("NO_JOB_BURST"):      sjcSeparate(func(o *jobqueue.Separate) { o.Burst = false }),
	sjcCode("JOB_TRAILER"):       sjcSeparate(func(o *jobqueue.Separate) { o.Trailer = true }),
	sjcCode("NO_JOB_TRAILER"):    sjcSeparate(func(o *jobqueue.Separate) { o.Trailer = false }),
	sjcCode("JOB_RESET_MODULES"): sjcNoLibrary(true),

	sjcCode("NO_JOB_RESET_MODULES"):     sjcAlways(func(*sjcRequest) {}),
	sjcCode("LIBRARY_SPECIFICATION"):    sjcNoLibrary(false),
	sjcCode("NO_LIBRARY_SPECIFICATION"): sjcAlways(func(r *sjcRequest) { r.notAlterable = true }),
	sjcCode("PROCESSOR"): sjcText(func(r *sjcRequest, text string) {
		r.notAlterable = true

		if !strings.EqualFold(strings.TrimSpace(text), jobqueue.Processor) {
			r.unsupported = true

			return
		}

		r.sets = append(r.sets, func(q *jobqueue.Queue) { q.Processor = jobqueue.Processor })
	}),
	sjcCode("NO_PROCESSOR"):           sjcFlag(func(q *jobqueue.Queue) { q.Processor = "" }),
	sjcCode("RECORD_BLOCKING"):        sjcFlag(func(q *jobqueue.Queue) { q.NoRecordBlocking = false }),
	sjcCode("NO_RECORD_BLOCKING"):     sjcFlag(func(q *jobqueue.Queue) { q.NoRecordBlocking = true }),
	sjcCode("JOB_SIZE_SCHEDULING"):    sjcFlag(func(q *jobqueue.Queue) { q.NoSizeSchedule = false }),
	sjcCode("NO_JOB_SIZE_SCHEDULING"): sjcFlag(func(q *jobqueue.Queue) { q.NoSizeSchedule = true }),
	sjcCode("JOB_SIZE_MINIMUM"):       sjcAttribute(func(q *jobqueue.Queue, v uint32) { q.BlockMinimum = signed(v) }),
	sjcCode("JOB_SIZE_MAXIMUM"):       sjcAttribute(func(q *jobqueue.Queue, v uint32) { q.BlockMaximum = signed(v) }),
	sjcCode("NO_JOB_SIZE_MINIMUM"):    sjcFlag(func(q *jobqueue.Queue) { q.BlockMinimum = 0 }),
	sjcCode("NO_JOB_SIZE_MAXIMUM"):    sjcFlag(func(q *jobqueue.Queue) { q.BlockMaximum = 0 }),
	sjcCode("GENERIC_SELECTION"):      sjcFlag(func(q *jobqueue.Queue) { q.NoEnableGeneric = false }),
	sjcCode("NO_GENERIC_SELECTION"):   sjcFlag(func(q *jobqueue.Queue) { q.NoEnableGeneric = true }),

	// GENERIC_QUEUE makes CREATE_QUEUE's queue a generic printer queue
	// (a generic batch queue is JBC$_NOTSUPPORTED, Decision 1); each
	// GENERIC_TARGET names one of its printer queues, the request's
	// together its list (service 14; subtask 15).
	sjcCode("GENERIC_QUEUE"):    sjcAlways(func(r *sjcRequest) { r.generic = true }),
	sjcCode("NO_GENERIC_QUEUE"): sjcAlways(func(r *sjcRequest) { r.generic = false }),
	sjcCode("GENERIC_TARGET"): sjcText(func(r *sjcRequest, text string) {
		r.genericTargets = append(r.genericTargets, strings.ToUpper(strings.TrimSpace(text)))
	}),
}

// formSet makes an item that changes the form DEFINE_FORM defines.
func formSet(apply func(f *jobqueue.Form)) sjcItemFn {
	return sjcAlways(func(r *sjcRequest) { r.formSets = append(r.formSets, apply) })
}

// formNumber makes a form's longword item.
func formNumber(apply func(f *jobqueue.Form, v int)) sjcItemFn {
	return sjcLongword(func(r *sjcRequest, v int) {
		r.formSets = append(r.formSets, func(f *jobqueue.Form) { apply(f, v) })
	})
}

// formItems are DEFINE_FORM's items (FORM_NAME and FORM_NUMBER are
// printerQueueItems', which name a form to a queue too).
var formItems = map[uint16]sjcItemFn{
	sjcCode("FORM_LENGTH"):        formNumber(func(f *jobqueue.Form, v int) { f.Length = v }),
	sjcCode("FORM_WIDTH"):         formNumber(func(f *jobqueue.Form, v int) { f.Width = v }),
	sjcCode("FORM_MARGIN_TOP"):    formNumber(func(f *jobqueue.Form, v int) { f.MarginTop = v }),
	sjcCode("FORM_MARGIN_BOTTOM"): formNumber(func(f *jobqueue.Form, v int) { f.MarginBottom = v }),
	sjcCode("FORM_MARGIN_LEFT"):   formNumber(func(f *jobqueue.Form, v int) { f.MarginLeft = v }),
	sjcCode("FORM_MARGIN_RIGHT"):  formNumber(func(f *jobqueue.Form, v int) { f.MarginRight = v }),
	sjcCode("FORM_STOCK"): sjcText(func(r *sjcRequest, text string) {
		stock := strings.ToUpper(strings.TrimSpace(text))
		r.formSets = append(r.formSets, func(f *jobqueue.Form) { f.Stock = stock })
	}),
	sjcCode("FORM_DESCRIPTION"): sjcText(func(r *sjcRequest, text string) {
		r.formSets = append(r.formSets, func(f *jobqueue.Form) { f.Description = text })
	}),
	sjcCode("FORM_TRUNCATE"):         formSet(func(f *jobqueue.Form) { f.Truncate = true }),
	sjcCode("NO_FORM_TRUNCATE"):      formSet(func(f *jobqueue.Form) { f.Truncate = false }),
	sjcCode("FORM_WRAP"):             formSet(func(f *jobqueue.Form) { f.SetWrap(true) }),
	sjcCode("NO_FORM_WRAP"):          formSet(func(f *jobqueue.Form) { f.SetWrap(false) }),
	sjcCode("FORM_SHEET_FEED"):       formSet(func(f *jobqueue.Form) { f.SheetFeed = true }),
	sjcCode("NO_FORM_SHEET_FEED"):    formSet(func(f *jobqueue.Form) { f.SheetFeed = false }),
	sjcCode("FORM_SETUP_MODULES"):    sjcNoLibrary(true),
	sjcCode("NO_FORM_SETUP_MODULES"): sjcAlways(func(*sjcRequest) {}),
	sjcCode("PAGE_SETUP_MODULES"):    sjcNoLibrary(true),
	sjcCode("NO_PAGE_SETUP_MODULES"): sjcAlways(func(*sjcRequest) {}),
}
