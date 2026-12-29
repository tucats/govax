package dclcmd

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmserrors"
)

// SHOW QUEUE and SHOW QUEUE/MANAGER (docs/planning/PHASE-98 - batch
// queues.md, subtask 6), laid out as VMS 7.1 laid them out
// (testdata/bat98's BAT98.LOG):
//
//	Batch queue BAT98_A, stopped
//	  <GOVAX PROBE A>
//	  /BASE_PRIORITY=3 /CPUDEFAULT=00:05:00 /CPUMAXIMUM=00:10:00 /JOB_LIMIT=3 /OWNER=[SYSTEM] /PROTECTION=(S:M,O:D,G:R,W:S)
//	  /RETAIN=ERROR /WSDEFAULT=200 /WSEXTENT=800 /WSQUOTA=400
//
// A queue that has been started names its node ("idle, on GOVAX::"), its
// description follows in angle brackets, and /FULL adds its attributes in
// order of name and its ACL, or, to a process that may not see its
// security (corevms's QueueSecurityVisible), the attributes without
// /OWNER and /PROTECTION and "Access to security information denied.".
// Queues are separated by a blank line, and each queue's jobs follow it
// (jobs.go's showQueueJobs); /BRIEF leaves out the description.

// showQueueWidth is the width at which the queue displays wrap their
// lines: the terminal's, when SYS$OUTPUT is one, and otherwise 132
// columns. VMS 7.1 wrapped SHOW QUEUE/FULL's attributes within 132
// columns at a terminal set to 132 (testdata/prt161) and within 80 at
// one of 80 (testdata/prt211). The width for a file or a log is
// unconfirmed.
func (c *Context) showQueueWidth() int {
	const widest = 132

	if c.RTL == nil || c.queueToFile {
		return widest
	}

	if s, st := c.RTL.TerminalSettings("SYS$OUTPUT"); st == 0 && s.Width > 0 {
		return int(s.Width)
	}

	return widest
}

// writeHeading writes a queue's first line. One wider than the display
// is broken at its last blank that the width holds, and the blank begins
// the second line: at 80 columns, "mounted form P211L132" ended VMS
// 7.1's line and " (stock=DEFAULT)" was the next (testdata/prt211).
func (c *Context) writeHeading(head string) {
	if width := c.showQueueWidth(); len(head) > width {
		if at := strings.LastIndexByte(head[:width+1], ' '); at > 0 {
			c.Printf("%s\n", head[:at])

			head = head[at:]
		}
	}

	c.Printf("%s\n", head)
}

// ShowQueueOptions are SHOW QUEUE's qualifiers.
type ShowQueueOptions struct {
	Full    bool
	All     bool
	Brief   bool
	Summary bool

	// Batch, Device, and Generic choose the queues of their kinds
	// (/BATCH, /DEVICE[=keyword], /GENERIC); with none of them, every
	// queue is shown. Device is /DEVICE's keyword, PRINTER, SERVER, or
	// TERMINAL; govax has only printer queues among them.
	Batch   bool
	Device  string
	Generic bool

	// ByStatus is /BY_JOB_STATUS's statuses, nil for every job.
	ByStatus map[jobqueue.JobStatus]bool

	// Output is /OUTPUT's file, which the display is written to in
	// place of SYS$OUTPUT; empty is SYS$OUTPUT. NoOutput is /NOOUTPUT:
	// nothing is displayed.
	Output   string
	NoOutput bool
}

// ShowQueue is SHOW QUEUE [name]: the queues whose names match name
// (every queue when it is empty). $STATUS is SS$_NORMAL with the inhibit
// bit, %X10000001, as VMS 7.1 left it.
func (c *Context) ShowQueue(name string, opts ShowQueueOptions) error {
	if c.RTL == nil {
		return noQueues()
	}

	if opts.Output != "" || opts.NoOutput {
		return c.showQueueListing(name, opts)
	}

	kinds, err := shownKinds(opts)
	if err != nil {
		return err
	}

	views, err := c.RTL.QueueViews(name)
	if err != nil {
		return queueFailure(err)
	}

	shown := 0

	for _, v := range views {
		if kinds != nil && !kinds[v.Queue.Kind] {
			continue
		}

		if shown > 0 {
			c.Printf("\n")
		}

		shown++

		c.showOneQueue(v, opts)
	}

	c.setStatus(ssNormal | stsInhibitMsg)

	return nil
}

// showQueueListing is SHOW QUEUE/OUTPUT=file and /NOOUTPUT: the display
// is made as it is for SYS$OUTPUT, but into memory, and then written to
// the file as a listing, a line a record, or thrown away. The file's
// defaults are SHOW.LIS, as every SHOW command's. A file's lines wrap at
// 132 columns, whatever the terminal's width (unconfirmed).
func (c *Context) showQueueListing(name string, opts ShowQueueOptions) error {
	file := opts.Output
	opts.Output, opts.NoOutput = "", false

	var display bytes.Buffer

	// The display's routines write to c.Out, so it is pointed at the
	// buffer while they run and put back afterwards.
	terminal := c.Out
	c.Out = &display
	c.queueToFile = true

	err := c.ShowQueue(name, opts)

	c.Out = terminal
	c.queueToFile = false

	if err != nil || file == "" {
		return err
	}

	var lines []string
	if text := strings.TrimSuffix(display.String(), "\n"); text != "" {
		lines = strings.Split(text, "\n")
	}

	// ShowQueue left its $STATUS; a file that can't be written is the
	// command's failure instead.
	return c.writeShowListing(file, lines)
}

// shownKinds is the kinds of queue /BATCH, /DEVICE, and /GENERIC
// choose, nil for every kind. /DEVICE=SERVER and /DEVICE=TERMINAL choose
// none, govax having no server or terminal queues; another keyword is
// DCL's IVKEYW (unconfirmed). When the queues named include none of the
// kinds chosen, nothing is shown (unconfirmed).
func shownKinds(opts ShowQueueOptions) (map[jobqueue.QueueKind]bool, error) {
	if !opts.Batch && opts.Device == "" && !opts.Generic {
		return nil, nil
	}

	kinds := map[jobqueue.QueueKind]bool{}

	if opts.Batch {
		kinds[jobqueue.KindBatch] = true
	}

	if opts.Generic {
		kinds[jobqueue.KindGeneric] = true
	}

	if device := strings.ToUpper(strings.TrimSpace(opts.Device)); device != "" {
		switch {
		case keywordAbbrev(device, "PRINTER"):
			kinds[jobqueue.KindPrinter] = true
		case keywordAbbrev(device, "SERVER"), keywordAbbrev(device, "TERMINAL"):
		default:
			return nil, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, device)
		}
	}

	return kinds, nil
}

// showOneQueue shows one queue.
func (c *Context) showOneQueue(v corevms.QueueView, opts ShowQueueOptions) {
	q := &v.Queue

	c.writeHeading(queueHeading(v))

	if q.Description != "" && !opts.Brief {
		c.Printf("  <%s>\n", q.Description)
	}

	if opts.Full {
		c.showQueueAttributes(v)
	}

	if opts.Summary {
		if v.JobsCount == 0 {
			c.Printf("\n    Job summary:  queue is empty\n")
		}

		return
	}

	c.showQueueJobs(v.Jobs, opts)
}

// queueHeading is a queue's first line, as VMS 7.1 showed each kind
// (testdata/prt161's Q01, Q04, Q10, Q22, M05, G01):
//
//	Batch queue BAT98_A, idle, on GOVAX::
//	Printer queue PRT161_A, idle, on GOVAX::LPA0:, mounted form DEFAULT
//	Printer queue PRT161_D, stopped, mounted form DEFAULT
//	Generic printer queue PRT161_G
//
// A printer queue never started names its device without a node ("on
// LPA0:"); once a start was tried it names the node, with or without a
// device ("on GOVAX::"). The mounted form shows its stock when that is
// another name. A started generic queue shows no state, a stopped one
// ", stopped" (unconfirmed for a paused one).
func queueHeading(v corevms.QueueView) string {
	q := &v.Queue

	switch q.Kind {
	case jobqueue.KindGeneric:
		head := "Generic printer queue " + q.Name
		if q.State != jobqueue.QueueStarted {
			head += ", " + v.State
		}

		return head
	case jobqueue.KindPrinter:
		head := "Printer queue " + q.Name + ", " + v.State

		switch {
		case q.Node != "":
			head += ", on " + q.Node + "::" + q.Device
		case q.Device != "":
			head += ", on " + q.Device
		}

		return head + ", mounted form " + formWithStock(q.Form, v.FormStock)
	}

	head := "Batch queue " + q.Name + ", " + v.State
	if q.Node != "" {
		head += ", on " + q.Node + "::"
	}

	return head
}

// formWithStock is a form's name as SHOW QUEUE shows it in a queue: with
// its stock after it when that is another name.
func formWithStock(name, stock string) string {
	if stock == "" || stock == name {
		return name
	}

	return name + " (stock=" + stock + ")"
}

// showQueueAttributes is /FULL's lines: the attributes (queueAttributes),
// wrapped at the display's width (showQueueWidth), then the ACL's entries, each on a line of
// its own indented nine; or for a process that may not see the queue's
// security, the attributes without /OWNER and /PROTECTION and a line
// saying so.
//
// The wrapping is VMS 7.1's (testdata/prt161's M05 and M37): an
// attribute is written whole when it fits, a blank after it; one with a
// list in parentheses may break after a comma in its list, as
// "/SEPARATE=(BURST," and "FLAG,TRAILER)" did. A line is ended when the
// next piece would take it past the display's width, and the next line
// is indented two.
func (c *Context) showQueueAttributes(v corevms.QueueView) {
	q := &v.Queue
	names := rightsNames{c}

	if items := queueAttributes(v, names); len(items) > 0 {
		width := c.showQueueWidth()
		line := "  "

		for i, item := range items {
			if i > 0 {
				line += " "
			}

			for _, piece := range attributePieces(item) {
				if len(line)+len(piece) > width && strings.TrimSpace(line) != "" {
					c.Printf("%s\n", withinWidth(line, width))
					line = "  "
				}

				line += piece
			}
		}

		c.Printf("%s\n", line)
	}

	if !v.Security {
		c.Printf("  Access to security information denied.\n")

		return
	}

	for _, a := range q.Profile().ACL {
		c.Printf("         %s\n", security.FormatACE(a.Data, names, security.QueueAccessNames))
	}
}

// ShowQueueManager is SHOW QUEUE/MANAGER[/FULL]:
//
//	Queue manager SYS$QUEUE_MANAGER, running, on GOVAX::
//
// /FULL adds the master file (govax's is the host file, Decision 3) and
// the database's location, START/QUEUE/MANAGER's directory (VMS 7.1's
// default, SYS$COMMON:[SYSEXE], when none was given). A manager that
// isn't running is "stopped" (unconfirmed: the probe's VAX ran its
// manager throughout). $STATUS is %X10000001.
func (c *Context) ShowQueueManager(full bool) error {
	if c.RTL == nil {
		return noQueues()
	}

	info, err := c.RTL.QueueManagerStatus()
	if err != nil {
		return err
	}

	state := "stopped"
	if info.Running {
		state = "running"
	}

	if full {
		file := info.File
		if file == "" {
			file = "(none)"
		}

		c.Printf("Master file:  %s\n\n", file)
	}

	c.Printf("Queue manager SYS$QUEUE_MANAGER, %s, on %s::\n", state, info.Node)

	if full {
		dir := info.Directory
		if dir == "" {
			dir = "SYS$COMMON:[SYSEXE]"
		}

		c.Printf("  /ON=(*)\n  Database location:  %s\n", strings.ToUpper(dir))
	}

	c.setStatus(ssNormal | stsInhibitMsg)

	return nil
}

// queueAttributes is /FULL's attributes of a queue, in VMS 7.1's order,
// which is the qualifiers' names' (testdata/prt161's Q01, M05, M37, G01;
// bat98's for a batch queue). A batch queue shows its /JOB_LIMIT and
// working-set and CPU values; a printer queue its /BLOCK_LIMIT, /DEFAULT,
// /LIBRARY, /PROCESSOR, /SCHEDULE, and /SEPARATE, and "Lowercase" when
// its printer prints lower case; a generic queue only its /GENERIC list,
// owner, and protection. /RETAIN alone is every job's retention.
//
// Unconfirmed: /NOENABLE_GENERIC's and /NORECORD_BLOCKING's places and
// form (the probe set neither), and a /BLOCK_LIMIT with no minimum shown
// as its maximum alone.
func queueAttributes(v corevms.QueueView, names rightsNames) []string {
	q := &v.Queue

	var items []string

	add := func(format string, args ...any) { items = append(items, fmt.Sprintf(format, args...)) }
	printer := q.Kind == jobqueue.KindPrinter
	batch := q.Kind == jobqueue.KindBatch

	if q.Kind == jobqueue.KindGeneric {
		if len(q.Generic) > 0 {
			add("/GENERIC=(%s)", strings.Join(q.Generic, ","))
		}
	} else {
		add("/BASE_PRIORITY=%d", q.BasePriority)
	}

	if printer {
		switch {
		case q.BlockMinimum > 0:
			add("/BLOCK_LIMIT=(%d,%d)", q.BlockMinimum, q.BlockMaximum)
		case q.BlockMaximum > 0:
			add("/BLOCK_LIMIT=%d", q.BlockMaximum)
		}
	}

	// The characteristics by number, as VMS 7.1 showed them
	// ("/CHAR=(23,42)", Phase 158's LIB158C.COM log).
	if len(q.Characteristics) > 0 {
		numbers := make([]string, len(q.Characteristics))
		for i, n := range q.Characteristics {
			numbers[i] = strconv.Itoa(n)
		}

		add("/CHAR=(%s)", strings.Join(numbers, ","))
	}

	if batch {
		if q.CPUDefault != 0 {
			add("/CPUDEFAULT=%s", q.CPUDefault)
		}

		if q.CPUMaximum != 0 {
			add("/CPUMAXIMUM=%s", q.CPUMaximum)
		}
	}

	if printer {
		add("/DEFAULT=(%s)", strings.Join(queueDefaultWords(v), ","))

		if q.Lowercase {
			add("Lowercase")
		}

		if q.NoEnableGeneric {
			add("/NOENABLE_GENERIC")
		}
	}

	if batch {
		add("/JOB_LIMIT=%d", q.JobLimit)
	}

	if v.Security {
		add("/OWNER=%s", security.IdentifierText(uint32(q.Owner), names))
	}

	if printer && q.Processor != "" {
		add("/PROCESSOR=%s", q.Processor)
	}

	if v.Security {
		add("/PROTECTION=%s", q.Protection)
	}

	if printer && q.NoRecordBlocking {
		add("/NORECORD_BLOCKING")
	}

	switch q.Retain {
	case jobqueue.RetainAlways:
		add("/RETAIN")
	case jobqueue.RetainError:
		add("/RETAIN=ERROR")
	}

	if printer {
		if q.NoSizeSchedule {
			add("/SCHEDULE=(NOSIZE)")
		}

		var separate []string

		for _, s := range []struct {
			on   bool
			name string
		}{{q.Separate.Burst, "BURST"}, {q.Separate.Flag, "FLAG"}, {q.Separate.Trailer, "TRAILER"}} {
			if s.on {
				separate = append(separate, s.name)
			}
		}

		if len(separate) > 0 {
			add("/SEPARATE=(%s)", strings.Join(separate, ","))
		}
	}

	if batch {
		if q.WSDefault != 0 {
			add("/WSDEFAULT=%d", q.WSDefault)
		}

		if q.WSExtent != 0 {
			add("/WSEXTENT=%d", q.WSExtent)
		}

		if q.WSQuota != 0 {
			add("/WSQUOTA=%d", q.WSQuota)
		}
	}

	return items
}

// queueDefaultWords is a printer queue's /DEFAULT list, in order of name:
// BURST, FEED (unless NOFEED), FLAG, FORM, TRAILER, a page choice of one
// file shown "=ONE" (M05's "(BURST,FLAG=ONE,FORM=PRT161_F
// (stock=PRT161_STOCK),TRAILER=ONE)").
func queueDefaultWords(v corevms.QueueView) []string {
	q := &v.Queue

	var words []string

	page := func(name string, p jobqueue.Pages) {
		switch p {
		case jobqueue.PagesAll:
			words = append(words, name)
		case jobqueue.PagesOne:
			words = append(words, name+"=ONE")
		}
	}

	page("BURST", q.Defaults.Burst)

	if !q.Defaults.NoFeed {
		words = append(words, "FEED")
	}

	page("FLAG", q.Defaults.Flag)
	words = append(words, "FORM="+formWithStock(q.DefaultForm, v.DefaultFormStock))
	page("TRAILER", q.Defaults.Trailer)

	return words
}

// attributePieces splits an attribute where SHOW QUEUE may break its
// line: after each comma of its outermost list in parentheses
// ("/SEPARATE=(BURST," "FLAG," "TRAILER)"); an attribute with no list is
// one piece.
func attributePieces(item string) []string {
	var pieces []string

	depth, start := 0, 0

	for i, ch := range item {
		switch ch {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 1 {
				pieces = append(pieces, item[start:i+1])
				start = i + 1
			}
		}
	}

	return append(pieces, item[start:])
}
