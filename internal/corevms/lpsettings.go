package corevms

import (
	iodev "github.com/tucats/govax/internal/io"
)

// A line printer's characteristics as DCL's SET PRINTER and SHOW PRINTER
// read and change them (docs/planning/PHASE-161 - print queues.md,
// Decision 3, subtask 6). A printer, LPA0: to LPA7:, keeps them in its
// device record as VMS's printer driver keeps them in its UCB:
//
//   - the device type (DVI$_DEVTYPE), $LPDEF's LP$_LP11, LP$_LA11, or
//     LP$_LA180;
//   - the page width, which is also the default buffer size
//     (DVI$_DEVBUFSIZ), as SET PRINTER/WIDTH changed both on VMS 7.1
//     (testdata/prt161's D12);
//   - DEVDEPEND: the LP$M_ characteristics (CR, MECHFORM, PRINTALL, WRAP,
//     TRUNCATE, TAB, LOWER, PASSALL, FALLBACK, ...) in its low three
//     bytes, and the page length in its top byte (LP$V_PAGE_L), as the
//     third run's C01 and C02 showed them.
//
// SET PRINTER is Go code here, not a program issuing IO$_SETMODE, so it
// comes here for the rules a program's $QIO would meet: OPER, which the
// DCL Dictionary says SET PRINTER needs, and the device's allocation.

// PrinterSettings are a printer's characteristics.
type PrinterSettings struct {
	// Device is the printer's name, as SET PRINTER's messages show it:
	// "LPA0:".
	Device string

	// Type is the printer type, an LP$_ code (LP$_LP11).
	Type uint32

	// Width is the page width, Page the page length.
	Width uint16
	Page  uint8

	// Characteristics are the LP$M_ bits, DEVDEPEND's low three bytes.
	Characteristics uint32
}

// printerPageShift is LP$V_PAGE_L, where the page length is in DEVDEPEND.
const printerPageShift = 24

// PrinterSettings returns the characteristics of the printer device names
// (a device or a logical name for one, as $ASSIGN takes it). The status is
// 0, the name's translation status, SS$_NOSUCHDEV for no such device, or
// SS$_IVDEVNAM for a device that isn't a printer, as SHOW TERMINAL of a
// disk is (unconfirmed for SHOW PRINTER).
func (env *Environment) PrinterSettings(device string) (PrinterSettings, uint32) {
	d, st := env.printerDevice(device)
	if st != 0 {
		return PrinterSettings{}, st
	}

	return PrinterSettings{
		Device:          d.Name + ":",
		Type:            d.DevType,
		Width:           uint16(d.DevBufSize),
		Page:            uint8(d.DevDepend >> printerPageShift),
		Characteristics: d.DevDepend &^ (0xFF << printerPageShift),
	}, 0
}

// SetPrinterSettings gives the printer s.Device names s's characteristics,
// as SET PRINTER does: it needs OPER (SS$_NOPRIV, nothing changed), and a
// printer allocated to another job's process is SS$_DEVALLOC unless the
// caller has SHARE, as $ASSIGN would refuse its channel (VMS 7.1 refused
// ALLOCATE so: testdata/prt161's M11). Each change counts one operation
// on the device, as each SET PRINTER did on VMS 7.1 (the third run's
// C02). The status is 0, PrinterSettings' for the name, or the refusal's.
func (env *Environment) SetPrinterSettings(s PrinterSettings) uint32 {
	d, st := env.printerDevice(s.Device)
	if st != 0 {
		return st
	}

	if st := env.CommandPrivilege("SET PRINTER"); st != 0 {
		return st
	}

	if d.Allocated() && !env.InTreeOf(d.PID) && !env.MayShareDevice() {
		return ssDevAlloc
	}

	d.DevType = s.Type
	d.DevBufSize = uint32(s.Width)
	d.DevDepend = s.Characteristics&^(0xFF<<printerPageShift) | uint32(s.Page)<<printerPageShift
	d.OpCnt++

	return 0
}

// printerDevice is the printer device names, or the status that says why
// there's none: PrinterSettings has them.
func (env *Environment) printerDevice(device string) (*iodev.Device, uint32) {
	physical, st := env.deviceName(device)
	if st != 0 {
		return nil, st
	}

	d, found := env.Devices.Find(physical)
	if !found {
		return nil, ssNoSuchDev
	}

	if d.DevClass != iodev.DeviceClassLP {
		return nil, ssIvDevNam
	}

	return d, 0
}
