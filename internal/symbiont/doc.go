// Package symbiont is govax's print symbiont (docs/planning/PHASE-161 -
// print queues.md, Decisions 8, 9, and 16): what a printer queue sends
// its printer for a print job, the bytes VMS 7.1's symbiont sent a line
// printer, then those bytes as a host text file.
//
// On VMS a print symbiont is a process that reads each file of a job
// through RMS and writes it, laid out on the job's form, to the printer.
// govax's is Go, in two layers:
//
//   - The device stream (Printer.Print, Printer.Stream): byte for byte
//     what VMS's symbiont and line printer driver sent the device. A file's
//     records go on the form's pages as their carriage control says
//     (text.go): a line feed before each, a form feed before the first on
//     a new page, the form's margins, /WRAP and /TRUNCATE, /FEED, /SPACE,
//     /PAGES, /HEADER, /PASSALL. A job's flag, burst, and trailer pages
//     (pages.go) are VMS's layout in a 5-by-7 block font (font.go). The
//     driver (driver.go) folds the text to capitals unless the printer
//     prints lower case, expands tabs, drops escapes and NULs, and cuts
//     each line at the printer's width.
//   - The host file (Printer.Host, host.go): the stream as host text, each
//     line ended, a page break a form feed starting the next page's first
//     line, the job's last form feed left off.
//
// The package knows nothing of RMS, the queue manager, or the machine: a
// Job carries its files as Readers of records and the facts its pages
// print, and the caller writes what comes back. A file that can't be
// opened prints its error lines in place of its text, and ends the job.
//
// A Printer keeps what lasts from job to job on a queue: the counts of
// files and jobs since the queue started, which choose the separation
// pages' border letter (A to Z) and digit, and whether anything has
// printed since then (a queue's start sends a form feed only if so).
//
// The tests replay testdata/prt161's probe: every case's job, its marker
// job, and the queue's restarts, held byte for byte to VMS's printer
// output (oracle_test.go).
package symbiont
