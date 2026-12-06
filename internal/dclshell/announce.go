package dclshell

import (
	"strings"
	"time"

	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/rms"
)

// The announcement for a multiuser system's SSH listener
// (docs/planning/PHASE-147 - SSH.md, Decision 6; corevms's announce.go).
//
// The system loop looks at SYS$ANNOUNCE, in the system table, at most
// once a second. When its
// translation has changed since the last look, the loop takes its text
// again: the value itself, or, for a value beginning with @, the lines of
// the file it names, read as process 1. The file is read only when the
// name's value changes; a change to the file alone is seen when the name
// is defined again.

// announceName is the logical name whose value is the announcement.
const announceName = "SYS$ANNOUNCE"

// announceInterval is how often the loop looks at SYS$ANNOUNCE.
const announceInterval = time.Second

// announceState is what the loop's last look at SYS$ANNOUNCE found.
type announceState struct {
	looked bool
	at     time.Time
	value  string
}

// refreshAnnouncement is the loop's look at SYS$ANNOUNCE (see above).
func (c *Interpreter) refreshAnnouncement(state *announceState) {
	now := time.Now()
	if state.looked && now.Sub(state.at) < announceInterval {
		return
	}

	value := ""
	// The system table's name only, in executive mode, as LOGINOUT
	// translates it: a user's own SYS$ANNOUNCE is not everyone's banner.
	if e, err := c.Logicals.Translate(lnm.SystemTableName, announceName, lnm.Executive, 0); err == nil && len(e.Equivalences) > 0 {
		value = e.Equivalences[0].Value
	}

	changed := !state.looked || value != state.value
	state.looked, state.at, state.value = true, now, value

	if !changed {
		return
	}

	text := value
	if len(value) > 1 && value[0] == '@' {
		text = ""

		if lines, ok := c.processOneTextFile(value[1:]); ok {
			text = strings.Join(lines, "\n")
		}
	}

	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}

	c.RTL.System.SetAnnouncement(text)
}

// processOneTextFile is the lines of the text file name, read as process
// 1, and whether it could be read.
func (c *Interpreter) processOneTextFile(name string) ([]string, bool) {
	session := c.RTL.Session
	if session == nil {
		return nil, false
	}

	loc, err := session.Locate(name, false)
	if err != nil {
		return nil, false
	}

	records, _, err := session.ReadRecordFile(loc, rms.TextRecords)
	if err != nil {
		return nil, false
	}

	lines := make([]string, len(records))
	for i, r := range records {
		lines[i] = string(r)
	}

	return lines, true
}
