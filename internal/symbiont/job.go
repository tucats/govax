package symbiont

import (
	"time"
)

// Form is the form a job prints on: its page's length and width in lines
// and columns, its margins, and whether a line too long for it wraps to
// the next line or is cut.
type Form struct {
	Name                     string
	Length, Width            int
	Top, Bottom, Left, Right int
	Wrap, Truncate           bool
}

// Pages is a job's or queue's choice of flag, burst, or trailer pages:
// unset (the queue's default decides), none, one for the job, or one for
// every file.
type Pages int

const (
	PagesUnset Pages = iota
	PagesNone
	PagesAll
	PagesOne
)

// Switch is a file's own on-or-off choice, unset when its job's choice
// stands.
type Switch int

const (
	SwitchUnset Switch = iota
	SwitchOff
	SwitchOn
)

// Control is how a file's records say where each goes on the page: its
// record attributes' carriage control.
type Control int

const (
	// ControlCR is carriage-return carriage control: each record on a
	// line of its own (a line feed before it, a return after).
	ControlCR Control = iota
	// ControlFortran is FORTRAN carriage control: each record's first
	// byte says how the paper moves before it.
	ControlFortran
	// ControlPrint is print-file (PRN) carriage control: each record's
	// two-byte fixed control area says what goes before and after it.
	ControlPrint
	// ControlNone is no carriage control, printed as ControlCR is
	// (govax's choice, unconfirmed).
	ControlNone
)

// Record is one record of a file to print: its bytes, and for a print
// file its fixed control area's two bytes, the prefix and the postfix.
type Record struct {
	Data          []byte
	Prefix, Post  byte
	HasControlVFC bool
}

// Reader gives a file's records in order; Next's error is io.EOF after
// the last.
type Reader interface {
	Next() (Record, error)
}

// FileInfo is what a file flag or trailer page says of the file.
type FileInfo struct {
	// Name is the file's full name, with its node and device
	// (_GOVAX$DUA0:[SMITH]REPORT.LIS;1).
	Name string
	// FID is its file identification, "(19,2,0)".
	FID string
	// Revised is its revision date.
	Revised time.Time
	// Blocks is its size in blocks.
	Blocks int
	// Organization is "sequential", "relative", or "indexed".
	Organization string
	// Records describes its records ("variable length with a fixed
	// control size of 2 bytes and print file (PRN) carriage control").
	Records string
	// Owner is its owner's UIC as text, "[SYSTEM]".
	Owner string
	// Longest is its longest record's length in bytes.
	Longest int
}

// File is one file of a job: what the pages say of it, its records, and
// its own options.
type File struct {
	Info FileInfo
	// Open reads the file from its start, once for each copy. A failure
	// is printed on the paper (Error) in place of the file.
	Open func() (Reader, error)
	// Error gives the lines printed for a file Open couldn't open, VMS's
	// "%PSM-E-OPENIN, error opening ... as input" and the reason.
	Error func(err error) []string

	Control Control
	// Name is the file's name and type and version alone (PRT161S.TXT;1),
	// for the pages' block letters.
	NameType string

	Copies               int
	FirstPage, LastPage  int
	Header, Space        bool
	Passall              bool
	Feed                 Switch
	Flag, Burst, Trailer Switch
}

// Job is one print job: who queued it and when, its options, and its
// files.
type Job struct {
	Name     string
	Entry    int
	User     string
	UIC      string
	Account  string
	Priority int
	// Queue is the queue the job was queued to.
	Queue                string
	Queued, Started, End time.Time
	Note                 string
	Form                 Form

	Flag, Burst, Trailer Pages
	Feed                 Switch
	JobCount             int
	Files                []File
}

// Queue is what a job's queue adds to it: its default flag, burst,
// trailer, and feed choices for a job that makes none, and the pages it
// puts around every job (/SEPARATE).
type Queue struct {
	Name                                      string
	DefaultFlag, DefaultBurst, DefaultTrailer Pages
	DefaultNoFeed                             bool
	SeparateFlag, SeparateBurst               bool
	SeparateTrailer                           bool
}

// Device is the printer: its full name (_GOVAX$LPA0:), and what its
// driver does to the text (Driver).
type Device struct {
	Name string
	Driver
}
