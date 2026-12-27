package lnm

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/vmserrors"
)

// Names of the tables every Database starts with.
const (
	ProcessDirectoryName = "LNM$PROCESS_DIRECTORY"
	SystemDirectoryName  = "LNM$SYSTEM_DIRECTORY"
	ProcessTableName     = "LNM$PROCESS_TABLE"
	SystemTableName      = "LNM$SYSTEM_TABLE"
)

// Database is one process's view of the logical name tables: its own
// process directory and the process-private tables cataloged there (its
// process table among them), plus the shareable tables every process on
// the system sees, which are cataloged in the system directory: the
// system table, the group tables, and the job tables.
//
// The shareable half is held once, in a sharedTables, and every process's
// Database points to it (docs/planning/PHASE-45 - create and delete process.md,
// subtask 3). NewDatabase makes the first process's view, along with the
// shareable tables; NewProcessView makes another process's view of the same
// ones. A name one process defines in its process table is seen by no other
// process; one it defines in its job table is seen by every process in its job,
// and one in the system table by every process.
type Database struct {
	ProcessDirectory *Table
	SystemDirectory  *Table

	// GroupTableName is this process's group table, LNM$GROUP_gggggg
	// with its UIC group in six octal digits.
	GroupTableName string

	// JobTableName is this process's job table, LNM$JOB_xxxxxxxx: on VMS
	// the eight hexadecimal digits are the address of the job's job
	// information block; govax numbers the job tables (NewJobTable).
	JobTableName string

	// uic is the process's UIC (SetUIC), the owner of the tables it
	// makes.
	uic uint32

	// Trace, when non-nil, receives a line for each define, delete, and
	// translation (the console wires it to SET DEBUG LOGICALS).
	Trace func(format string, args ...any)

	// tables lists the process's private tables, its directory included,
	// in creation order.
	tables []*Table

	// shared holds the tables every process shares.
	shared *sharedTables

	// limited says the Database is InnerModes's view, which translates
	// only names of limit's mode or an inner one.
	limited bool
	limit   Mode
}

// InnerModes returns a view of db whose translations see only logical
// names of mode or an inner (more privileged) one, whatever access mode
// they ask for: the image activator's, for an image installed with
// privileges, which takes a shareable image's name only from executive-
// and kernel-mode names (docs/planning/PHASE-159 - WHAT utility.md, V.9).
// The view shares db's tables; it is for translating, briefly, not for
// defining names.
func (db *Database) InnerModes(mode Mode) *Database {
	view := *db
	view.limited, view.limit = true, mode

	return &view
}

// translationMode is the mode a translation asked for at mode is made
// at: mode, or the view's limit when that is inner to it (InnerModes).
func (db *Database) translationMode(mode Mode) Mode {
	if db.limited && mode > db.limit {
		return db.limit
	}

	return mode
}

// sharedTables is the shareable half of the logical name database: the
// system directory and every table cataloged in it, in creation order
// (the directory first), and the counters that keep the names the
// database makes up unique system-wide.
type sharedTables struct {
	tables []*Table

	// nextID numbers the default LNM$xxxx names CreateTable gives a table
	// created without a name.
	nextID uint32

	// nextJob numbers the job tables (NewJobTable).
	nextJob uint32
}

// NewDatabase returns the first process's Database, whose UIC is uic
// ([group,member], group in the high word), and with it the shareable
// tables every later process's view (NewProcessView) shares. It holds
// the standard VMS directories and tables:
//
//	LNM$PROCESS_DIRECTORY (process-private)
//	    LNM$PROCESS_DIRECTORY  names this directory
//	    LNM$PROCESS_TABLE      names the process table
//	    LNM$PROCESS            = "LNM$PROCESS_TABLE"
//	    LNM$JOB                = "LNM$JOB_xxxxxxxx"
//	    LNM$GROUP              = "LNM$GROUP_gggggg"
//	LNM$SYSTEM_DIRECTORY (shareable)
//	    LNM$SYSTEM_DIRECTORY   names this directory
//	    LNM$SYSTEM_TABLE       names the system table
//	    LNM$GROUP_gggggg       names the group table
//	    LNM$JOB_xxxxxxxx       names the job table
//	    LNM$DT_FORMAT_TABLE    names the date and time formats' table
//	    LNM$SYSTEM             = "LNM$SYSTEM_TABLE"
//	    LNM$FILE_DEV           = "LNM$PROCESS", "LNM$JOB", "LNM$GROUP", "LNM$SYSTEM"
//	    LNM$DCL_LOGICAL        = "LNM$FILE_DEV" (supervisor mode)
//	    LNM$DIRECTORIES        = "LNM$PROCESS_DIRECTORY", "LNM$SYSTEM_DIRECTORY"
//	    LNM$TEMPORARY_MAILBOX  = "LNM$JOB"
//	    LNM$PERMANENT_MAILBOX  = "LNM$SYSTEM"
//
// This follows the User's Manual's tables 11-1, 11-2 and 11-4, minus the
// cluster tables govax doesn't have. The tables are kernel mode, and the
// directory logical names executive mode, so they're visible to a
// translation at any access mode but kernel; LNM$DCL_LOGICAL is
// supervisor mode, as VMS's is. None of these tables can be deleted.
func NewDatabase(uic uint32) *Database {
	sh := &sharedTables{}

	sys := newTable(SystemDirectoryName, Kernel, nil)
	sys.Directory = true
	sys.Shareable = true
	sys.permanent = true
	sys.Owner, sys.Protection = SystemUIC, SystemTableProtection

	// The system directory names itself.
	(&Database{SystemDirectory: sys, shared: sh}).catalog(sys, sys, Kernel, 0)

	db := &Database{SystemDirectory: sys, shared: sh}
	systab := db.newPermanentTable(SystemTableName, sys)
	systab.Owner, systab.Protection = SystemUIC, SystemTableProtection

	for _, n := range []struct {
		name string
		eqv  []string
		mode Mode
	}{
		{"LNM$SYSTEM", []string{SystemTableName}, Executive},
		{"LNM$FILE_DEV", []string{"LNM$PROCESS", "LNM$JOB", "LNM$GROUP", "LNM$SYSTEM"}, Executive},
		// DCL's own search list is supervisor mode, so a user may
		// redefine it, and a translation at executive or kernel mode
		// doesn't find it: VMS 7.1's F$TRNLNM(name,,,"EXECUTIVE") was ""
		// for every name (testdata/ppf71).
		{"LNM$DCL_LOGICAL", []string{"LNM$FILE_DEV"}, Supervisor},
		{"LNM$DIRECTORIES", []string{ProcessDirectoryName, SystemDirectoryName}, Executive},
		// Where $CREMBX puts mailbox logical names
		// (docs/planning/PHASE-26 - more system services.md subtask 29): a
		// temporary mailbox's in the job table, so every process in the job can
		// find it.
		{"LNM$TEMPORARY_MAILBOX", []string{"LNM$JOB"}, Executive},
		{"LNM$PERMANENT_MAILBOX", []string{"LNM$SYSTEM"}, Executive},
	} {
		e := directoryName(n.name, n.eqv)
		e.Mode = n.mode
		sys.add(e)
	}

	// The first process's group table, then its job's, so the system
	// directory lists them in that order.
	db.newGroupTable(uic)

	view := db.NewProcessView(uic, db.NewJobTable(uic))

	// The date and time formats LIBRTL reads, and the system's names
	// for the standard ones (dtformat.go).
	db.newDTFormatTable()
	db.defineDTFormatNames()

	// The time zone's difference from UTC (timezone.go).
	db.defineTimeZone()

	return view
}

// groupTableName is the name of the group table of a process whose UIC
// is uic: LNM$GROUP_gggggg, with the group in six octal digits.
func groupTableName(uic uint32) string {
	return fmt.Sprintf("LNM$GROUP_%06o", uic>>16)
}

// jobTablePrefix begins every job table's name.
const jobTablePrefix = "LNM$JOB_"

// NewJobTable creates a new job's logical name table in the system
// directory, kernel mode and permanent (no user deletes it: it lasts as
// long as its job), owned by owner, the job's UIC, and returns its name,
// LNM$JOB_xxxxxxxx. The number stands for the job information block's
// address that VMS uses; govax's are 80000100, 80000200, and so on (a
// choice, not VMS's). Its directory entry has NO_ALIAS, as VMS 7.1's
// did (SHOW LOGICAL/FULL showed "[kernel,no_alias,table]",
// testdata/run174's L05): no outer-mode name can hide it.
func (db *Database) NewJobTable(owner uint32) string {
	db.shared.nextJob++

	name := fmt.Sprintf("%s%08X", jobTablePrefix, 0x80000000+db.shared.nextJob<<8)
	t := db.newPermanentTable(name, db.SystemDirectory)
	t.Owner, t.Protection = owner, OwnerProtection
	t.catalog.Attrs |= AttrNoAlias

	return name
}

// DeleteJobTable deletes the job table name (NewJobTable's), with every
// name in it and any table created under it, when its job ends: the
// deletion of its master process (VAX/VMS Internals and Data Structures,
// section 22.2.1, step 19, where the JIB goes, and the job table with
// it). It reports whether there was such a table; a name that isn't a
// job table's (LNM$JOB_xxxxxxxx) deletes nothing.
func (db *Database) DeleteJobTable(name string) bool {
	if !strings.HasPrefix(name, jobTablePrefix) {
		return false
	}

	for _, t := range db.shared.tables {
		if t.Name == name && t.Parent == db.SystemDirectory && t.catalog != nil {
			db.removeEntry(t.catalog)

			return true
		}
	}

	return false
}

// NewProcessView returns a new process's view of db's shareable tables:
// a process directory and process table of its own, with the process
// whose UIC is uic in the job whose table is jobTable (NewJobTable's
// name: its creator's, for a subprocess). Its group's table is created
// if no process of the group has had one yet. The view starts with
// db's Trace.
func (db *Database) NewProcessView(uic uint32, jobTable string) *Database {
	v := &Database{
		SystemDirectory: db.SystemDirectory,
		GroupTableName:  groupTableName(uic),
		JobTableName:    jobTable,
		Trace:           db.Trace,
		shared:          db.shared,
		uic:             uic,
	}

	v.ProcessDirectory = newTable(ProcessDirectoryName, Kernel, nil)
	v.ProcessDirectory.Directory = true
	v.ProcessDirectory.permanent = true
	v.ProcessDirectory.Owner, v.ProcessDirectory.Protection = uic, OwnerProtection
	v.catalog(v.ProcessDirectory, v.ProcessDirectory, Kernel, 0)

	prc := v.newPermanentTable(ProcessTableName, v.ProcessDirectory)
	prc.Owner, prc.Protection = uic, OwnerProtection

	if !v.SystemDirectory.hasName(v.GroupTableName) {
		v.newGroupTable(uic)
	}

	for _, n := range []struct{ name, eqv string }{
		{"LNM$PROCESS", ProcessTableName},
		{"LNM$JOB", jobTable},
		{"LNM$GROUP", v.GroupTableName},
	} {
		v.ProcessDirectory.add(directoryName(n.name, []string{n.eqv}))
	}

	return v
}

// directoryName returns an executive-mode logical name for a directory,
// translating to the table names eqv.
func directoryName(name string, eqv []string) *Entry {
	e := &Entry{Name: name, Mode: Executive}
	for _, v := range eqv {
		e.Equivalences = append(e.Equivalences, Equivalence{Value: v})
	}

	return e
}

// newPermanentTable makes a table that can't be deleted, kernel mode,
// cataloged in parent's directory; its caller gives it its profile.
func (db *Database) newPermanentTable(name string, parent *Table) *Table {
	t := newTable(name, Kernel, parent)
	t.permanent = true

	db.catalog(t, db.directoryFor(parent), Kernel, 0)

	return t
}

// catalog records t in its table list, the shared one for a shareable
// table, and enters its name in dir.
func (db *Database) catalog(t, dir *Table, mode Mode, attrs uint32) {
	e := &Entry{Name: t.Name, Mode: mode, Attrs: attrs | AttrTable, Target: t}
	t.catalog = e
	dir.add(e)

	list := db.listFor(t)
	*list = append(*list, t)
}

// listFor returns the table list t belongs in: the shared one for a
// shareable table, the process's own otherwise.
func (db *Database) listFor(t *Table) *[]*Table {
	if t.Shareable {
		return &db.shared.tables
	}

	return &db.tables
}

// directoryFor returns the directory a table with `parent` parent is
// cataloged in: the system directory for a shareable table, the process
// directory otherwise ($CRELNT's partab description).
func (db *Database) directoryFor(parent *Table) *Table {
	if parent.Shareable {
		return db.SystemDirectory
	}

	return db.ProcessDirectory
}

// Tables returns every table the process sees, directories included: its
// private ones and then the shareable ones, each in creation order.
func (db *Database) Tables() []*Table {
	return append(append([]*Table(nil), db.tables...), db.shared.tables...)
}

// Children returns the tables whose parent is t, in creation order (SHOW
// LOGICAL/STRUCTURE). A table's children are shareable exactly when it
// is, so they're all in its own list.
func (db *Database) Children(t *Table) []*Table {
	var out []*Table

	for _, c := range *db.listFor(t) {
		if c.Parent == t {
			out = append(out, c)
		}
	}

	return out
}

func (db *Database) tracef(format string, args ...any) {
	if db.Trace != nil {
		db.Trace(format, args...)
	}
}

func status(code uint32) error {
	return vmserrors.New(code)
}

// ResolveTables translates tabnam, a table name or a logical name that
// iteratively translates to table names, into the list of tables it
// designates, in search order. This is how every service's tabnam
// argument is interpreted:
//
//   - The name is looked up in the process directory and then the system
//     directory. VMS defines LNM$DIRECTORIES as that list; the search
//     order is fixed here rather than read from it, since resolving
//     LNM$DIRECTORIES itself needs a directory to look in.
//   - A table-name entry designates its table. Any other entry is
//     translated one more level, each equivalence string in order, so a
//     search list of tables (LNM$FILE_DEV) yields each of its tables.
//   - Names and tables at an access mode less privileged than mode are
//     ignored ($TRNLNM's acmode rule). User considers everything.
//   - An equivalence string that doesn't name anything in a directory is
//     skipped, so one stale element doesn't disable a whole search list.
//
// Errors: SS$_IVLOGNAM for a name that is empty or longer than 255
// characters, SS$_NOLOGTAB when tabnam isn't in either directory,
// SS$_IVLOGTAB when it is but leads to no table, and SS$_TOOMANYLNAM when
// the translation goes more than MaxDepth levels deep (which is also how
// a circular definition ends). A table reached twice is listed once.
func (db *Database) ResolveTables(tabnam string, mode Mode) ([]*Table, error) {
	if tabnam == "" || len(tabnam) > MaxNameLength {
		return nil, status(vmserrors.SS_IVLOGNAM)
	}

	var out []*Table

	seen := map[*Table]bool{}

	found, err := db.resolveTableName(tabnam, mode, 0, &out, seen)
	if err != nil {
		return nil, err
	}

	if !found {
		return nil, status(vmserrors.SS_NOLOGTAB)
	}

	if len(out) == 0 {
		return nil, status(vmserrors.SS_IVLOGTAB)
	}

	return out, nil
}

func (db *Database) resolveTableName(name string, mode Mode, depth int, out *[]*Table, seen map[*Table]bool) (bool, error) {
	if depth > MaxDepth {
		return false, status(vmserrors.SS_TOOMANYLNAM)
	}

	e := db.ProcessDirectory.lookup(name, mode, false)
	if e == nil {
		e = db.SystemDirectory.lookup(name, mode, false)
	}

	if e == nil {
		return false, nil
	}

	if e.IsTable() {
		if e.Target.Mode <= mode && !seen[e.Target] {
			seen[e.Target] = true

			*out = append(*out, e.Target)
		}

		return true, nil
	}

	for _, eqv := range e.Equivalences {
		if _, err := db.resolveTableName(eqv.Value, mode, depth+1, out, seen); err != nil {
			return false, err
		}
	}

	return true, nil
}

// Translate performs one level of translation of lognam, searching the
// tables tabnam designates (see ResolveTables) in order and returning
// the first match — $TRNLNM's lookup. The caller reads the equivalence
// strings, attributes, and containing table from the returned Entry; no
// further translation of an equivalence string is done here.
//
// mode is $TRNLNM's acmode: names at a less privileged mode are ignored,
// and of those left in a table the outermost wins. attr may contain
// AttrCaseBlind to match lognam without regard to letter case.
//
// Errors: those of ResolveTables, SS$_IVLOGNAM for an empty or too-long
// lognam, SS$_BADPARAM for an attr bit other than AttrCaseBlind, and
// SS$_NOLOGNAM when no table has the name.
func (db *Database) Translate(tabnam, lognam string, mode Mode, attr uint32) (*Entry, error) {
	return db.TranslateWhere(tabnam, lognam, mode, attr, nil)
}

// TranslateWhere is Translate searching only the tables may allows (all
// of them when may is nil): $TRNLNM's, which a table's protection may
// keep from a process. A table may refuses is passed over; if no table
// has the name and one was passed over, the error is SS$_NOPRIV (VMS
// 7.1's for a table closed to the caller, testdata/priv94's case 61).
// Whether a search list's later table is searched after an earlier one
// is refused is unconfirmed.
func (db *Database) TranslateWhere(tabnam, lognam string, mode Mode, attr uint32, may func(*Table) bool) (*Entry, error) {
	if lognam == "" || len(lognam) > MaxNameLength {
		return nil, status(vmserrors.SS_IVLOGNAM)
	}

	if attr&^AttrCaseBlind != 0 {
		return nil, status(vmserrors.SS_BADPARAM)
	}

	mode = db.translationMode(mode)

	tables, err := db.ResolveTables(tabnam, mode)
	if err != nil {
		return nil, err
	}

	refused := false

	for _, t := range tables {
		if may != nil && !may(t) {
			refused = true

			continue
		}

		if e := t.lookup(lognam, mode, attr&AttrCaseBlind != 0); e != nil {
			db.tracef("translate %s in %s: found in %s [%s]", lognam, tabnam, t.Name, e.Mode)

			return e, nil
		}
	}

	db.tracef("translate %s in %s: no match", lognam, tabnam)

	if refused {
		return nil, status(vmserrors.SS_NOPRIV)
	}

	return nil, status(vmserrors.SS_NOLOGNAM)
}

// DefineProcessNames defines the process-permanent names VMS's LOGINOUT
// gives an interactive process, all equated to its terminal, the
// physical device name terminal (for example "_TTA0:"):
//
//	SYS$INPUT, SYS$OUTPUT, SYS$ERROR, SYS$COMMAND   executive mode, TERMINAL
//	TT                                              executive mode, CONCEALED, TERMINAL
//
// TT's string is the device's name without its underscore ("TTA0:"), as
// VMS 7.1's was ("OPA0:", testdata/ppf71).
//
// All go in the process table. On VMS the SYS$ names' equivalence
// strings are process-permanent file strings (ppf.go), naming the files
// LOGINOUT opened; govax's process startup redefines them so once the
// process has its files (corevms's OpenTerminalFiles), and these plain
// names serve until then.
func (db *Database) DefineProcessNames(terminal string) error {
	for _, name := range []string{"SYS$INPUT", "SYS$OUTPUT", "SYS$ERROR", "SYS$COMMAND"} {
		eqv := []Equivalence{{Value: terminal, Attrs: AttrTerminal}}
		if _, err := db.Define(ProcessTableName, name, Executive, 0, eqv); err != nil {
			return err
		}
	}

	_, err := db.Define(ProcessTableName, "TT", Executive, 0,
		[]Equivalence{{Value: strings.TrimPrefix(terminal, "_"), Attrs: AttrConcealed | AttrTerminal}})

	return err
}
