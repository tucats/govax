package corevms

import (
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/tucats/govax/internal/breakin"
)

// Security alarms from the SSH listener (docs/planning/PHASE-150 -
// operators and users.md, Decision 13).
//
// The listener's goroutines see break-in attempts: the start of a
// break-in evasion, and a login refused under one. VMS reports such
// events as security alarms, OPCOM messages of the SECURITY class from
// AUDIT$SERVER, in the form VMS 7.1 showed at boot (the probe's log):
//
//	Message from user AUDIT$SERVER on SIMVAX
//	Security alarm (SECURITY) and security audit (SECURITY) on SIMVAX, system id: 1074
//	Auditable event:          Audit server starting up
//	Event time:                6-DEC-2026 22:21:00.87
//	PID:                      00000103
//	Username:                 SYSTEM
//
// A goroutine may not touch the machine, so it posts the alarm
// (PostSecurityAlarm), and the machine sends it when it next looks at its
// events, as it serves the logins posted (serviceLogins). The event's
// name, the address's field, and the system id (0, govax having no
// SCSSYSTEMID) are govax's choices: unconfirmed. Logins, logouts, and
// failed passwords raise no alarm, as VMS raises none for them unless its
// audit alarms are set for them (SET AUDIT keeps those events, and
// raises nothing for them here). The break-in alarms are sent while SET
// AUDIT/ALARM's BREAKIN event is enabled for their class, as it is as
// shipped: LOCAL for a try at the console, NETWORK for a listener's
// (docs/planning/PHASE-192 - device security.md, Decision 9).

// securityAlarm is an alarm posted and not yet sent.
type securityAlarm struct {
	event, username, address string
}

// alarmQueue is the alarms posted. Any goroutine posts to it, under mu.
type alarmQueue struct {
	mu     sync.Mutex
	alarms []securityAlarm

	// posted is set while alarms has any, so that the machine's look at
	// an empty queue takes no lock.
	posted atomic.Bool
}

// PostSecurityAlarm posts a security alarm for event (its name, as
// "Auditable event:" gives it), about username ("" for none) from the
// network address, for the machine to send as an OPCOM message. Any
// goroutine may call it.
func (sys *System) PostSecurityAlarm(event, username, address string) {
	q := &sys.alarmQueue

	q.mu.Lock()
	q.alarms = append(q.alarms, securityAlarm{event: event, username: username, address: address})
	q.posted.Store(true)
	q.mu.Unlock()

	sys.Wake()
}

// sendAlarms sends the alarms posted since the last look, as process 1's
// OPCOM messages. The machine's.
func (sys *System) sendAlarms() {
	q := &sys.alarmQueue
	if !q.posted.Load() {
		return
	}

	q.mu.Lock()
	alarms := q.alarms
	q.alarms = nil
	q.posted.Store(false)
	q.mu.Unlock()

	env := sys.jobController()
	if env == nil {
		return
	}

	for _, a := range alarms {
		class := "NETWORK"
		if IsTerminalSource(a.address) {
			class = "LOCAL"
		}

		if !sys.alarmEvents().Option("BREAKIN", class) {
			continue
		}

		stamp, _ := formatVMSTime(env.Clock(), false)
		field := func(label, value string) string { return fmt.Sprintf("%-26s%s", label+":", value) }

		lines := []string{
			"Message from user AUDIT$SERVER on " + env.NodeName,
			fmt.Sprintf("Security alarm (SECURITY) and security audit (SECURITY) on %s, system id: 0", env.NodeName),
			field("Auditable event", a.event),
			field("Event time", stamp),
		}

		if a.username != "" {
			lines = append(lines, field("Username", strings.ToUpper(a.username)))
		}

		// A try at the console names its terminal (govax's choice, as
		// the field for a network address is). An account's evasion from
		// every address (breakin.AnyAddress) names none.
		switch {
		case IsTerminalSource(a.address):
			lines = append(lines, field("Terminal", a.address))
		case a.address != breakin.AnyAddress:
			lines = append(lines, field("Remote address", a.address))
		}

		env.opcomSend(opcClassSecurity, nil, lines...)
	}
}
