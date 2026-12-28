package corevms

import (
	"strings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/registers"
)

// A terminal's characteristics as DCL's SET TERMINAL reads and changes them
// (docs/planning/PHASE-94 - privileges.md, subtask 6). VMS's SET TERMINAL
// is a program that senses the terminal's characteristics, changes the
// ones its qualifiers name, and sets them again: with IO$_SETMODE, which
// needs no privilege, or with /PERMANENT IO$_SETCHAR, which needs LOG_IO
// or PHY_IO. DCL's SET TERMINAL is Go code, so it comes here, where the
// same rule as the terminal driver's IO$_SETCHAR (ttdriver.go) is asked,
// from supervisor mode, DCL's.

// TerminalSettings are a terminal's characteristics, as IO$_SENSEMODE
// returns them (ttdriver.go's opening comment has the layout).
type TerminalSettings struct {
	// Device is the terminal's name, as SET TERMINAL's messages show it:
	// "TTA0:".
	Device string

	// Type is the terminal type, a DT$_ or TT$_ code (TT$_VT100).
	Type uint8

	// Width is the page width, Page the page length.
	Width uint16
	Page  uint8

	// Characteristics are the TT$M_ bits (DEVDEPEND's low three bytes),
	// Extended the TT2$M_ bits (DEVDEPND2).
	Characteristics uint32
	Extended        uint32
}

// TerminalSettings returns the current characteristics of the terminal
// device names (a device or a logical name for one, as $ASSIGN takes it).
// The status is 0, the name's translation status, SS$_NOSUCHDEV for no
// such device, or SS$_IVDEVNAM for a device that isn't a terminal (the
// probe's T03, for SHOW TERMINAL of a disk).
func (env *Environment) TerminalSettings(device string) (TerminalSettings, uint32) {
	d, st := env.terminalDevice(device)
	if st != 0 {
		return TerminalSettings{}, st
	}

	return settingsOf(d, currentChars(d)), 0
}

// PermanentTerminalSettings returns the permanent characteristics of the
// terminal device names (termchars.go), as TerminalSettings returns the
// current ones. Reading them needs no privilege here; SHOW
// TERMINAL/PERMANENT asks for LOG_IO or PHY_IO itself (CommandPrivilege),
// by IO$_SETCHAR's rule (the DCL Dictionary).
func (env *Environment) PermanentTerminalSettings(device string) (TerminalSettings, uint32) {
	d, st := env.terminalDevice(device)
	if st != 0 {
		return TerminalSettings{}, st
	}

	return settingsOf(d, permanentChars(d)), 0
}

// settingsOf is set c of d's characteristics as TerminalSettings.
func settingsOf(d *iodev.Device, c iodev.TerminalChars) TerminalSettings {
	return TerminalSettings{
		Device:          d.Name + ":",
		Type:            uint8(c.Type),
		Width:           uint16(c.BufSize),
		Page:            uint8(c.Depend >> 24),
		Characteristics: c.Depend & 0xFFFFFF,
		Extended:        c.Depend2,
	}
}

// chars is s as a set of characteristics, as a device record keeps them.
func (s TerminalSettings) chars() iodev.TerminalChars {
	return iodev.TerminalChars{
		Type:    uint32(s.Type),
		BufSize: uint32(s.Width),
		Depend:  s.Characteristics&0xFFFFFF | uint32(s.Page)<<24,
		Depend2: s.Extended,
	}
}

// TerminalInquiry is SET TERMINAL/INQUIRE's question to the terminal
// device names (termchars.go's opening comment): its line's window size,
// columns by rows. ok is false when there is no answer: a name that isn't
// a terminal's (its status), a terminal no line is connected to, or a
// line that reports no size.
func (env *Environment) TerminalInquiry(device string) (columns, rows int, ok bool, status uint32) {
	d, st := env.terminalDevice(device)
	if st != 0 {
		return 0, 0, false, st
	}

	t := env.System.Terminal(d.Name)
	if t == nil || t.line == nil {
		return 0, 0, false, 0
	}

	columns, rows = boundSize(t.line.Size())
	if columns <= 0 || rows <= 0 {
		return 0, 0, false, 0
	}

	return columns, rows, true, 0
}

// Inquired lays a terminal inquiry's answer, columns by rows, over s: a
// VT100 that size, with Scope and a VT100's display characteristics, as
// a login's inquiry does (termchars.go).
func (s *TerminalSettings) Inquired(columns, rows int) {
	c := inquiredChars(s.chars(), columns, rows)

	s.Type = uint8(c.Type)
	s.Width = uint16(c.BufSize)
	s.Page = uint8(c.Depend >> 24)
	s.Characteristics = c.Depend & 0xFFFFFF
	s.Extended = c.Depend2
}

// SetTerminalSettings sets the current characteristics of the terminal
// s.Device names to s's, as IO$_SETMODE would, or with permanent its
// permanent ones alone: that needs LOG_IO or PHY_IO (SS$_NOPRIV, nothing
// changed). SET TERMINAL/PERMANENT sets the permanent set, then the
// current set from it (dclcmd's SetTerminal). The status is 0,
// TerminalSettings' for the name, or the privilege's.
//
// Whether VMS 7.1's SET TERMINAL/PERMANENT changed the current
// characteristics before IO$_SETCHAR refused it is unconfirmed: govax
// changes nothing.
func (env *Environment) SetTerminalSettings(s TerminalSettings, permanent bool) uint32 {
	d, st := env.terminalDevice(s.Device)
	if st != 0 {
		return st
	}

	if permanent {
		if st := env.requirePrivilegeAt(ruleTerminalSetChar, registers.Supervisor); st != 0 {
			return st
		}
	}

	c := s.chars()

	if permanent {
		setPermanentChars(d, c)

		return 0
	}

	keepPermanent(d)
	setCurrentChars(d, c)

	return 0
}

// TerminalOwner names the owner of the terminal device names, as SHOW
// TERMINAL shows it: the process at the head of the job whose terminal it
// is (its master), by its process name and its username; both "" for a
// terminal no job owns, or a name that isn't a terminal's.
func (env *Environment) TerminalOwner(device string) (process, username string) {
	d, st := env.terminalDevice(device)
	if st != 0 {
		return "", ""
	}

	t := env.System.Terminal(d.Name)
	if t == nil || t.owner == nil {
		return "", ""
	}

	master, found := env.System.FindProcess(t.owner.MasterPID)
	if !found || master.Deleted {
		return "", ""
	}

	return master.Process.Name, strings.TrimSpace(master.Process.Username)
}

// terminalDevice is the terminal device names, or the status that says
// why there's none: TerminalSettings has them.
func (env *Environment) terminalDevice(device string) (*iodev.Device, uint32) {
	physical, st := env.deviceName(device)
	if st != 0 {
		return nil, st
	}

	d, found := env.Devices.Find(physical)
	if !found {
		return nil, ssNoSuchDev
	}

	if d.DevClass != iodev.DeviceClassTT {
		return nil, ssIvDevNam
	}

	return d, 0
}
