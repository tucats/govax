package rms

import (
	"errors"
	"fmt"
	"strings"
)

// A printer as the place of a utility's output file. A DCL utility that
// writes a listing (DIRECTORY/OUTPUT=, SHOW USERS/OUTPUT=, DUMP/OUTPUT=)
// makes a file of text records through this package. On VMS the file may
// be on a printer: RMS opens LPA0: as a record device, and the records
// are printed. Here a printer is a fourth kind of place beside the host,
// a volume, and a tape, for an output file only:
//
//   - LocateOutput gives a name that leads to a printer a location with
//     Printer set, when the process may write to that printer directly.
//   - The creators of a file of records (CreateRecordFile and its kin)
//     give such a location's records to the printer, which prints them
//     when the last is written.
//
// Whatever else is done with such a location (a file of blocks, a read)
// finds no volume on the device and fails as it did before, with
// RMS$_DNR. The printers themselves are internal/corevms's, which this
// package can't import; Session.Printers is how it reaches them.

// PrinterWriter writes a utility's listing to a printer: Session.Printers.
type PrinterWriter interface {
	// PrinterFor reports whether spec names a printer that the process
	// may write to directly, and its device name ("LPA0"). A printer
	// that a started queue holds is not one, unless the process has
	// SHARE.
	PrinterFor(spec string) (device string, ok bool)

	// PrintRecords prints records on the printer that spec names, as
	// one file of carriage-return records. The host file is named for
	// the file that spec gives after the device ("LPA0:DIRECTORY.LIS").
	// The status is SS$_NORMAL, or why the printer refused.
	PrintRecords(spec string, records [][]byte) uint32
}

// PrinterLocation is the place of an output file named name, for which
// Locate or Side found no volume (err): a printer's location, and true,
// if name leads to a printer that the process may write to. LocateOutput
// asks it, and so does a command that places its output file by Side.
func (s *Session) PrinterLocation(name string, err error) (FileLocation, bool) {
	var notMounted *NotMountedError
	if s.Printers == nil || !errors.As(err, &notMounted) {
		return FileLocation{}, false
	}

	if _, ok := s.Printers.PrinterFor(name); !ok {
		return FileLocation{}, false
	}

	return FileLocation{Printer: true, Name: strings.ToUpper(name)}, true
}

// printRecords writes records to the printer at loc (a location with
// Printer set).
func (s *Session) printRecords(loc FileLocation, records [][]byte) error {
	if s.Printers == nil {
		return fmt.Errorf("rms: %s: no printer", loc.Name)
	}

	if st := s.Printers.PrintRecords(loc.Name, records); st&1 == 0 {
		return fmt.Errorf("rms: printing %s: status %%X%08X", loc.Name, st)
	}

	return nil
}
