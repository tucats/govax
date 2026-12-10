package dclcmd

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// PRINT (docs/planning/PHASE-161 - print queues.md, subtask 9): a print
// job of the files named, entered in /QUEUE's queue (or /DEVICE's, the
// same qualifier), SYS$PRINT by default, as VMS 7.1 entered one
// (testdata/prt161's JOBS section):
//
//	$ PRINT/QUEUE=PRT161_A PRT161S.TXT
//	Job PRT161S (queue PRT161_A, entry 27) pending
//	     pending status caused by queue stopped state
//
// The files' default type is .LIS, a later file's missing type the one
// before it's; a wildcard, "+", or "," make one job, named for its first
// file. A file that isn't there is PRINT's OPENIN and is passed over; with
// none left, CREJOB under the last one's reason. $STATUS is %X10000001,
// OPENIN's %X10BF109A when a file was passed over, and the local symbol
// $ENTRY is the job's number.
//
// The file qualifiers (/COPIES, /HEADER, /PAGES, /SPACE, /PASSALL,
// /DELETE, /SETUP, /[NO]FEED, /[NO]BURST, /[NO]FLAG, /[NO]TRAILER) are
// positional: after a file they are that file's, before the files every
// file's. /BURST, /FLAG, /TRAILER, and /FEED before the files are the
// job's, and its one file's too when it has one (A.4's J17, J18, J21,
// J22). SET ENTRY takes the same options, for every file of the job.
//
// govax has no device control library (Decision 1): /SETUP naming a
// module is JBC$_NOTSUPPORTED, where VMS 7.1 took it.

// PRINT's facility (191) and its statuses, as VMS 7.1's $STATUS showed
// them: INVQUAVAL %X10BF132C, OPENIN %X10BF109A (an error: the job was
// entered without the file), CREJOB %X10BF800C.
const printFacility = 191 << 16

var (
	printInvQuaVal = printFacility | vmsdef.LibrarySymbols["SHR$_INVQUAVAL"] | 4
	printOpenIn    = printFacility | vmsdef.LibrarySymbols["SHR$_OPENIN"] | 2
	printCreJob    = uint32(printFacility | 0x800C)
)

// PrintFileQualifiers are PRINT's positional qualifiers, the file
// options; PrintJobQualifiers its options for the whole job. The console
// reads each into a QueueQualifier, as SET ENTRY's.
var (
	PrintFileQualifiers = []string{
		"BURST", "COPIES", "DELETE", "FEED", "FLAG", "HEADER", "PAGES", "PASSALL", "SETUP", "SPACE", "TRAILER",
	}
	PrintJobQualifiers = []string{"CHARACTERISTICS", "FORM", "JOB_COUNT", "LOWERCASE", "OPERATOR", "RESTART", "RETAIN"}
)

// PrintOptions are PRINT's parameters and qualifiers as the command line
// gave them: Files with each file's own positional qualifiers (FileQuals,
// in step with Files), and Options the qualifiers given for the whole
// command, the positional ones before the files among them.
type PrintOptions struct {
	Files     []string
	FileQuals [][]QueueQualifier
	Options   []QueueQualifier

	Queue      string
	After      string
	User       string
	Name       string
	Note       string
	NoteGiven  bool
	Parameters []string
	Hold       bool
	Notify     bool
	NoIdent    bool

	Priority      int
	PriorityGiven bool

	// Selection is the file selection qualifiers: which of the files
	// named the job prints.
	Selection SelectionQualifiers
}

// Print is PRINT.
func (c *Context) Print(o PrintOptions, defineEntry func(string)) error {
	if c.RTL == nil {
		return noQueues()
	}

	selection, err := c.FileSelection(o.Selection)
	if err != nil {
		return err
	}

	r := corevms.JobRequest{
		Queue: o.Queue, Name: strings.ToUpper(o.Name), User: o.User, Hold: o.Hold,
		Notify: o.Notify, Note: o.Note, Priority: -1, Restart: true, Print: true,
		Selection: selection,
	}

	if r.Queue == "" {
		r.Queue = "SYS$PRINT"
	}

	if o.PriorityGiven {
		if o.Priority < 0 || o.Priority > jobqueue.MaxJobPrio {
			return printInvalid(strconv.Itoa(o.Priority), "PRIORITY")
		}

		r.Priority = o.Priority
	}

	if o.After != "" {
		if r.After, err = c.jobTime(o.After, "AFTER"); err != nil {
			return err
		}
	}

	if len(o.Parameters) > 0 {
		if r.Parameters, err = jobParameters(o.Parameters); err != nil {
			return err
		}
	}

	// Each file's own options, and the options before the files.
	for i, spec := range o.Files {
		for _, f := range splitFiles([]string{spec}) {
			var quals []QueueQualifier
			if i < len(o.FileQuals) {
				quals = o.FileQuals[i]
			}

			set, err := printFileSet(quals, printInvalid)
			if err != nil {
				return err
			}

			r.Files = append(r.Files, f)
			r.FileSets = append(r.FileSets, set)
		}
	}

	options, err := printOptions(o.Options, printInvalid)
	if err != nil {
		return err
	}

	lookups, err := c.printLookups(o.Options)
	if err != nil {
		return err
	}

	r.Set = chainJob(options.job, lookups)

	for i, set := range r.FileSets {
		r.FileSets[i] = chainFile(options.file, set)
	}

	s, err := c.RTL.SubmitJob(r)

	// The files that weren't there, each PRINT's OPENIN.
	for _, e := range s.Skipped {
		c.Printf("%%%s\n", printOpenInText(e))
	}

	switch {
	case errors.Is(err, corevms.ErrNoFileFound):
		return printMessage(printCreJob, "PRINT-F-CREJOB, error creating job", skippedStatus(s.Skipped))
	case errors.Is(err, corevms.ErrNoFileSelected):
		return printMessage(printCreJob, "PRINT-F-CREJOB, error creating job", vmsdef.Symbols["LIB$_FILFAIMAT"])
	case err != nil:
		return printFailure(err)
	}

	if s.PriorityLowered {
		c.Printf("%%%s\n", vmsdef.FormatMessage(vmsdef.Symbols["JBC$_PRIOSMALL"]))
	}

	if !o.NoIdent {
		for _, line := range s.Message() {
			c.Printf("%s\n", line)
		}
	}

	if defineEntry != nil {
		defineEntry(strconv.Itoa(s.Job.Entry))
	}

	if len(s.Skipped) > 0 {
		c.setStatus(printOpenIn | stsInhibitMsg)
	} else {
		c.setStatus(ssNormal | stsInhibitMsg)
	}

	return nil
}

// printMessage is one of PRINT's own messages, with the conditions under
// it.
func printMessage(status uint32, text string, causes ...uint32) error {
	for _, c := range causes {
		text += "\n" + ConditionLine(c)
	}

	return vmserrors.ConditionError{Status: status | stsInhibitMsg, Text: text}
}

// printInvalid is PRINT's refusal of a qualifier's value:
//
//	%PRINT-F-INVQUAVAL, value '(5,2)' invalid for /PAGES qualifier
func printInvalid(value, qualifier string) error {
	return printMessage(printInvQuaVal, "PRINT-F-INVQUAVAL, value '"+value+"' invalid for /"+qualifier+" qualifier")
}

// printOpenInText is a passed-over file's message, with RMS's reason
// under it:
//
//	PRINT-E-OPENIN, error opening DUA1:[PRT161SCR]NOSUCH161.TXT; as input
//	-RMS-E-FNF, file not found
func printOpenInText(err error) string {
	var file *rms.DCLFileError
	if !errors.As(err, &file) {
		return "PRINT-E-OPENIN, error opening file as input"
	}

	text := "PRINT-E-OPENIN, error opening " + file.Name + " as input\n" + ConditionLine(file.Status)
	if file.STV != 0 && secondaryShown[file.Status] {
		text += "\n" + ConditionLine(file.STV)
	}

	return text
}

// skippedStatus is the last passed-over file's RMS status: CREJOB's
// reason when no file was there.
func skippedStatus(skipped []error) uint32 {
	var file *rms.DCLFileError

	if len(skipped) > 0 && errors.As(skipped[len(skipped)-1], &file) {
		return file.Status
	}

	return vmsdef.Symbols["RMS$_FNF"]
}

// printFailure is PRINT's message for a refusal: INVQUAVAL for /USER's
// account, OPENIN for a file it may not read, CREJOB with the queue
// manager's reason.
func printFailure(err error) error {
	var user *corevms.JobUserError
	if errors.As(err, &user) {
		if user.Status != 0 {
			return printMessage(printInvQuaVal, "PRINT-F-INVQUAVAL, value '"+strings.ToUpper(user.User)+
				"' invalid for /USER qualifier", user.Status)
		}

		return printInvalid(strings.ToUpper(user.User), "USER")
	}

	var file *rms.DCLFileError
	if errors.As(err, &file) {
		return printMessage(printOpenIn&^7|4, printOpenInText(err))
	}

	if st := corevms.QueueErrorStatus(err); st != 0 {
		return printMessage(printCreJob, "PRINT-F-CREJOB, error creating job", st)
	}

	return err
}

// printSets are the print options read from qualifiers: a change to the
// job and one to each of its files. The job's change makes /BURST, /FLAG,
// /TRAILER, and /FEED given for a one-file job its file's too.
type printSets struct {
	job  func(*jobqueue.Job)
	file func(*jobqueue.File)
}

// invalidValue is a command's refusal of a qualifier's value, PRINT's or
// SET ENTRY's.
type invalidValue func(value, qualifier string) error

// printOptions reads the options given for the whole job: the job's own,
// and the file options for every file.
func printOptions(quals []QueueQualifier, invalid invalidValue) (printSets, error) {
	var (
		jobs    []func(*jobqueue.Job)
		oneFile []func(*jobqueue.File)
	)

	var fileQuals []QueueQualifier

	for _, q := range quals {
		switch q.Name {
		case "BURST", "FLAG", "TRAILER":
			pages, sw, err := pageChoice(q)
			if err != nil {
				return printSets{}, err
			}

			name := q.Name

			jobs = append(jobs, func(j *jobqueue.Job) { *jobPages(j, name) = pages })
			oneFile = append(oneFile, func(f *jobqueue.File) { *fileSwitch(f, name) = sw })
		case "FEED":
			sw := switchOf(q)

			jobs = append(jobs, func(j *jobqueue.Job) { j.Feed = sw })
			oneFile = append(oneFile, func(f *jobqueue.File) { f.Feed = sw })
		case "CHARACTERISTICS", "FORM", "JOB_COUNT", "LOWERCASE", "OPERATOR", "RESTART", "RETAIN":
			set, err := printJobOption(q, invalid)
			if err != nil {
				return printSets{}, err
			}

			if set != nil {
				jobs = append(jobs, set)
			}
		default:
			fileQuals = append(fileQuals, q)
		}
	}

	file, err := printFileSet(fileQuals, invalid)
	if err != nil {
		return printSets{}, err
	}

	sets := printSets{file: file}

	if len(jobs) > 0 {
		sets.job = func(j *jobqueue.Job) {
			for _, s := range jobs {
				s(j)
			}

			// One file: the job's choices are its file's too.
			if len(j.Files) == 1 {
				for _, s := range oneFile {
					s(&j.Files[0])
				}
			}
		}
	}

	return sets, nil
}

// printJobOption reads one of the job's own options.
func printJobOption(q QueueQualifier, invalid invalidValue) (func(*jobqueue.Job), error) {
	value := strings.TrimSpace(q.Value)

	switch q.Name {
	case "FORM":
		form := strings.ToUpper(value)

		return func(j *jobqueue.Job) { j.Form = form }, nil
	case "JOB_COUNT":
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > jobqueue.MaxCopies {
			return nil, invalid(value, q.Name)
		}

		return func(j *jobqueue.Job) { j.JobCount = n }, nil
	case "LOWERCASE":
		on := !q.Negated

		return func(j *jobqueue.Job) { j.Lowercase = on }, nil
	case "OPERATOR":
		text := q.Value
		if q.Negated {
			text = ""
		}

		return func(j *jobqueue.Job) { j.Operator = text }, nil
	case "RESTART":
		on := !q.Negated

		return func(j *jobqueue.Job) { j.Restart = on }, nil
	}

	// CHARACTERISTICS and RETAIN need the context's lookups: the caller's.
	return nil, nil
}

// printFileSet reads a file's options into a change to the file.
func printFileSet(quals []QueueQualifier, invalid invalidValue) (func(*jobqueue.File), error) {
	var sets []func(*jobqueue.File)

	for _, q := range quals {
		set, err := printFileOption(q, invalid)
		if err != nil {
			return nil, err
		}

		sets = append(sets, set)
	}

	if len(sets) == 0 {
		return nil, nil
	}

	return func(f *jobqueue.File) {
		for _, s := range sets {
			s(f)
		}
	}, nil
}

// printFileOption reads one file option.
func printFileOption(q QueueQualifier, invalid invalidValue) (func(*jobqueue.File), error) {
	value := strings.TrimSpace(q.Value)
	on := !q.Negated

	switch q.Name {
	case "COPIES":
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > jobqueue.MaxCopies {
			return nil, invalid(value, q.Name)
		}

		return func(f *jobqueue.File) { f.Copies = n }, nil
	case "PAGES":
		first, last, err := pageRange(q, invalid)
		if err != nil {
			return nil, err
		}

		return func(f *jobqueue.File) { f.FirstPage, f.LastPage = first, last }, nil
	case "HEADER":
		return func(f *jobqueue.File) { f.Header = on }, nil
	case "SPACE":
		return func(f *jobqueue.File) { f.Space = on }, nil
	case "PASSALL":
		return func(f *jobqueue.File) { f.Passall = on }, nil
	case "DELETE":
		return func(f *jobqueue.File) { f.Delete = on }, nil
	case "SETUP":
		if on && (value != "" || len(q.List) > 0) {
			return nil, notSupported()
		}

		return func(*jobqueue.File) {}, nil
	case "FEED":
		sw := switchOf(q)

		return func(f *jobqueue.File) { f.Feed = sw }, nil
	case "BURST", "FLAG", "TRAILER":
		_, sw, err := pageChoice(q)
		if err != nil {
			return nil, err
		}

		name := q.Name

		return func(f *jobqueue.File) { *fileSwitch(f, name) = sw }, nil
	}

	return func(*jobqueue.File) {}, nil
}

// pageRange reads /PAGES=last, /PAGES=(first,last), or /PAGES=(first,""):
// the first page 0 for "from the start", the last 0 for "to the end". A
// first page after the last, or a page that isn't a number from 1 to
// 65535, is INVQUAVAL, the value written as typed ("(5,2)", A.4's J33).
func pageRange(q QueueQualifier, invalid invalidValue) (first, last int, err error) {
	items := q.List
	if len(items) == 0 {
		items = []string{q.Value}
	}

	typed := q.Value
	if len(q.List) > 1 {
		typed = "(" + strings.Join(q.List, ",") + ")"
	}

	page := func(s string) (int, bool) {
		s = strings.Trim(strings.TrimSpace(s), `"`)
		if s == "" {
			return 0, true
		}

		n, err := strconv.Atoi(s)

		return n, err == nil && n >= 1 && n <= 65535
	}

	switch len(items) {
	case 1:
		n, ok := page(items[0])
		if !ok || n == 0 {
			return 0, 0, invalid(typed, q.Name)
		}

		return 0, n, nil
	case 2:
		a, okA := page(items[0])
		b, okB := page(items[1])

		if !okA || !okB || a == 0 || (b != 0 && a > b) {
			return 0, 0, invalid(typed, q.Name)
		}

		return a, b, nil
	}

	return 0, 0, invalid(typed, q.Name)
}

// pageChoice reads /[NO]BURST, /[NO]FLAG, or /[NO]TRAILER[=ALL|ONE]: the
// job's choice and the file's switch.
func pageChoice(q QueueQualifier) (jobqueue.Pages, jobqueue.Switch, error) {
	if q.Negated {
		return jobqueue.PagesNone, jobqueue.SwitchOff, nil
	}

	switch v := strings.ToUpper(strings.TrimSpace(q.Value)); {
	case v == "" || keywordAbbrev(v, "ALL"):
		return jobqueue.PagesAll, jobqueue.SwitchOn, nil
	case keywordAbbrev(v, "ONE"):
		return jobqueue.PagesOne, jobqueue.SwitchOn, nil
	default:
		return 0, 0, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, v)
	}
}

// switchOf is a negatable qualifier as a switch: on, or off negated.
func switchOf(q QueueQualifier) jobqueue.Switch {
	if q.Negated {
		return jobqueue.SwitchOff
	}

	return jobqueue.SwitchOn
}

// jobPages is the job's page choice the qualifier name sets.
func jobPages(j *jobqueue.Job, name string) *jobqueue.Pages {
	switch name {
	case "BURST":
		return &j.Burst
	case "FLAG":
		return &j.Flag
	}

	return &j.Trailer
}

// fileSwitch is the file's switch the qualifier name sets.
func fileSwitch(f *jobqueue.File, name string) *jobqueue.Switch {
	switch name {
	case "BURST":
		return &f.Burst
	case "FLAG":
		return &f.Flag
	}

	return &f.Trailer
}

// printLookups reads the job options whose values the context reads:
// /CHARACTERISTICS (names looked up now, JBC$_NOSUCHCHAR for one not
// defined) and /RETAIN (a time read as /AFTER's is).
func (c *Context) printLookups(quals []QueueQualifier) (func(*jobqueue.Job), error) {
	var sets []func(*jobqueue.Job)

	for _, q := range quals {
		switch q.Name {
		case "CHARACTERISTICS":
			numbers, err := c.jobCharacteristics(q)
			if err != nil {
				return nil, err
			}

			sets = append(sets, func(j *jobqueue.Job) { j.Characteristics = numbers })
		case "RETAIN":
			retain, until := jobqueue.RetainNever, time.Time{}

			if !q.Negated {
				var err error
				if retain, until, err = c.jobRetain(q.Value); err != nil {
					return nil, err
				}
			}

			sets = append(sets, func(j *jobqueue.Job) { j.Retain, j.RetainUntil = retain, until })
		}
	}

	if len(sets) == 0 {
		return nil, nil
	}

	return func(j *jobqueue.Job) {
		for _, s := range sets {
			s(j)
		}
	}, nil
}

// jobCharacteristics reads a job's /CHARACTERISTICS=(c,...) as numbers,
// in increasing order; /NOCHARACTERISTICS is none.
func (c *Context) jobCharacteristics(q QueueQualifier) ([]int, error) {
	if q.Negated {
		return nil, nil
	}

	values := q.List
	if len(values) == 0 && q.Value != "" {
		values = []string{q.Value}
	}

	for _, v := range values {
		if n, err := strconv.Atoi(v); err == nil && (n < 0 || n > jobqueue.MaxCharacteristic) {
			return nil, invalidQueueValue(v, q.Name)
		}
	}

	numbers, err := c.RTL.CharacteristicNumbers(values)
	if err != nil {
		return nil, queueFailure(err)
	}

	slices.Sort(numbers)

	return slices.Compact(numbers), nil
}

// chainJob is a then b, either nil.
func chainJob(a, b func(*jobqueue.Job)) func(*jobqueue.Job) {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	}

	return func(j *jobqueue.Job) {
		a(j)
		b(j)
	}
}

// chainFile is a then b, either nil.
func chainFile(a, b func(*jobqueue.File)) func(*jobqueue.File) {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	}

	return func(f *jobqueue.File) {
		a(f)
		b(f)
	}
}

// printJobOptions are a print job's options as SHOW ENTRY/FULL lists
// them after its submission time, in VMS 7.1's order (A.4's J17 to J29,
// J80 to J89): /BURST, /CHAR, /FLAG, /[NO]FEED, /FORM (its stock after it
// when another name), /JOB_COUNT, /LOWER, /NOTE, /NOTIFY, /OPERATOR,
// /PARAM, /PRIORITY, /NORESTART, /RETAIN, /TRAILER.
func printJobOptions(j *jobqueue.Job, stock string) []string {
	var items []string

	add := func(format string, args ...any) { items = append(items, fmt.Sprintf(format, args...)) }
	pages := func(name string, p jobqueue.Pages) {
		switch p {
		case jobqueue.PagesAll:
			add("/%s", name)
		case jobqueue.PagesOne:
			add("/%s=ONE", name)
		case jobqueue.PagesNone:
			add("/NO%s", name)
		}
	}

	pages("BURST", j.Burst)

	if len(j.Characteristics) > 0 {
		numbers := make([]string, len(j.Characteristics))
		for i, n := range j.Characteristics {
			numbers[i] = strconv.Itoa(n)
		}

		add("/CHAR=(%s)", strings.Join(numbers, ","))
	}

	pages("FLAG", j.Flag)

	switch j.Feed {
	case jobqueue.SwitchOn:
		add("/FEED")
	case jobqueue.SwitchOff:
		add("/NOFEED")
	}

	if j.Form != "" {
		add("/FORM=%s", formWithStock(j.Form, stock))
	}

	if j.JobCount > 1 {
		add("/JOB_COUNT=%d", j.JobCount)
	}

	if j.Lowercase {
		add("/LOWER")
	}

	if j.Note != "" {
		add("/NOTE=%q", j.Note)
	}

	if j.Notify {
		add("/NOTIFY")
	}

	if j.Operator != "" {
		add("/OPERATOR=%q", j.Operator)
	}

	if len(j.Parameters) > 0 {
		quoted := make([]string, len(j.Parameters))
		for i, p := range j.Parameters {
			quoted[i] = `"` + p + `"`
		}

		add("/PARAM=(%s)", strings.Join(quoted, ","))
	}

	add("/PRIORITY=%d", j.Priority)

	if r := j.Requeue; r != nil {
		to := r.Queue
		if to == "" {
			to = j.Queue
		}

		add("/REQUEUE=%s", to)
	}

	if !j.Restart {
		add("/NORESTART")
	}

	switch j.Retain {
	case jobqueue.RetainAlways:
		add("/RETAIN=ALWAYS")
	case jobqueue.RetainError:
		add("/RETAIN=ERROR")
	case jobqueue.RetainUntil:
		add("/RETAIN=UNTIL=%q", corevms.QueueTime(j.RetainUntil, true))
	}

	pages("TRAILER", j.Trailer)

	return items
}

// printFileOptions are a print job's file's options as SHOW ENTRY/FULL
// lists them after its name, in VMS 7.1's order (A.4's J20, J21, J80):
// /BURST, /COPIES, /DELETE, /[NO]FEED, /FLAG, /HEADER, /PAGES, /PASSALL,
// /SPACE, /TRAILER. A /PAGES to the end is shown as VMS 7.1 showed it,
// without its closing parenthesis ("/PAGES=(3,""", J32).
func printFileOptions(f *jobqueue.File) []string {
	var items []string

	add := func(format string, args ...any) { items = append(items, fmt.Sprintf(format, args...)) }
	sw := func(name string, s jobqueue.Switch) {
		switch s {
		case jobqueue.SwitchOn:
			add("/%s", name)
		case jobqueue.SwitchOff:
			add("/NO%s", name)
		}
	}

	sw("BURST", f.Burst)

	if f.Copies > 1 {
		add("/COPIES=%d", f.Copies)
	}

	if f.Delete {
		add("/DELETE")
	}

	sw("FEED", f.Feed)
	sw("FLAG", f.Flag)

	if f.Header {
		add("/HEADER")
	}

	switch {
	case f.FirstPage == 0 && f.LastPage > 0:
		add("/PAGES=%d", f.LastPage)
	case f.FirstPage > 0 && f.LastPage == 0:
		add(`/PAGES=(%d,""`, f.FirstPage)
	case f.FirstPage > 0:
		add("/PAGES=(%d,%d)", f.FirstPage, f.LastPage)
	}

	if f.Passall {
		add("/PASSALL")
	}

	if f.Space {
		add("/SPACE")
	}

	sw("TRAILER", f.Trailer)

	return items
}
