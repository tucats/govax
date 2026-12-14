package dclcmd

import (
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// SET TERMINAL (docs/planning/PHASE-94 - privileges.md, subtask 6): a
// terminal's characteristics changed, the ones its qualifiers name, the
// rest left as they are. /PERMANENT changes the permanent characteristics,
// with the current ones, which needs LOG_IO or PHY_IO, as the terminal
// driver's IO$_SETCHAR does; without the privilege nothing changes, and
// SET says so as VMS 7.1 did (testdata/priv94/vax's TERMINAL sections):
//
//	%SET-W-NOTSET, error modifying OPA0:
//	-SYSTEM-F-NOPRIV, insufficient privilege or object protection violation
//
// A driven terminal, which govax is the terminal driver for, obeys them
// (corevms's termchars.go): the single-user console at a host terminal is
// one (Phase 152). The console read a line at a time (input that isn't a
// terminal) has characteristics only programs read (IO$_SENSEMODE,
// F$GETDVI, SHOW DEVICE/FULL). SET TERMINAL then sends a VT100 the modes
// VMS's did (sendTerminalModes).

// TerminalOptions are SET TERMINAL's parameter and qualifiers.
type TerminalOptions struct {
	// Device is the terminal, "" for SYS$COMMAND.
	Device string

	// Width and Page are /WIDTH and /PAGE, nil when not given.
	Width, Page *int

	// DeviceType is /DEVICE_TYPE's terminal type ("VT100"), "" for none.
	DeviceType string

	// Inquire is /INQUIRE: the terminal is asked its type and size, and
	// InquireOld is /INQUIRE=OLD, which takes 80 by 24 for the size.
	Inquire, InquireOld bool

	// Permanent is /PERMANENT.
	Permanent bool

	// Switches are the characteristics' qualifiers given, by qualifier
	// name, true to set the characteristic and false (NO) to clear it.
	Switches map[string]bool
}

// TerminalSwitch is one of SET TERMINAL's characteristics' qualifiers: the
// TT$M_ (or TT2$M_) bit it sets, and whether it sets the bit's opposite
// (/ECHO clears TT$M_NOECHO; /UPPERCASE clears TT$M_LOWER).
type TerminalSwitch struct {
	Qualifier string
	Bit       string
	Inverted  bool
}

// TerminalSwitches are SET TERMINAL's characteristics' qualifiers, each a
// bit of the terminal's characteristics, as the DCL Dictionary describes
// them. UPPERCASE, HARDCOPY, and OVERSTRIKE are the opposites of
// LOWERCASE, SCOPE, and INSERT, and take no NO. The grammar's qualifiers are these (TestTerminalSwitches).
var TerminalSwitches = []TerminalSwitch{
	{"ADVANCED_VIDEO", "TT2$M_AVO", false},
	{"ALTYPEAHD", "TT2$M_ALTYPEAHD", false},
	{"ANSI_CRT", "TT2$M_ANSICRT", false},
	{"APPLICATION_KEYPAD", "TT2$M_APP_KEYPAD", false},
	{"BLOCK_MODE", "TT2$M_BLOCK", false},
	{"BRDCSTMBX", "TT2$M_BRDCSTMBX", false},
	{"BROADCAST", "TT$M_NOBRDCST", true},
	{"DEC_CRT", "TT2$M_DECCRT", false},
	{"DEC_CRT2", "TT2$M_DECCRT2", false},
	{"DISCONNECT", "TT2$M_DISCONNECT", false},
	{"DMA", "TT2$M_DMA", false},
	{"ECHO", "TT$M_NOECHO", true},
	{"EDIT_MODE", "TT2$M_EDIT", false},
	{"EIGHT_BIT", "TT$M_EIGHTBIT", false},
	{"ESCAPE", "TT$M_ESCAPE", false},
	{"FORM", "TT$M_MECHFORM", false},
	{"HANGUP", "TT2$M_HANGUP", false},
	{"HARDCOPY", "TT$M_SCOPE", true},
	{"HOSTSYNC", "TT$M_HOSTSYNC", false},
	{"INSERT", "TT2$M_INSERT", false},
	{"LINE_EDITING", "TT2$M_EDITING", false},
	{"LOCAL_ECHO", "TT2$M_LOCALECHO", false},
	{"LOWERCASE", "TT$M_LOWER", false},
	{"MODEM", "TT$M_MODEM", false},
	{"OVERSTRIKE", "TT2$M_INSERT", true},
	{"PASTHRU", "TT2$M_PASTHRU", false},
	{"PRINTER_PORT", "TT2$M_PRINTER", false},
	{"READSYNC", "TT$M_READSYNC", false},
	{"REGIS", "TT2$M_REGIS", false},
	{"SCOPE", "TT$M_SCOPE", false},
	{"SIXEL_GRAPHICS", "TT2$M_SIXEL", false},
	{"TAB", "TT$M_MECHTAB", false},
	{"TTSYNC", "TT$M_TTSYNC", false},
	{"TYPE_AHEAD", "TT$M_NOTYPEAHD", true},
	{"UPPERCASE", "TT$M_LOWER", true},
	{"WRAP", "TT$M_WRAP", false},
}

// setNotSet is SET's NOTSET condition, "error modifying !AS", its own
// message 17 (VMS 7.1's %X1077808A, an error after SET FILE/OWNER_UIC:
// testdata/dq164), a warning after SET TERMINAL (that severity
// unconfirmed: the probe's logs show the message, not its value).
var setNotSet = setStatus("", 17, 0)

// SetTerminal is SET TERMINAL: the terminal's characteristics, as opts
// change them. /INQUIRE asks the terminal what it is (corevms's
// termchars.go): a VT100, with its window's size as its width and page
// length (80 by 24 with /INQUIRE=OLD), as the DCL Dictionary says VMS
// V6.2 and later read the screen's size. A terminal that gives no answer
// (a batch job's, a script's) is left as it was, without a message. With /PERMANENT the qualifiers change the permanent set,
// and the current set becomes the permanent one, as VMS V7.1's SET
// TERMINAL/PERMANENT/WIDTH=100 made the console's current
// characteristics its permanent LA36's, width 100 (testdata/mu151, case
// O09); the next login's terminal inquiry sets the current type and size
// again, leaving the permanent set as it is. A device that isn't a
// terminal, or a /PERMANENT change without LOG_IO or PHY_IO, is
// %SET-W-NOTSET with the status on the next line, and nothing is changed.
func (c *Context) SetTerminal(opts TerminalOptions) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	device := opts.Device
	if device == "" {
		device = "SYS$COMMAND"
	}

	s, st := c.RTL.TerminalSettings(device)
	if st != 0 {
		return notSet(strings.ToUpper(strings.TrimSuffix(device, ":"))+":", st)
	}

	// /INQUIRE's answer, if the terminal gives one, comes before the
	// qualifiers given with it, which change it (govax's order,
	// unconfirmed).
	columns, rows, answered := 0, 0, false
	if opts.Inquire {
		columns, rows, answered, _ = c.RTL.TerminalInquiry(device)
		if opts.InquireOld {
			columns, rows = 80, 24
		}
	}

	if answered {
		s.Inquired(columns, rows)
	}

	if err := opts.apply(&s); err != nil {
		return err
	}

	if opts.Permanent {
		p, _ := c.RTL.PermanentTerminalSettings(device)
		if answered {
			p.Inquired(columns, rows)
		}

		_ = opts.apply(&p)

		if st := c.RTL.SetTerminalSettings(p, true); st != 0 {
			return notSet(s.Device, st)
		}

		p.Device = s.Device
		s = p
	}

	if st := c.RTL.SetTerminalSettings(s, false); st != 0 {
		return notSet(s.Device, st)
	}

	c.sendTerminalModes(opts, s)

	return nil
}

// sendTerminalModes sends the terminal the escape sequences VMS 7.1's SET
// TERMINAL sent a VT100 after changing it, unformatted, before DCL's
// prompt (testdata/xch178, edt166, edt168, edt172; docs/planning/
// PHASE-178 - running probes.md, subtask 3): with /WIDTH, <ESC>[?3h (132
// columns) for a width over 80 and <ESC>[?3l (80 columns) for one of 80 or
// less, whether or not the width changed; then always <ESC>> (the keypad
// numeric), /PAGE or /NOFORM alone included. A terminal that isn't a
// VT100 or a later DEC CRT after the change gets none: not after
// /DEVICE_TYPE=LA36 (edt168), nor the console after /PERMANENT made its
// current characteristics its permanent LA36's (testdata/mu151, O09). <ESC>= for one set /APPLICATION_KEYPAD is govax's choice
// (unconfirmed: no probe set it), as is sending nothing to a terminal
// SET TERMINAL names that isn't the command's own. The sequences go to
// every terminal govax drives, the single-user console's host terminal
// included (a terminal emulator may then switch to 132 columns, as EDT's
// SET SCREEN 132 has it do), and to none it doesn't (a batch job's
// SYS$COMMAND isn't a terminal).
func (c *Context) sendTerminalModes(opts TerminalOptions, s corevms.TerminalSettings) {
	io := c.CommandIO
	if io == nil || io.WriteTerminalRaw == nil || io.KeyReads == nil || !io.KeyReads() {
		return
	}

	if own, st := c.RTL.TerminalSettings("SYS$COMMAND"); st != 0 || own.Device != s.Device {
		return
	}

	// A VT100 or a later DEC CRT: the types from TT$_VT100 on ($TTDEF's
	// LA and VT52 types are below it).
	crt := vmsdef.Symbols["TT2$M_ANSICRT"] | vmsdef.Symbols["TT2$M_DECCRT"]
	if uint32(s.Type) < vmsdef.Symbols["TT$_VT100"] || s.Extended&crt == 0 {
		return
	}

	var seq strings.Builder

	if opts.Width != nil {
		if *opts.Width > 80 {
			seq.WriteString("\x1b[?3h")
		} else {
			seq.WriteString("\x1b[?3l")
		}
	}

	if s.Extended&vmsdef.Symbols["TT2$M_APP_KEYPAD"] != 0 {
		seq.WriteString("\x1b=")
	} else {
		seq.WriteString("\x1b>")
	}

	io.WriteTerminalRaw(seq.String())
}

// apply changes s as opts' qualifiers say. A width or page out of range,
// or a type VMS hasn't, is an error, and s is then partly changed.
func (opts TerminalOptions) apply(s *corevms.TerminalSettings) error {
	// The type comes first: its defaults are changed by the qualifiers
	// given with it.
	if opts.DeviceType != "" {
		name := strings.ToUpper(opts.DeviceType)

		code, ok := vmsdef.Symbols["TT$_"+name]
		if !ok {
			return vmserrors.NewSegment(vmserrors.CLI_IVKEYW, name)
		}

		s.Type = uint8(code)

		if vt100Series[name] {
			s.Width, s.Page = 80, 24

			for _, sw := range TerminalSwitches {
				if on, listed := vt100Defaults[sw.Qualifier]; listed {
					sw.set(s, on)
				}
			}
		}
	}

	if opts.Width != nil {
		if *opts.Width < 1 || *opts.Width > 511 {
			return vmserrors.NewSegment(vmserrors.CLI_IVVALU, "WIDTH")
		}

		s.Width = uint16(*opts.Width)
	}

	if opts.Page != nil {
		if *opts.Page < 0 || *opts.Page > 255 {
			return vmserrors.NewSegment(vmserrors.CLI_IVVALU, "PAGE")
		}

		s.Page = uint8(*opts.Page)
	}

	for _, sw := range TerminalSwitches {
		if on, given := opts.Switches[sw.Qualifier]; given {
			sw.set(s, on)
		}
	}

	return nil
}

// set sets sw's characteristic in s (on) or clears it.
func (sw TerminalSwitch) set(s *corevms.TerminalSettings, on bool) {
	bits := &s.Characteristics
	if strings.HasPrefix(sw.Bit, "TT2$") {
		bits = &s.Extended
	}

	if on != sw.Inverted {
		*bits |= vmsdef.Symbols[sw.Bit]
	} else {
		*bits &^= vmsdef.Symbols[sw.Bit]
	}
}

// vt100Series are the terminal types /DEVICE_TYPE gives the VT100's
// default characteristics: the DCL Dictionary lists them for "the VT100-,
// VT102-, and VT125-series terminals" (SET TERMINAL's /DEVICE_TYPE). For
// the other types /DEVICE_TYPE sets the type alone (unconfirmed;
// DEVIATIONS.md).
var vt100Series = map[string]bool{
	"VT100": true, "VT101": true, "VT102": true, "VT105": true, "VT125": true, "VT131": true, "VT132": true,
}

// vt100Defaults are the VT100 series' default characteristics, as SET
// TERMINAL's qualifiers: the DCL Dictionary's list (with its /PAGE=24 and
// /WIDTH=80; its speed, fill, parity, /AUTOBAUD, and /FULLDUP aren't
// qualifiers govax's SET TERMINAL takes), and DEC_CRT on, DEC_CRT2 and
// EDIT_MODE off, as VMS 7.1 showed them after SET
// TERMINAL/DEVICE_TYPE=VT100 (the opr150 probe's T01, tt143's H02).
var vt100Defaults = map[string]bool{
	"ADVANCED_VIDEO": true, "ALTYPEAHD": false, "ANSI_CRT": true, "BLOCK_MODE": false,
	"BRDCSTMBX": false, "BROADCAST": true, "DEC_CRT": true, "DEC_CRT2": false,
	"DMA": false, "ECHO": true, "EDIT_MODE": false, "EIGHT_BIT": false,
	"ESCAPE": false, "FORM": false, "HOSTSYNC": false, "LOWERCASE": true,
	"PASTHRU": false, "READSYNC": false, "TAB": true, "TTSYNC": true,
	"TYPE_AHEAD": true, "WRAP": true,
}

// notSet is SET's NOTSET message for device, with status's on the line
// under it, shown as the command's failure.
func notSet(device string, status uint32) error {
	text := "SET-W-NOTSET, error modifying " + device + "\n" + ConditionLine(status)

	return vmserrors.ConditionError{Status: setNotSet, Text: text}
}

// init checks that every switch names a bit $TTDEF has.
func init() {
	for _, sw := range TerminalSwitches {
		if _, ok := vmsdef.Symbols[sw.Bit]; !ok {
			panic("dclcmd: no terminal characteristic " + sw.Bit)
		}
	}
}
