package corevms

import (
	"context"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/tucats/govax/internal/hostprint"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/jobqueue"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/symbiont"
)

// Writing to a printer directly (docs/planning/PHASE-161 - print
// queues.md, Decision 11; subtask 12): COPY to LPA0:, DCL's OPEN/WRITE of
// it, a program's $CREATE of it (and so a SYS$OUTPUT that is the
// printer).
//
// What a program writes goes to the printer through its driver alone,
// not the symbiont: each record moves the paper as its carriage control
// says, with no pages and no flag pages (symbiont.Direct), as VMS 7.1's
// direct writes printed (testdata/prt161's SETUP and M01). govax collects
// the records while the file is open; closing it writes them, as host
// text, to a host file in the printer's queue directory named for the
// device and the file ("LPA0-REPORT.LIS", Decision 6), and runs the
// printer's command on it, as a print job's files are printed
// (printjobs.go). A command that fails tells the operators, its host
// file kept.
//
// A started printer queue's symbiont holds its printer allocated
// (holdPrinters), as VMS's SYMBIONT_1 held LPA0: (M12): a process
// without SHARE privilege can't open it then, RMS$_DNR over
// SS$_DEVALLOC, as VMS 7.1 refused SYSTEM without SHARE and TESTER (M11,
// M12); with SHARE it may, as the probe's SYSTEM did, each write its own
// host file.

// holdPrinters gives each printer to the started queue on it, as the
// database d says, and takes it back from a queue no longer started: the
// device allocated to no process, its owner shown as SYMBIONT_n (n the
// unit's number plus one; VMS's numbers its symbiont processes, govax's
// choice, unconfirmed).
func (sys *System) holdPrinters(d *jobqueue.Database) {
	if sys.Devices == nil {
		return
	}

	for _, dev := range sys.Devices.All() {
		if dev.DevClass != iodev.DeviceClassLP {
			continue
		}

		held := d.DeviceQueue(dev.Name) != nil

		switch {
		case held && dev.Holder == "":
			unit, _ := hostprint.Unit(dev.Name)
			dev.Allocate(0, 0)
			dev.Holder = "SYMBIONT_" + strconv.Itoa(unit+1)
		case !held && dev.Holder != "":
			dev.Deallocate()
			dev.Holder = ""
		}
	}
}

// printerOutput is a direct write's stream to a printer: an
// rms.RecordDevice, which RMS's $CREATE and DCL's OPEN/WRITE open.
type printerOutput struct {
	sys    *System
	device *iodev.Device

	// name is the file's name and type the host file is named for
	// ("REPORT.LIS"), "" for none.
	name    string
	control symbiont.Control
	records []symbiont.Record
	closed  bool
}

// openPrinter opens the printer d for a direct write by env's process:
// SS$_DEVALLOC if another process, or a started queue's symbiont, has it
// allocated and the process hasn't SHARE.
func (env *Environment) openPrinter(d *iodev.Device) (*printerOutput, uint32) {
	if d.Allocated() && !env.InTreeOf(d.PID) && !env.MayShareDevice() {
		return nil, ssDevAlloc
	}

	// A printer is the PRINTER template's, closed to a user outside the
	// system group: VMS 7.1's OPEN/WRITE of LPA0: with its queue stopped
	// was RMS$_PRV for TESTER (testdata/dev192's B01; Phase 192,
	// Decision 11).
	if !env.mayAssign(d) {
		return nil, ssNoPriv
	}

	return &printerOutput{sys: env.System, device: d}, ssNormal
}

// Characteristics is the printer's DEVCHAR.
func (p *printerOutput) Characteristics() uint32 { return p.device.DevChar }

// NameFile names the host file for the file RMS opened ("REPORT.LIS").
func (p *printerOutput) NameFile(name string) { p.name = name }

// Put keeps a record, a line of carriage-return carriage control.
func (p *printerOutput) Put(record []byte, _ bool) (uint32, bool, error) {
	p.records = append(p.records, symbiont.Record{Data: append([]byte(nil), record...)})
	p.device.OpCnt++

	return ssNormal, false, nil
}

// WaitPut has nothing to wait for: a Put is done at once.
func (p *printerOutput) WaitPut() (uint32, error) { return ssNormal, nil }

// Get is a read of a printer, which has nothing to give: its end.
func (p *printerOutput) Get() ([]byte, uint32, error) { return nil, ssEndOfFile, nil }

// Close prints what was written (printDirect).
func (p *printerOutput) Close() {
	if p.closed {
		return
	}

	p.closed = true
	p.sys.printDirect(p.device, p.name, p.control, p.records)
}

// directRun is a direct write's command, printing.
type directRun struct {
	mu     sync.Mutex
	path   string
	done   bool
	result hostprint.Result
}

// printDirect prints records written directly to the printer d, a file
// named name, of carriage control control (see this file's opening
// comment). Nothing is written when there are no records, or when the
// System has no runner (a test's console: PrintHost).
func (sys *System) printDirect(d *iodev.Device, name string, control symbiont.Control, records []symbiont.Record) {
	if len(records) == 0 || sys.PrintHost.Runner == nil {
		return
	}

	hp, err := hostprint.Resolve(d.Name, sys.PrintHost.Settings, sys.PrintHost.Place)
	if err != nil {
		sys.directFailed("", hostprint.Result{Status: 127, ErrorLine: err.Error()})

		return
	}

	printer := symbiont.Printer{Device: symbiont.Device{Name: d.Name, Driver: symbiont.Driver{
		Lowercase: d.DevDepend&lpLower != 0, Width: int(d.DevBufSize),
	}}}
	crlf := sys.PrintHost.GOOS == "windows" || sys.PrintHost.GOOS == "" && runtime.GOOS == "windows"
	text := printer.Host([]symbiont.Piece{{Data: symbiont.Direct(control, records)}}, crlf)

	base, typ, _ := strings.Cut(strings.Split(name, ";")[0], ".")
	if base == "" {
		base = "OUTPUT"
	}

	f, path, err := hp.Create(d.Name, base, typ)
	if err == nil {
		_, err = f.Write(text)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}

	if err != nil {
		sys.directFailed(path, hostprint.Result{Status: 127, ErrorLine: err.Error()})

		return
	}

	run := &directRun{path: path}
	sys.directs = append(sys.directs, run)
	runner := sys.PrintHost.Runner

	go func() {
		res := hp.Print(context.Background(), runner, path)

		run.mu.Lock()
		run.done, run.result = true, res
		run.mu.Unlock()
	}()
}

// pollDirectPrints is the job controller's look at the direct writes'
// commands: each that has ended is done with, one that failed told to
// the operators.
func (sys *System) pollDirectPrints() {
	kept := sys.directs[:0]

	for _, run := range sys.directs {
		run.mu.Lock()
		done, res, path := run.done, run.result, run.path
		run.mu.Unlock()

		switch {
		case !done:
			kept = append(kept, run)
		case !res.Succeeded():
			sys.directFailed(path, res)
		}
	}

	sys.directs = kept
}

// directFailed tells the operators that a direct write's command failed:
// printFailed's message, without its job.
func (sys *System) directFailed(hostPath string, res hostprint.Result) {
	sys.printFailed(nil, hostPath, res)
}

// recordPrinter opens the printer d as RMS's record device (OpenRecordDevice).
func (env *Environment) recordPrinter(d *iodev.Device) (rms.RecordDevice, bool, uint32) {
	p, st := env.openPrinter(d)
	if st != ssNormal {
		return nil, true, st
	}

	return p, true, ssNormal
}

// OpenPrinterFile is DCL OPEN's step for a name that leads to a printer
// (printer true): a direct write's stream on it, a process-permanent
// file as OPEN makes one, whose records WRITE gives dev, printed when
// CLOSE closes it. status is SS$_NORMAL, or SS$_DEVALLOC for a printer a
// started queue (or another process) holds and the process hasn't
// SHARE, which OPEN shows as RMS$_DNR, as VMS 7.1's did (M11).
func (env *Environment) OpenPrinterFile(spec string, fac byte) (e *rms.PermanentEntry, dev rms.RecordDevice, printer bool, status uint32) {
	device, st := env.deviceName(spec)
	if st != 0 {
		return nil, nil, false, 0
	}

	d, found := env.Devices.Find(device)
	if !found || d.DevClass != iodev.DeviceClassLP {
		return nil, nil, false, 0
	}

	p, st := env.openPrinter(d)
	if st != ssNormal {
		return nil, nil, true, st
	}

	// The host file is named for the file the name gives after the
	// device ("LPA0:REPORT.LIS"), if any.
	if name := printerFileName(spec); name != "" || strings.Contains(spec, ":") {
		p.name = name
	}

	e, err := env.files.AddPermanent(&rms.FileHandle{Device: p, Access: fac},
		rms.PermanentOptions{Device: env.PermanentDevice(device), RAT: fabRATPRN, SQO: true})
	if err != nil {
		return nil, nil, true, ssExQuota
	}

	return e, p, true, ssNormal
}

// TerminalFor reports whether spec names the process's own terminal and
// nothing more (a device with no directory or file name, "TT:"), while
// the process's input is that terminal: the terminal's full name
// ("_GOVAX$OPA0:") and true. COPY reads such an input as it reads
// SYS$INPUT, the lines typed up to Ctrl/Z, and names it in full in its
// message (VMS 7.1, testdata/dcl211's I03).
func (env *Environment) TerminalFor(spec string) (string, bool) {
	spec = strings.TrimSpace(spec)
	if spec == "" || strings.ContainsAny(spec, "[]<>.;/\\") || !env.InputIsTerminal() {
		return "", false
	}

	device, st := env.deviceName(spec)
	if st != 0 {
		return "", false
	}

	if _, own := env.TerminalDevice(device); !own {
		return "", false
	}

	return "_" + env.NodeName + "$" + terminalName(device) + ":", true
}

// PrinterFor reports whether spec names a printer the process may write
// to directly: its device name ("LPA0") and true. A printer it may not
// write to (one a started queue holds, without SHARE), or a name that
// isn't a printer's, is false.
func (env *Environment) PrinterFor(spec string) (string, bool) {
	device, st := env.deviceName(spec)
	if st != 0 {
		return "", false
	}

	d, found := env.Devices.Find(device)
	if !found || d.DevClass != iodev.DeviceClassLP {
		return "", false
	}

	if _, st := env.openPrinter(d); st != ssNormal {
		return "", false
	}

	return d.Name, true
}

// PrintRecords prints records on the printer that spec names, for a DCL
// utility whose output file is there (rms.PrinterWriter: DIRECTORY
// /OUTPUT=LPA0:). The records are written as a program's direct write
// is, as carriage-return records, and printed at once. The host file is
// named for the file that spec gives after the device, as OPEN's is. The
// status is SS$_NORMAL, SS$_NOSUCHDEV for a name that leads to no
// printer, or the printer's refusal (openPrinter).
func (env *Environment) PrintRecords(spec string, records [][]byte) uint32 {
	device, st := env.deviceName(spec)
	if st != 0 {
		return ssNoSuchDev
	}

	d, found := env.Devices.Find(device)
	if !found || d.DevClass != iodev.DeviceClassLP {
		return ssNoSuchDev
	}

	p, st := env.openPrinter(d)
	if st != ssNormal {
		return st
	}

	p.name = printerFileName(spec)

	for _, r := range records {
		_, _, _ = p.Put(r, false)
	}

	p.Close()

	return ssNormal
}

// printerFileName is the name and type that spec gives after its device
// and directory ("LPA0:[X]REPORT.LIS" gives "REPORT.LIS"), in capitals,
// which a direct write's host file is named for; "" when spec has none.
func printerFileName(spec string) string {
	_, rest, ok := strings.Cut(spec, ":")
	if !ok {
		return ""
	}

	if i := strings.LastIndexAny(rest, "]>"); i >= 0 {
		rest = rest[i+1:]
	}

	return strings.ToUpper(rest)
}

// CopyToPrinter is COPY of a file to the printer device (PrinterFor's):
// the file, read by its file ID as the process (it must give R), written
// directly to the printer with its own carriage control, as VMS 7.1's
// COPY of the FORTRAN file printed (M01). The status is SS$_NORMAL, or
// why the file couldn't be read.
func (env *Environment) CopyToPrinter(device string, f rms.JobFile) uint32 {
	d, found := env.Devices.Find(device)
	if !found || env.Mounts == nil {
		return ssNoSuchDev
	}

	volume, name := jobFileDevice(f.Name)

	pf, err := env.Mounts.ReadPrintFile(env.Credentials(), volume, f.ID)
	if err != nil {
		return openStatus(err)
	}

	records := make([]symbiont.Record, len(pf.Records))
	for i, r := range pf.Records {
		records[i] = symbiont.Record{Data: r.Data, Prefix: r.Prefix, Post: r.Post, HasControlVFC: r.HasControl}
	}

	d.OpCnt += uint32(len(records))
	env.System.printDirect(d, name, symbiontControl(pf.Control), records)

	return ssNormal
}
