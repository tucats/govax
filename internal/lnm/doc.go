// Package lnm implements the VMS logical name database, which translates a
// name such as SYS$LOGIN into the string or strings it stands for.
//
// Logical names serve the purpose that environment variables and symbolic
// links serve on other systems. A program opens SYS$OUTPUT or
// PAYROLL:MASTER.DAT, and the translation decides at run time which device,
// directory, or file that is. The DCL commands DEFINE, ASSIGN, DEASSIGN, and
// SHOW LOGICAL use this package, and so do RMS file name processing and the
// $CRELNM, $DELLNM, $TRNLNM, and $CRELNT system services.
//
// # Names and tables
//
//   - A logical name is an entry in a named table. A table may hold one
//     definition of the name for each access mode (user, supervisor,
//     executive, and kernel).
//   - A definition has from 1 to 128 equivalence strings. A name with several
//     is a search list, whose strings are tried in order. Each string has its
//     own CONCEALED and TERMINAL attributes.
//   - Tables are found by name through two directory tables,
//     LNM$PROCESS_DIRECTORY and LNM$SYSTEM_DIRECTORY. A directory also holds
//     ordinary logical names that translate to table names. LNM$PROCESS,
//     LNM$GROUP, LNM$SYSTEM, and the search list LNM$FILE_DEV are such
//     names, so a program can redefine them.
//   - Every table except a directory has a parent table. Deleting a table
//     also deletes its descendants.
//
// For example, RMS translates the device part of a file name through
// LNM$FILE_DEV, which lists the process, job, group, and system tables in
// that order. A user's own definition of a name is therefore found before
// the one in the system table.
//
// # Processes and sharing
//
// A [Database] is the view of one process. Its process directory and
// process-private tables are its own. The system directory and every
// shareable table (the system table, a table for each UIC group, and a table
// for each job) exist once and are shared by all views. [NewDatabase] creates
// the first view, with the tables that VMS creates at startup.
// [Database.NewProcessView] creates the view of a new process. A subprocess
// shares the job table of its creator.
//
// # Rules
//
//   - This package does not check privileges. The callers in internal/corevms
//     (logicals.go and dcllogicals.go) check SYSNAM, GRPNAM, and the
//     protection of a table before they change it. This package keeps the
//     owner and protection code of each table for them (profile.go).
//   - The structural rules are enforced here, for every caller. A name can't
//     have a more privileged access mode than its table, and the tables that
//     are created at startup can't be deleted.
//   - Errors are vmserrors.VMSError values with the real $SSDEF numbers.
//   - A Database is not safe for concurrent use. The machine's goroutine owns
//     it.
//
// # Files
//
//   - database.go has the views, the search for tables, and translation.
//     table.go has the tables and their entries.
//   - define.go defines and deletes names, and createtable.go creates tables.
//   - match.go finds names by a wildcard pattern, and mode.go has the access
//     modes.
//   - filespec.go translates the device part of a file name for RMS.
//   - ppf.go has the strings that stand for files the process keeps open,
//     such as SYS$INPUT.
//   - quota.go charges tables against their quotas. How VMS charges a name is
//     unconfirmed.
//   - locale.go, dtformat.go, and timezone.go supply the predefined names for
//     languages, date and time formats, and the time zone.
//
// # Testing
//
// The unit tests cover each rule. TestLnm91DCLOracle and
// TestLnm91ServicesOracle compare the commands and the services with output
// recorded on VMS (testdata/lnm91). SET DEBUG LOGICALS traces translations
// in a running govax.
//
// The rules come from the logical name services in the VMS System Services
// Reference Manual and from chapter 11 of the OpenVMS User's Manual. See also
// "docs/planning/PHASE-25 - logical names.md" and
// "docs/planning/PHASE-91 - concealed logical names.md".
package lnm
