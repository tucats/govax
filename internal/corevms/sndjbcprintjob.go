package corevms

import (
	"maps"
	"strings"

	"github.com/tucats/govax/internal/jobqueue"
)

// $SNDJBC's print job items (docs/planning/PHASE-161 - print queues.md,
// subtask 14A): the options PRINT and SET ENTRY give, as items of
// ENTER_FILE, CREATE_JOB, ADD_FILE, and ALTER_JOB. They come in three
// kinds, each kept in its own list of the request:
//
//   - The job's own options (JOB_COPIES, FORM_NAME, OPERATOR_REQUEST,
//     LOWERCASE, CHARACTERISTIC_NAME), and the page and feed options
//     given for the whole job (FILE_FLAG, FILE_BURST, FILE_TRAILER, each
//     with _ONE and NO_; PAGINATE and NO_PAGINATE): changes to the job,
//     in printSets (and jobSets, which ALTER_JOB makes).
//   - A file's options (FILE_COPIES, FIRST_PAGE, LAST_PAGE, PAGE_HEADER,
//     DOUBLE_SPACE, PASSALL, each but the numbers with its NO_): changes
//     to a file, in fileSets.
//   - The page and feed options as a file's own (FILE_FLAG's /FLAG on the
//     file): in fileSwitches.
//
// Where an option goes is the function's choice, as VMS 7.1 showed it.
// ENTER_FILE's FILE_FLAG, FILE_BURST, FILE_TRAILER, and NO_PAGINATE were
// its job's (JOB_FLAGS %X0010A2DA, the first run's service 21);
// ADD_FILE's FILE_FLAG was its file's alone (FILE_FLAGS 560, JOB_FLAGS
// only RESTART, the second run's services 4 to 9). A job with one file
// has the job's page choices as its file's too, as PRINT gives them
// (unconfirmed for $SNDJBC). A job to a printer or generic queue is a
// print job, its RESTART on unless NO_RESTART (the first run's services
// 21 and 28: RESTART set, though no item asked for it). JOB_COPIES and
// FILE_COPIES of 0 are JBC$_INVPARVAL (service 38); FIRST_PAGE after
// LAST_PAGE is taken (service 39).

// addPrintSet records a change to a print job's own options: made to the
// job ENTER_FILE and CREATE_JOB enter and to the one ALTER_JOB changes.
func (r *sjcRequest) addPrintSet(set func(*jobqueue.Job)) {
	r.jobSets = append(r.jobSets, set)
	r.printSets = append(r.printSets, set)
}

// printJobItem makes a job option item with no value.
func printJobItem(set func(*jobqueue.Job)) func(env *Environment, e itemListEntry, r *sjcRequest) uint32 {
	return func(_ *Environment, _ itemListEntry, r *sjcRequest) uint32 {
		r.addPrintSet(set)

		return 0
	}
}

// printFileItem makes a file option item with no value.
func printFileItem(set func(*jobqueue.File)) func(env *Environment, e itemListEntry, r *sjcRequest) uint32 {
	return func(_ *Environment, _ itemListEntry, r *sjcRequest) uint32 {
		r.fileSets = append(r.fileSets, set)

		return 0
	}
}

// copiesItem reads a copy count, 1 to 255: anything else refuses the
// function with JBC$_INVPARVAL (service 38's FILE_COPIES of 0).
func copiesItem(env *Environment, e itemListEntry, r *sjcRequest) (int, bool) {
	v, st := env.itemNumber(e, 4)
	if st != 0 {
		if r.status == 0 {
			r.status = st
		}

		return 0, false
	}

	n := signed(uint32(v))
	if n < 1 || n > jobqueue.MaxCopies {
		if r.status == 0 {
			r.status = jbcInvParVal
		}

		return 0, false
	}

	return n, true
}

// pageItem makes FIRST_PAGE or LAST_PAGE: a page number for each file,
// a negative one JBC$_INVPARVAL.
func pageItem(first bool) func(env *Environment, e itemListEntry, r *sjcRequest) uint32 {
	return func(env *Environment, e itemListEntry, r *sjcRequest) uint32 {
		v, st := env.itemNumber(e, 4)
		if st != 0 {
			return st
		}

		n := signed(uint32(v))
		if n < 0 && r.status == 0 {
			r.status = jbcInvParVal
		}

		r.fileSets = append(r.fileSets, func(f *jobqueue.File) {
			if first {
				f.FirstPage = n
			} else {
				f.LastPage = n
			}
		})

		return 0
	}
}

// pagesItem makes one of FILE_FLAG, FILE_FLAG_ONE, and NO_FILE_FLAG (and
// BURST's and TRAILER's): the job's choice of the pages, and the file's
// switch.
func pagesItem(name string, p jobqueue.Pages) func(env *Environment, e itemListEntry, r *sjcRequest) uint32 {
	sw := jobqueue.SwitchOn
	if p == jobqueue.PagesNone {
		sw = jobqueue.SwitchOff
	}

	return func(_ *Environment, _ itemListEntry, r *sjcRequest) uint32 {
		r.addPrintSet(func(j *jobqueue.Job) { *printJobPages(j, name) = p })
		r.fileSwitches = append(r.fileSwitches, func(f *jobqueue.File) { *printFileSwitch(f, name) = sw })

		return 0
	}
}

// paginateItem makes PAGINATE or NO_PAGINATE: the job's /[NO]FEED, and
// the file's.
func paginateItem(sw jobqueue.Switch) func(env *Environment, e itemListEntry, r *sjcRequest) uint32 {
	return func(_ *Environment, _ itemListEntry, r *sjcRequest) uint32 {
		r.addPrintSet(func(j *jobqueue.Job) { j.Feed = sw })
		r.fileSwitches = append(r.fileSwitches, func(f *jobqueue.File) { f.Feed = sw })

		return 0
	}
}

// printJobPages is the job's page choice for BURST, FLAG, or TRAILER.
func printJobPages(j *jobqueue.Job, name string) *jobqueue.Pages {
	switch name {
	case "BURST":
		return &j.Burst
	case "FLAG":
		return &j.Flag
	}

	return &j.Trailer
}

// printFileSwitch is the file's switch for BURST, FLAG, or TRAILER.
func printFileSwitch(f *jobqueue.File, name string) *jobqueue.Switch {
	switch name {
	case "BURST":
		return &f.Burst
	case "FLAG":
		return &f.Flag
	}

	return &f.Trailer
}

// restartItem wraps RESTART or NO_RESTART to note that it was given, so
// a print job's default (on) doesn't override it.
func restartItem(read func(env *Environment, e itemListEntry, r *sjcRequest) uint32) func(env *Environment, e itemListEntry, r *sjcRequest) uint32 {
	return func(env *Environment, e itemListEntry, r *sjcRequest) uint32 {
		r.restartGiven = true

		return read(env, e, r)
	}
}

// sjcPrintJobItems are the print job items sjcJobItems takes too.
func sjcPrintJobItems() map[uint16]func(env *Environment, e itemListEntry, r *sjcRequest) uint32 {
	m := map[uint16]func(env *Environment, e itemListEntry, r *sjcRequest) uint32{
		sjcCode("JOB_COPIES"): func(env *Environment, e itemListEntry, r *sjcRequest) uint32 {
			if n, ok := copiesItem(env, e, r); ok {
				r.addPrintSet(func(j *jobqueue.Job) { j.JobCount = n })
			}

			return 0
		},
		sjcCode("FILE_COPIES"): func(env *Environment, e itemListEntry, r *sjcRequest) uint32 {
			if n, ok := copiesItem(env, e, r); ok {
				r.fileSets = append(r.fileSets, func(f *jobqueue.File) { f.Copies = n })
			}

			return 0
		},
		sjcCode("FIRST_PAGE"): pageItem(true),
		sjcCode("LAST_PAGE"):  pageItem(false),
		sjcCode("FORM_NAME"): func(env *Environment, e itemListEntry, r *sjcRequest) uint32 {
			data, st := env.itemBytes(e)
			if st != 0 {
				return st
			}

			form := strings.ToUpper(strings.TrimSpace(string(data)))
			r.addPrintSet(func(j *jobqueue.Job) { j.Form = form })

			return 0
		},
		sjcCode("OPERATOR_REQUEST"): func(env *Environment, e itemListEntry, r *sjcRequest) uint32 {
			data, st := env.itemBytes(e)
			if st != 0 {
				return st
			}

			text := string(data)
			r.addPrintSet(func(j *jobqueue.Job) { j.Operator = text })

			return 0
		},
		sjcCode("NO_OPERATOR_REQUEST"): printJobItem(func(j *jobqueue.Job) { j.Operator = "" }),
		sjcCode("LOWERCASE"):           printJobItem(func(j *jobqueue.Job) { j.Lowercase = true }),
		sjcCode("NO_LOWERCASE"):        printJobItem(func(j *jobqueue.Job) { j.Lowercase = false }),
		sjcCode("PAGE_HEADER"):         printFileItem(func(f *jobqueue.File) { f.Header = true }),
		sjcCode("NO_PAGE_HEADER"):      printFileItem(func(f *jobqueue.File) { f.Header = false }),
		sjcCode("DOUBLE_SPACE"):        printFileItem(func(f *jobqueue.File) { f.Space = true }),
		sjcCode("NO_DOUBLE_SPACE"):     printFileItem(func(f *jobqueue.File) { f.Space = false }),
		sjcCode("PASSALL"):             printFileItem(func(f *jobqueue.File) { f.Passall = true }),
		sjcCode("NO_PASSALL"):          printFileItem(func(f *jobqueue.File) { f.Passall = false }),
		sjcCode("PAGINATE"):            paginateItem(jobqueue.SwitchOn),
		sjcCode("NO_PAGINATE"):         paginateItem(jobqueue.SwitchOff),

		// A file's setup modules need a device control library, which
		// govax doesn't have (Decision 1): FILE_SETUP_MODULES stays
		// JBC$_NOTSUPPORTED; asking for none is nothing to do.
		sjcCode("NO_FILE_SETUP_MODULES"): printFileItem(func(*jobqueue.File) {}),

		// The characteristics a job needs: as a queue function reads them,
		// the names looked up when the function runs.
		sjcCode("CHARACTERISTIC_NAME"):   sjcItems[sjcCode("CHARACTERISTIC_NAME")],
		sjcCode("CHARACTERISTIC_NUMBER"): sjcItems[sjcCode("CHARACTERISTIC_NUMBER")],
		sjcCode("NO_CHARACTERISTICS"):    sjcItems[sjcCode("NO_CHARACTERISTICS")],

		sjcCode("RESTART"):    restartItem(sjcJobItems[sjcCode("RESTART")]),
		sjcCode("NO_RESTART"): restartItem(sjcJobItems[sjcCode("NO_RESTART")]),
	}

	for _, name := range []string{"BURST", "FLAG", "TRAILER"} {
		m[sjcCode("FILE_"+name)] = pagesItem(name, jobqueue.PagesAll)
		m[sjcCode("FILE_"+name+"_ONE")] = pagesItem(name, jobqueue.PagesOne)
		m[sjcCode("NO_FILE_"+name)] = pagesItem(name, jobqueue.PagesNone)
	}

	return m
}

func init() {
	maps.Copy(sjcJobItems, sjcPrintJobItems())
}

// jobCharacteristics turns the request's characteristic items into a
// change to the job (JBC$_NOSUCHCHAR for a name not defined).
func (env *Environment) jobCharacteristics(r *sjcRequest) uint32 {
	if !r.chars {
		return 0
	}

	numbers, err := env.CharacteristicNumbers(r.charNames)
	if err != nil {
		return sjcStatus(err)
	}

	numbers = append(numbers, r.charNumbers...)
	r.addPrintSet(func(j *jobqueue.Job) { j.Characteristics = numbers })
	r.chars = false

	return 0
}

// fileChange is the request's file options as one change, nil for none;
// with switches, the page and feed options as the file's own too.
func (r *sjcRequest) fileChange(switches bool) func(*jobqueue.File) {
	sets := r.fileSets
	if switches {
		sets = append(sets[:len(sets):len(sets)], r.fileSwitches...)
	}

	if len(sets) == 0 {
		return nil
	}

	return func(f *jobqueue.File) {
		for _, s := range sets {
			s(f)
		}
	}
}

// jobChange is the request's job options as one change to a job being
// entered or altered: its own options, then, to every file, the file
// options (every), and to a job of one file the page choices.
func (r *sjcRequest) jobChange(sets []func(*jobqueue.Job), every bool) func(*jobqueue.Job) {
	file := r.fileChange(false)
	if !every {
		file = nil
	}

	switches := r.fileSwitches

	if len(sets) == 0 && file == nil && len(switches) == 0 {
		return nil
	}

	return func(j *jobqueue.Job) {
		for _, s := range sets {
			s(j)
		}

		for i := range j.Files {
			if file != nil {
				file(&j.Files[i])
			}
		}

		if len(j.Files) == 1 {
			for _, s := range switches {
				s(&j.Files[0])
			}
		}
	}
}

// queuePrints reports whether the queue named prints: a printer or
// generic queue. With no queue database there is none to look at (and
// SubmitJob refuses the job): reading one at "" would lock ".lock" in the
// working directory.
func (env *Environment) queuePrints(name string) bool {
	path := env.System.queues.path
	if path == "" {
		return false
	}

	d, err := jobqueue.Read(path)
	if err != nil {
		return false
	}

	q := d.Queue(queueName(name))

	return q != nil && q.Kind.Printing()
}

// printRequest makes r a print job's request, for a queue that prints:
// RESTART on unless given, and DELETE_FILE each file's /DELETE.
func (r *sjcRequest) printRequest() {
	if !r.restartGiven {
		r.job.Restart = true
	}

	if r.job.Delete {
		r.job.Delete = false
		r.fileSets = append(r.fileSets, func(f *jobqueue.File) { f.Delete = true })
	}
}
