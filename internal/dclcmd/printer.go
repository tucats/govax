package dclcmd

import (
	"strings"

	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// SET PRINTER and SHOW PRINTER (docs/planning/PHASE-161 - print
// queues.md, Decision 3, subtask 6): a line printer's characteristics,
// LPA0: to LPA7:, changed and shown as VMS 7.1 changed and showed LPA0:
// (testdata/prt161's D01, D02, D12, D13, and the third run's C02).
//
// SHOW PRINTER is SHOW DEVICE/FULL of the printer, which ends in its page
// and characteristics:
//
//	    Page width                   132    Page Length                          66
//	    No Carriage_return	Formfeed	Lowercase
//	    No Passall		No Wrap		No Printall
//	    No Fallback		No Tab		Truncate
//
// the three lines laid out with tabs, as VMS's are. SET PRINTER changes
// the characteristics its qualifiers name, the rest left as they are; it
// needs OPER, and each SET PRINTER counts one operation on the printer.

// PrinterOptions are SET PRINTER's parameter and qualifiers.
type PrinterOptions struct {
	// Device is the printer.
	Device string

	// Width and Page are /WIDTH and /PAGE, nil when not given.
	Width, Page *int

	// Type is /LP11, /LA11, /LA180, or /UNKNOWN's type, "" for none.
	Type string

	// Switches are the characteristics' qualifiers given, by qualifier
	// name, true to set the characteristic and false (NO) to clear it.
	Switches map[string]bool
}

// PrinterSwitch is one of SET PRINTER's characteristics' qualifiers: the
// LP$M_ bit it sets, and whether it sets the bit's opposite (/UPPERCASE
// clears LP$M_LOWER).
type PrinterSwitch struct {
	Qualifier string
	Bit       string
	Inverted  bool
}

// PrinterSwitches are SET PRINTER's characteristics' qualifiers, as the
// DCL Dictionary describes them and the third run's C02 showed each one's
// bit. /FF is LP$M_MECHFORM; /UPPERCASE is /NOLOWERCASE. VMS 7.1 has no
// /POLLED (C02E: %DCL-W-IVQUAL), nor the USB printers' /RESET, so
// govax's SET PRINTER has neither. The grammar's qualifiers are these and
// PrinterTypes (TestPrinterSwitches).
var PrinterSwitches = []PrinterSwitch{
	{"CR", "LP$M_CR", false},
	{"FALLBACK", "LP$M_FALLBACK", false},
	{"FF", "LP$M_MECHFORM", false},
	{"LOWERCASE", "LP$M_LOWER", false},
	{"PASSALL", "LP$M_PASSALL", false},
	{"PRINTALL", "LP$M_PRINTALL", false},
	{"TAB", "LP$M_TAB", false},
	{"TRUNCATE", "LP$M_TRUNCATE", false},
	{"UPPERCASE", "LP$M_LOWER", true},
	{"WRAP", "LP$M_WRAP", false},
}

// PrinterTypes are SET PRINTER's printer type qualifiers and the LP$_
// type each gives. /UNKNOWN is "nonstandard" (the DCL Dictionary), type
// 0, which SHOW PRINTER names "unknown" (govax's reading, unconfirmed).
var PrinterTypes = map[string]string{
	"LP11":    "LP$_LP11",
	"LA11":    "LP$_LA11",
	"LA180":   "LP$_LA180",
	"UNKNOWN": "",
}

// printerLines are the three lines of a printer's characteristics that
// SHOW PRINTER shows, from its DEVDEPEND: each characteristic by its name,
// with "No" before it when it is off; Uppercase and Lowercase for LP$M_LOWER.
// VMS separates them with one tab on the first line and two on the others.
func printerLines(depend uint32) []string {
	name := func(bit, on, off string) string {
		if depend&vmsdef.Symbols[bit] != 0 {
			return on
		}

		if off == "" {
			return "No " + on
		}

		return off
	}

	return []string{
		strings.Join([]string{
			name("LP$M_CR", "Carriage_return", ""),
			name("LP$M_MECHFORM", "Formfeed", ""),
			name("LP$M_LOWER", "Lowercase", "Uppercase"),
		}, "\t"),
		strings.Join([]string{
			name("LP$M_PASSALL", "Passall", ""),
			name("LP$M_WRAP", "Wrap", ""),
			name("LP$M_PRINTALL", "Printall", ""),
		}, "\t\t"),
		strings.Join([]string{
			name("LP$M_FALLBACK", "Fallback", ""),
			name("LP$M_TAB", "Tab", ""),
			name("LP$M_TRUNCATE", "Truncate", ""),
		}, "\t\t"),
	}
}

// SetPrinter is SET PRINTER: the printer's characteristics, as opts
// change them. A device that isn't a printer, or a change without OPER,
// is %SET-W-NOTSET with the status on the next line, and nothing is
// changed (the message unconfirmed: VMS 7.1 was only seen to succeed). A
// width out of 0 to 65535 or a page out of 1 to 255 (the DCL
// Dictionary's ranges) is %CLI-E-IVVALU. /WIDTH sets the default buffer
// size too (D12). /WRAP and /TRUNCATE may both be on: VMS 7.1 set /WRAP
// on a /TRUNCATE printer and kept both (C02I). $STATUS is %X10000001, as
// VMS 7.1 left it (C02A).
func (c *Context) SetPrinter(opts PrinterOptions) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	device := strings.ToUpper(strings.TrimSuffix(opts.Device, ":")) + ":"

	s, st := c.RTL.PrinterSettings(opts.Device)
	if st != 0 {
		return notSet(device, st)
	}

	if opts.Type != "" {
		s.Type = vmsdef.Symbols[PrinterTypes[strings.ToUpper(opts.Type)]]
	}

	if opts.Width != nil {
		if *opts.Width < 0 || *opts.Width > 65535 {
			return vmserrors.NewSegment(vmserrors.CLI_IVVALU, "WIDTH")
		}

		s.Width = uint16(*opts.Width)
	}

	if opts.Page != nil {
		if *opts.Page < 1 || *opts.Page > 255 {
			return vmserrors.NewSegment(vmserrors.CLI_IVVALU, "PAGE")
		}

		s.Page = uint8(*opts.Page)
	}

	for _, sw := range PrinterSwitches {
		if on, given := opts.Switches[sw.Qualifier]; given {
			if on != sw.Inverted {
				s.Characteristics |= vmsdef.Symbols[sw.Bit]
			} else {
				s.Characteristics &^= vmsdef.Symbols[sw.Bit]
			}
		}
	}

	if st := c.RTL.SetPrinterSettings(s); st != 0 {
		return notSet(s.Device, st)
	}

	c.setStatus(ssNormal | stsInhibitMsg)

	return nil
}

// PrinterShowOptions are SHOW PRINTER's parameter and qualifiers.
type PrinterShowOptions struct {
	// Device is the printer.
	Device string

	// Output is /OUTPUT's file, "" for SYS$OUTPUT; NoOutput is /NOOUTPUT.
	Output   string
	NoOutput bool
}

// ShowPrinter is SHOW PRINTER: the printer's SHOW DEVICE/FULL, as VMS 7.1
// showed LPA0: (D02). A device that isn't a printer is
// %SYSTEM-F-IVDEVNAM, as SHOW TERMINAL of a disk is, and one that doesn't
// exist %SYSTEM-W-NOSUCHDEV (both unconfirmed for SHOW PRINTER).
// $STATUS is %X10000001 (D02).
func (c *Context) ShowPrinter(opts PrinterShowOptions) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	s, st := c.RTL.PrinterSettings(opts.Device)
	if st != 0 {
		return statusFailure(st)
	}

	d, _ := c.Devices.Find(s.Device)

	c.setStatus(ssNormal | stsInhibitMsg)

	if opts.NoOutput {
		return nil
	}

	if opts.Output == "" {
		c.showRecordDeviceFull(d)

		return nil
	}

	var report strings.Builder

	saved := c.Out
	c.Out = &report

	c.showRecordDeviceFull(d)

	c.Out = saved

	return c.writeShowListing(opts.Output, strings.Split(strings.TrimSuffix(report.String(), "\n"), "\n"))
}

// init checks that every switch and type names a symbol $LPDEF has.
func init() {
	for _, sw := range PrinterSwitches {
		if _, ok := vmsdef.Symbols[sw.Bit]; !ok {
			panic("dclcmd: no printer characteristic " + sw.Bit)
		}
	}

	for _, symbol := range PrinterTypes {
		if _, ok := vmsdef.Symbols[symbol]; symbol != "" && !ok {
			panic("dclcmd: no printer type " + symbol)
		}
	}
}
