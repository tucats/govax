package machine

import (
	"fmt"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/registers"
)

// SHOW CALLS as the VMS debugger shows it (docs/planning/PHASE-41 - symbolic
// disassembly.md, subtask 12, Decision 6): one row per call frame, naming the
// module, routine, and line each frame's PC is in, from the loaded images'
// debug symbol tables. The probe's sessions (testdata/dbg/vax/*.dlg) show the
// layout:
//
//	 module name     routine name      line                rel PC           abs PC
//	*FAILSUB         SUB2                12               00000005         0000021C
//	*FAILSUB         SUB1                 7               0000000A         00000216
//	*FAILMAIN        FAILMAIN            14               00000009         00000209
//
// The "*" says the module's symbols are loaded (the debugger's SET
// MODULE); govax loads every module's, so it's always there.

// debugCallsHeading is the debugger's SHOW CALLS heading.
const debugCallsHeading = " module name     routine name      line                rel PC           abs PC"

// maxDebugFrames bounds the frames a SHOW CALLS with no count follows,
// should a corrupt stack link its frames into a loop (govax's choice).
const maxDebugFrames = 1000

// callRow is one frame's row of the debugger's SHOW CALLS.
type callRow struct {
	module, routine string
	line            int // 0 when the module has no line table
	rel             uint32
	hasRoutine      bool
	pc              uint32
	fp              uint32 // the frame this level's routine built

	// share says the row names the frame by its image alone (SHARE$name),
	// an image whose symbols aren't set (libsymbols.go): no "*", and a rel
	// PC of 0 unless the current library's routine is named.
	share bool
}

// String lays the row out as the debugger does: the module in 16
// columns after the "*", the routine in 17, the line right-justified in
// 5 (blank without one), then the PC relative to the routine and the
// absolute PC. A name too long for its column pushes the rest along
// (unconfirmed: no probe name was that long), and with no routine the
// routine and relative PC are blank (unconfirmed too).
func (r callRow) String() string {
	line := ""
	if r.line != 0 {
		line = fmt.Sprintf("%d", r.line)
	}

	rel := "        "

	switch {
	case r.hasRoutine:
		rel = fmt.Sprintf("%08X", r.rel)
	case r.share:
		rel = "00000000"
	}

	set := "*"
	if r.share {
		set = " "
	}

	return fmt.Sprintf("%s%-16s%-17s%5s%15s%s%9s%08X", set, r.module, r.routine, line, "", rel, "", r.pc)
}

// debugCallRow is the row for a frame executing at pc, or false when no
// module of a loaded image's debug symbol table holds pc. A caller's pc
// is its frame's return address, the instruction after the CALLS or
// CALLG: its line is the call's, found from pc-1, while the relative PC
// is the return address's (FAILSUB SUB1's line 7 at 00000216, which is
// line 8's first byte).
//
// In a debugger session, a frame in an image whose symbols aren't set is
// a row naming the image alone, SHARE$name (libsymbols.go): a run-time
// library's, and after SET IMAGE names a library, the main image's.
func (m *Machine) debugCallRow(pc uint32, caller bool) (callRow, bool) {
	icb := m.imageAt(pc)

	p := m.debugImageAt(pc)
	if p == nil || (icb != nil && !m.imageSet(icb)) {
		return m.shareCallRow(icb, pc)
	}

	mod, ok := p.ModuleAt(pc)
	if !ok {
		return callRow{}, false
	}

	row := callRow{module: mod.Name, pc: pc}

	if r := mod.RoutineAt(pc); r != nil {
		row.routine, row.rel, row.hasRoutine = r.Name, pc-r.Address, true
	}

	at := pc
	if caller {
		at--
	}

	if l, ok := mod.LineAt(at); ok {
		row.line = l.Line
	}

	return row, true
}

// shareCallRow is the row of a frame at pc in icb, an image whose
// symbols aren't set: SHARE$name, and the current library's routine
// whose vector entry holds pc, if any. There is none outside a debugger
// session, or outside every image.
func (m *Machine) shareCallRow(icb *ICB, pc uint32) (callRow, bool) {
	if _, told := m.currentImageName(); !told || icb == nil {
		return callRow{}, false
	}

	row := callRow{module: "SHARE$" + imageDisplayName(icb.File), pc: pc, share: true}

	if name, rel, ok := m.libraryRoutineAt(icb, pc); ok {
		row.routine, row.rel, row.hasRoutine = name, rel, true
	}

	return row, true
}

// debugFrames walks the call frames as SHOW CALLS and SHOW SCOPE do: a
// row for the PC, then one for the saved PC of each frame before it,
// following the saved FPs from the current FP, for as long as that PC is
// in a module of a loaded image's debug symbol table. ok is false when
// the PC itself isn't in one. count bounds the rows; 0 is every frame.
//
// With through, a frame whose saved PC is in no module is a row of its
// own (no module, no routine) when a frame further out is in one: VMS
// 7.1's scopes went on past a saved PC changed to 005001D0, scope 1 then
// named by its number and scope 2 the REC beyond it (testdata/dbg113's
// DBG113S). The frames past the last known one, the image activator's,
// are never rows.
func (m *Machine) debugFrames(count uint32) (rows []callRow, ok bool, err error) {
	return m.walkFrames(count, false)
}

// walkFrames is debugFrames, with through as above.
func (m *Machine) walkFrames(count uint32, through bool) (rows []callRow, ok bool, err error) {
	return m.walkFramesFrom(m.CPU.GPR(registers.PC), m.CPU.GPR(registers.FP), count, through)
}

// walkFramesFrom is walkFrames for a program that is executing at pc
// with fp as its frame pointer: the running one's, or one that is
// stopped beneath a routine the debugger's CALL command called.
func (m *Machine) walkFramesFrom(pc, fp uint32, count uint32, through bool) (rows []callRow, ok bool, err error) {
	row, ok := m.debugCallRow(pc, false)
	if !ok {
		return nil, false, nil
	}

	if count == 0 {
		count = maxDebugFrames
	}

	row.fp = fp

	rows = append(rows, row)

	for n := uint32(1); n < count && fp != 0 && fp != cpu.SentinelReturn; n++ {
		savedFP, err := m.Mem.LoadLongword(m.CPU, fp+12)
		if err != nil {
			return rows, true, err
		}

		savedPC, err := m.Mem.LoadLongword(m.CPU, fp+16)
		if err != nil {
			return rows, true, err
		}

		row, ok := m.debugCallRow(savedPC, true)
		if !ok {
			if !through || !m.knownFurtherOut(savedFP, fp) {
				break
			}

			row = callRow{pc: savedPC}
		}

		row.fp = savedFP
		rows = append(rows, row)

		// The stack grows down, so a caller's frame is above its
		// callee's: anything else is a broken chain.
		if savedFP <= fp {
			break
		}

		fp = savedFP
	}

	return rows, true, nil
}

// knownFurtherOut reports whether a frame out from the one at fp (inside
// the one at inner) has a saved PC in a module of the debug symbols.
func (m *Machine) knownFurtherOut(fp, inner uint32) bool {
	for n := 0; n < maxDebugFrames && fp > inner && fp != cpu.SentinelReturn; n++ {
		savedFP, err := m.Mem.LoadLongword(m.CPU, fp+12)
		if err != nil {
			return false
		}

		savedPC, err := m.Mem.LoadLongword(m.CPU, fp+16)
		if err != nil {
			return false
		}

		if _, ok := m.debugCallRow(savedPC, true); ok {
			return true
		}

		fp, inner = savedFP, fp
	}

	return false
}

// showDebugCalls prints SHOW CALLS as the debugger does, when the PC is
// in a module of a loaded image's debug symbol table, and reports false
// (printing nothing) when it isn't, for the console's own frame dump.
//
// The first row is the PC's; each further row is the saved PC of the
// frame before it, following the saved FPs from the current FP, as long
// as that PC is in such a module too. So, as in the debugger's sessions,
// the frames of the code that called the image (VMS's image activator,
// govax's IMAGE$INIT driver and console) aren't shown, and a JSB
// subroutine, which builds no frame, is shown by its frame's routine
// (LOCALR at DBGDIS's JSBRTN, though START called it). count bounds the
// rows; 0 is every frame.
func (m *Machine) showDebugCalls(count uint32) (bool, error) {
	rows, ok, err := m.debugFrames(count)
	if !ok {
		return false, nil
	}

	m.Printf("%s\n", debugCallsHeading)

	for _, row := range rows {
		m.Printf("%s\n", row)
	}

	return true, err
}

// ShowCallsFrom displays the rows of the debugger's SHOW CALLS, with no
// heading, for a program that is stopped at pc with fp as its frame
// pointer: the one beneath a routine that the debugger's CALL command
// called, which SHOW CALLS lists after that routine's own frames. It
// displays nothing when pc is in no module of the debug symbols.
func (m *Machine) ShowCallsFrom(pc, fp uint32) error {
	rows, _, err := m.walkFramesFrom(pc, fp, 0, false)

	for _, row := range rows {
		m.Printf("%s\n", row)
	}

	return err
}
