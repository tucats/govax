package dclcmd

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// SHOW TERMINAL (docs/planning/PHASE-150 - operators and users.md,
// Decision 10): a terminal's characteristics, from its device record, in
// the layout VMS 7.1 showed them (the probe's T01 to T04, tt143's H02):
//
//	Terminal: _TTA1:      Device_Type: VT100         Owner: ALICE
//
//	   Input:    9600     LFfill:  0      Width:  80      Parity: None
//	   Output:   9600     CRfill:  0      Page:   24
//
//	Terminal Characteristics:
//	   Interactive        Echo               Type_ahead         No Escape
//	   ...
//	   VMS Style Input
//
// Each characteristic is a bit of the TT$M_ (DEVDEPEND) or TT2$M_
// (DEVDEPEND2) characteristics, shown by its name when it is on and with
// "No" before it when it is off; a few have a name of their own for
// either state (Scope and Hardcopy). /BRIEF shows the twelve the DCL
// Dictionary's example does, under a line of speed, page, and width.
//
// govax's terminals have no line speed: every one shows 9600 (the simh
// console's 300 is an oracle difference), with no fill and no parity. A
// terminal another user's job owns shows no speeds, fills, width, page,
// or parity (the DCL Dictionary). /PERMANENT shows the permanent set
// (corevms's termchars.go), and needs LOG_IO or PHY_IO.

// TerminalShowOptions are SHOW TERMINAL's parameter and qualifiers.
type TerminalShowOptions struct {
	// Device is the terminal, "" for SYS$COMMAND.
	Device string

	// Brief is /BRIEF; Permanent is /PERMANENT.
	Brief, Permanent bool

	// Output is /OUTPUT's file, "" for SYS$OUTPUT; NoOutput is /NOOUTPUT.
	Output   string
	NoOutput bool
}

// terminalTrait is one of the characteristics SHOW TERMINAL shows: the
// bit (a TT$M_ or TT2$M_ symbol, "" for one govax's terminals never
// have), whether a clear bit is the characteristic on, and its names when
// on and when off ("" for "No" and its name).
type terminalTrait struct {
	on, off  string
	bit      string
	inverted bool
}

// terminalTraits are SHOW TERMINAL's characteristics, in its order (the
// probe's T02). Set_speed is on when TT2$M_SETSPEED, "set speed not
// allowed", is clear. DEC_CRT5 and Ansi_Color are in VMS's third set of
// characteristics, which govax's terminals don't have: they are always
// off.
var terminalTraits = []terminalTrait{
	{"Interactive", "Passall", "TT$M_PASSALL", true},
	{"Echo", "", "TT$M_NOECHO", true},
	{"Type_ahead", "", "TT$M_NOTYPEAHD", true},
	{"Escape", "", "TT$M_ESCAPE", false},
	{"Hostsync", "", "TT$M_HOSTSYNC", false},
	{"TTsync", "", "TT$M_TTSYNC", false},
	{"Lowercase", "Uppercase", "TT$M_LOWER", false},
	{"Tab", "", "TT$M_MECHTAB", false},
	{"Wrap", "", "TT$M_WRAP", false},
	{"Scope", "Hardcopy", "TT$M_SCOPE", false},
	{"Remote", "", "TT$M_REMOTE", false},
	{"Eightbit", "", "TT$M_EIGHTBIT", false},
	{"Broadcast", "", "TT$M_NOBRDCST", true},
	{"Readsync", "", "TT$M_READSYNC", false},
	{"Form", "", "TT$M_MECHFORM", false},
	{"Fulldup", "Halfdup", "TT$M_HALFDUP", true},
	{"Modem", "", "TT$M_MODEM", false},
	{"Local_echo", "", "TT2$M_LOCALECHO", false},
	{"Autobaud", "", "TT2$M_AUTOBAUD", false},
	{"Hangup", "", "TT2$M_HANGUP", false},
	{"Brdcstmbx", "", "TT2$M_BRDCSTMBX", false},
	{"DMA", "", "TT2$M_DMA", false},
	{"Altypeahd", "", "TT2$M_ALTYPEAHD", false},
	{"Set_speed", "", "TT2$M_SETSPEED", true},
	{"Commsync", "", "TT2$M_COMMSYNC", false},
	{"Line Editing", "", "TT2$M_EDITING", false},
	{"Insert editing", "Overstrike editing", "TT2$M_INSERT", false},
	{"Fallback", "", "TT2$M_FALLBACK", false},
	{"Dialup", "", "TT2$M_DIALUP", false},
	{"Secure server", "", "TT2$M_SECURE", false},
	{"Disconnect", "", "TT2$M_DISCONNECT", false},
	{"Pasthru", "", "TT2$M_PASTHRU", false},
	{"Syspassword", "", "TT2$M_SYSPWD", false},
	{"SIXEL Graphics", "", "TT2$M_SIXEL", false},
	{"Soft Characters", "", "TT2$M_DRCS", false},
	{"Printer Port", "", "TT2$M_PRINTER", false},
	{"Application keypad", "Numeric Keypad", "TT2$M_APP_KEYPAD", false},
	{"ANSI_CRT", "", "TT2$M_ANSICRT", false},
	{"Regis", "", "TT2$M_REGIS", false},
	{"Block_mode", "", "TT2$M_BLOCK", false},
	{"Advanced_video", "", "TT2$M_AVO", false},
	{"Edit_mode", "", "TT2$M_EDIT", false},
	{"DEC_CRT", "", "TT2$M_DECCRT", false},
	{"DEC_CRT2", "", "TT2$M_DECCRT2", false},
	{"DEC_CRT3", "", "TT2$M_DECCRT3", false},
	{"DEC_CRT4", "", "TT2$M_DECCRT4", false},
	{"DEC_CRT5", "", "", false},
	{"Ansi_Color", "", "", false},
}

// briefTraits are /BRIEF's characteristics, in its order (the probe's
// T01).
var briefTraits = []string{
	"Remote", "Hostsync", "TTsync", "Modem", "Broadcast", "Wrap",
	"Hangup", "Disconnect", "Insert editing", "Dialup", "Application keypad", "Line Editing",
}

// vmsStyleInput is the line that ends the full list: govax's terminals
// all read as VMS's do.
const vmsStyleInput = "VMS Style Input"

// The columns of the characteristics' list: each is this wide, the last
// on a line unpadded.
const terminalTraitColumn = 19

// showTerminalSpeed is the speed SHOW TERMINAL shows for every terminal:
// govax's lines have none.
const showTerminalSpeed = 9600

// terminalTypeNames are the names of the terminal types where two
// symbols share a code: the one SHOW TERMINAL shows.
var terminalTypeNames = map[uint32]string{}

// init makes terminalTypeNames from $TTDEF's TT$_ symbols (some of which
// only the object libraries' definition modules have), the first in
// sorted order winning a code two share but for those VMS shows by
// another name, and checks every characteristic's bit.
func init() {
	preferred := map[string]bool{"LA36": true, "VT52": true, "LA100": true}

	for _, table := range []map[string]uint32{vmsdef.Symbols, vmsdef.LibrarySymbols} {
		for name, code := range table {
			short, ok := strings.CutPrefix(name, "TT$_")
			if !ok {
				continue
			}

			if have, taken := terminalTypeNames[code]; taken && (have == short || preferred[have] || !preferred[short] && have < short) {
				continue
			}

			terminalTypeNames[code] = short
		}
	}

	for _, tr := range terminalTraits {
		if _, ok := traitBit(tr.bit); tr.bit != "" && !ok {
			panic("dclcmd: no terminal characteristic " + tr.bit)
		}
	}
}

// traitBit is the value of characteristic bit name: $TTDEF's and
// $TT2DEF's symbols, a few of which (TT2$M_COMMSYNC, TT2$M_DECCRT3, and
// TT2$M_DECCRT4) only the object libraries' definition modules have.
func traitBit(name string) (uint32, bool) {
	if v, ok := vmsdef.Symbols[name]; ok {
		return v, true
	}

	v, ok := vmsdef.LibrarySymbols[name]

	return v, ok
}

// terminalTypeName is how SHOW TERMINAL names terminal type code:
// "VT100", "VT300_Series", "Unknown".
func terminalTypeName(code uint8) string {
	name, ok := terminalTypeNames[uint32(code)]
	if !ok || code == 0 {
		return "Unknown"
	}

	if base, found := strings.CutSuffix(name, "_SERIES"); found {
		return base + "_Series"
	}

	return name
}

// traitName is how SHOW TERMINAL shows characteristic tr of settings s.
func traitName(tr terminalTrait, s corevms.TerminalSettings) string {
	on := false

	if tr.bit != "" {
		bits := s.Characteristics
		if strings.HasPrefix(tr.bit, "TT2$") {
			bits = s.Extended
		}

		bit, _ := traitBit(tr.bit)
		on = bits&bit != 0 != tr.inverted
	}

	switch {
	case on:
		return tr.on
	case tr.off != "":
		return tr.off
	}

	return "No " + tr.on
}

// traitColumns lays names out columns to a line, each line indented
// three spaces, each name but a line's last padded to the column's width.
func traitColumns(names []string, columns int) []string {
	var lines []string

	for len(names) > 0 {
		n := min(columns, len(names))

		var b strings.Builder

		b.WriteString("   ")

		for i, name := range names[:n] {
			if i < n-1 {
				fmt.Fprintf(&b, "%-*s", terminalTraitColumn, name)
			} else {
				b.WriteString(name)
			}
		}

		lines = append(lines, b.String())
		names = names[n:]
	}

	return lines
}

// terminalReport is SHOW TERMINAL's display of the terminal named name
// ("_TTA1:"), whose characteristics are s, owned by process (its user
// username), "" for none; others says the owner is another user, whose
// terminal's speeds and size aren't shown.
func terminalReport(name string, s corevms.TerminalSettings, process, username string, others, brief bool) []string {
	owner := process
	if owner == "" {
		owner = "No Owner"
	}

	lines := []string{fmt.Sprintf("Terminal: %-11s Device_Type: %-13s Owner: %s", name, terminalTypeName(s.Type), owner)}

	// A process not named for its user (one named for its terminal, a
	// second login's) is followed by its user's name (the DCL Dictionary's
	// example; the line's layout is unconfirmed).
	if process != "" && username != "" && process != username {
		lines = append(lines, "Username: "+username)
	}

	lines = append(lines, "")

	if brief {
		lines = append(lines, "Terminal Characteristics:")

		if !others {
			lines = append(lines, fmt.Sprintf("   Speed:%7d      Page:%4d          Width:%3d", showTerminalSpeed, s.Page, s.Width))
		}

		names := make([]string, 0, len(briefTraits))

		for _, want := range briefTraits {
			for _, tr := range terminalTraits {
				if tr.on == want {
					names = append(names, traitName(tr, s))
				}
			}
		}

		return append(lines, traitColumns(names, 3)...)
	}

	if !others {
		lines = append(lines,
			fmt.Sprintf("   Input:%8d     LFfill:%3d      Width:%4d      Parity: None", showTerminalSpeed, 0, s.Width),
			fmt.Sprintf("   Output:%7d     CRfill:%3d      Page:%5d      ", showTerminalSpeed, 0, s.Page),
			"")
	}

	lines = append(lines, "Terminal Characteristics:")

	names := make([]string, 0, len(terminalTraits)+1)
	for _, tr := range terminalTraits {
		names = append(names, traitName(tr, s))
	}

	return append(lines, traitColumns(append(names, vmsStyleInput), 4)...)
}

// ShowTerminal is SHOW TERMINAL: the characteristics of the terminal
// opts.Device names (SYS$COMMAND's by default), current or, with
// /PERMANENT, permanent. A device that isn't a terminal is
// %SYSTEM-F-IVDEVNAM (a batch job's SYS$COMMAND among them), one that
// doesn't exist %SYSTEM-W-NOSUCHDEV, as VMS 7.1 said (the probe's T03).
func (c *Context) ShowTerminal(opts TerminalShowOptions) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	device := opts.Device
	if device == "" {
		device = "SYS$COMMAND"
	}

	s, st := c.RTL.TerminalSettings(device)
	if st != 0 {
		return statusFailure(st)
	}

	if opts.Permanent {
		if st := c.RTL.CommandPrivilege("SHOW TERMINAL/PERMANENT"); st != 0 {
			return statusFailure(st)
		}

		s, _ = c.RTL.PermanentTerminalSettings(device)
	}

	process, username := c.RTL.TerminalOwner(device)
	others := username != "" && username != strings.TrimSpace(c.RTL.Process.Username)

	lines := terminalReport("_"+s.Device, s, process, username, others, opts.Brief)

	switch {
	case opts.NoOutput:
		return nil
	case opts.Output != "":
		return c.writeShowListing(opts.Output, lines)
	}

	for _, line := range lines {
		c.Printf("%s\n", line)
	}

	return nil
}
