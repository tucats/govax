package dclcmd

import (
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// SET BROADCAST and SHOW BROADCAST (docs/planning/PHASE-150 - operators
// and users.md, Decision 5): the classes of broadcast message the
// terminal shows. Each broadcast has a class (GENERAL for REPLY's, QUEUE
// for a batch job's notice, DCL for Ctrl/T's status line, OPCOM for the
// operator's messages, ...); SET BROADCAST=NOMAIL keeps MAIL's from the
// terminal, SET BROADCAST=ALL lets every class through again. The
// classes belong to the terminal and last until its session ends.
//
// SYS$COMMAND must be a terminal: in a batch job both commands fail, as
// VMS 7.1's did (the probe's B12):
//
//	%SET-W-READERR, error reading broadcast classes
//	-SET-W-NOTTERM, input device is not a terminal

// SetBroadcast is SET BROADCAST=(class[,...]): each class enabled, or,
// with NO before it, disabled; ALL enables every class and NONE disables
// them all, and neither takes NO (CLI$_NOTNEG, as VMS 7.1 refused the
// manual's example, "(NOALL,USER1)"). A keyword may be shortened to any
// part of it that is unique. Nothing changes unless every keyword is
// good.
func (c *Context) SetBroadcast(keywords []string) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	// SET BROADCAST=(A,B) reaches here as one item, "(A,B)", as SET
	// CONTROL's list does.
	var words []string

	for _, item := range keywords {
		for _, w := range strings.Split(strings.Trim(item, "()"), ",") {
			if w = strings.TrimSpace(w); w != "" {
				words = append(words, w)
			}
		}
	}

	if len(words) == 0 {
		return vmserrors.New(vmserrors.CLI_VALREQ)
	}

	disabled, _, ok := c.RTL.BroadcastSettings()
	if !ok {
		return notTerminal("SET", setFacility)
	}

	type change struct {
		name    string
		negated bool
	}

	var changes []change

	for _, word := range words {
		name, negated, err := broadcastKeyword(word)
		if err != nil {
			return err
		}

		changes = append(changes, change{name, negated})
	}

	for _, ch := range changes {
		switch name, negated := ch.name, ch.negated; name {
		case "ALL":
			disabled = 0
		case "NONE":
			disabled = corevms.AllBroadcastClasses
		default:
			bit := uint64(1) << broadcastClassOf(name)
			if negated {
				disabled |= bit
			} else {
				disabled &^= bit
			}
		}
	}

	c.RTL.SetBroadcastDisabled(disabled)

	return nil
}

// ShowBroadcast is SHOW BROADCAST: the classes disabled at the terminal,
// in the probe's words (not the manual's), and a note if the terminal is
// set NOBROADCAST.
func (c *Context) ShowBroadcast() error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	disabled, noBroadcast, ok := c.RTL.BroadcastSettings()
	if !ok {
		return notTerminal("SHOW", showFacility)
	}

	switch disabled {
	case 0:
		c.Printf("Broadcasts are enabled for all classes\n")
	case corevms.AllBroadcastClasses:
		c.Printf("Broadcasts are disabled for all classes\n")
	default:
		c.Printf("Broadcasts are currently disabled for:\n")

		for _, bc := range corevms.BroadcastClasses {
			if disabled&(1<<bc.Class) != 0 {
				c.Printf("    %s\n", bc.Name)
			}
		}
	}

	if noBroadcast {
		c.Printf("Terminal is set \"No Broadcast\"; no broadcast messages will be displayed.\n")
	}

	return nil
}

// notTerminal is the facility's READERR and NOTTERM, a warning: the
// broadcast classes can't be read because SYS$COMMAND isn't a terminal.
func notTerminal(facility string, number uint32) error {
	status := number<<16 | vmsdef.LibrarySymbols["SHR$_READERR"]&^7

	return vmserrors.ConditionError{
		Status: status,
		Text: facility + "-W-READERR, error reading broadcast classes\n-" +
			facility + "-W-NOTTERM, input device is not a terminal",
	}
}

// broadcastKeyword is word, one of SET BROADCAST's keywords, as the
// keyword it names in full and whether NO came before it.
func broadcastKeyword(word string) (name string, negated bool, err error) {
	w := strings.ToUpper(strings.TrimSpace(word))

	if name, ok := matchBroadcastKeyword(w); ok {
		return name, false, nil
	}

	if rest, cut := strings.CutPrefix(w, "NO"); cut {
		if name, ok := matchBroadcastKeyword(rest); ok {
			if name == "ALL" || name == "NONE" {
				return "", false, vmserrors.NewSegment(vmserrors.CLI_NOTNEG, w)
			}

			return name, true, nil
		}
	}

	return "", false, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, w)
}

// matchBroadcastKeyword is the keyword w names: one it is, or the one it
// begins uniquely.
func matchBroadcastKeyword(w string) (string, bool) {
	if w == "" {
		return "", false
	}

	names := []string{"ALL", "NONE"}
	for _, bc := range corevms.BroadcastClasses {
		names = append(names, bc.Name)
	}

	found := ""

	for _, name := range names {
		if name == w {
			return name, true
		}

		if strings.HasPrefix(name, w) {
			if found != "" {
				return "", false
			}

			found = name
		}
	}

	return found, found != ""
}

// broadcastClassOf is the BRK$C_ value of the class called name.
func broadcastClassOf(name string) uint32 {
	for _, bc := range corevms.BroadcastClasses {
		if bc.Name == name {
			return bc.Class
		}
	}

	return 0
}
