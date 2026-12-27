// Package symbiont implements the print symbiont of govax. It converts a print
// job into the bytes that VMS 7.1 would send to a line printer, and converts
// those bytes into a text file for the host.
//
// On VMS a print symbiont is a process that works for a printer queue. It reads
// the files of a job, lays them out on the form of the job, adds separation
// pages with the name of the user, and writes the result to the printer. A
// form is the description of the paper: its length, width, and margins. In
// govax the symbiont is ordinary Go code that the queue manager calls
// (internal/corevms/printjobs.go).
//
// The package knows nothing of RMS, the queues, or the machine. Its caller
// describes the job in a [Job], supplies each file as a [Reader] of records,
// and writes the result. internal/hostprint then prints the host file.
//
// # Two forms of output
//
// The device stream is byte for byte what the symbiont and the line printer
// driver of VMS sent to the device. [Printer.Print] lays out a job in pieces,
// and [Printer.Stream] passes them through the driver and joins them. Three
// parts of the code build it:
//
//   - The layout of the text (text.go). The carriage control of a record states
//     how the paper moves before and after it. The form and the qualifiers of
//     PRINT, such as /SPACE, /PAGES, and /HEADER, decide where a page ends.
//   - The flag, burst, and trailer pages (pages.go), with large letters from a
//     block font of 5 by 7 dots (font.go).
//   - The rules of the driver (driver.go). It converts the text to uppercase
//     unless the printer has lowercase letters, expands tabs, drops escape and
//     null characters, and cuts each line at the width of the printer. A file
//     printed with /PASSALL bypasses it.
//
// The host file is the same stream as ordinary text, from [Printer.Host]
// (host.go). Every line has an ending. A page break is a form feed at the start
// of the next page, and the last form feed of the job is removed.
//
// # Printing without a queue
//
// A program can also write to the printer itself, for example with COPY to
// LPA0:. Then there is no job and there are no separation pages. [Direct]
// produces the bytes from the records alone (direct.go). The caller is
// internal/corevms/printdirect.go.
//
// # State between jobs
//
// Use one [Printer] for each queue and keep it while the queue runs. It counts
// the files and jobs since the queue started. The counts choose the letter and
// digit in the border of the separation pages. The Printer also records
// whether anything has been printed, because starting a queue sends a form
// feed only after earlier output.
//
// A file that cannot be opened prints its error message in place of its text,
// and ends the job.
//
// # Testing
//
// TestSymbiontFirstRun and TestSymbiontSecondRun repeat the jobs of the probe
// in testdata/prt161 and compare every byte with the output of a VMS printer.
// TestDirectWrites does the same for direct output, and TestHostFile checks the
// host text. A change to the layout needs evidence from VMS. The design is in
// docs/planning/PHASE-161 - print queues.md.
package symbiont
