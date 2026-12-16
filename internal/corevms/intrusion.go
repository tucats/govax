package corevms

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/tucats/govax/internal/breakin"
)

// The intrusion database (docs/planning/PHASE-184 - web terminal
// milestone.md, Decision 2): the break-in database the listeners keep
// (internal/breakin), as DCL's SHOW INTRUSION and
// DELETE/INTRUSION_RECORD see it. cmd/govax gives the System the one
// Checker every listener shares (SetIntrusionDatabase); a govax with no
// listener has none, and its database is empty.
//
// VMS sorts its records into four classes by where a failure came from:
// NETWORK (a remote node and a username), TERMINAL (a terminal, for
// usernames with no account), TERM_USER (a terminal and a username), and
// USERNAME (a detached process's creator). A failure govax counts at a
// listener is NETWORK: its source is the client's address and the
// username, ADDRESS::USERNAME, as VMS writes a node's, or ADDRESS:: for
// the usernames with no account, which VMS counts by terminal (a
// listener's unit is a new one at each connection, so the address stands
// for the terminal). An IPv6 address is written in brackets, so its
// colons don't run into the two that end it. A failure at the console's
// dialog (docs/planning/PHASE-185 - console logins.md, D.5) is the
// console terminal's, its address "_OPA0:": TERM_USER, _OPA0:USERNAME,
// or TERMINAL, _OPA0:, as VMS wrote them (testdata/opa185's E01 to
// E03). An IPv6 client is counted by its /64 network
// (breakin.SourceAddress), written so. An account's failures from every
// address together (breakin's AccountLimit, govax's own) are USERNAME,
// VMS's class with no terminal or node, the source the username alone
// (docs/SECURITY.md, finding S1-9).

// IntrusionDatabase is the break-in database's interface to the System:
// what breakin's Checker offers.
type IntrusionDatabase interface {
	// Records returns every source with failures remembered now.
	Records() []breakin.Record

	// Delete forgets a source, reporting whether there was one.
	Delete(address, username string) bool
}

// SetIntrusionDatabase gives the System the listeners' break-in database.
func (s *System) SetIntrusionDatabase(db IntrusionDatabase) {
	s.intrusions = db
}

// Intrusion is one record of the intrusion database as SHOW INTRUSION
// shows it.
type Intrusion struct {
	// Class is NETWORK, TERMINAL, TERM_USER, or USERNAME.
	Class string

	// Intruder is true for an INTRUDER, false for a SUSPECT.
	Intruder bool

	// Count is the failures remembered.
	Count int

	// Expires is when they are forgotten: for an intruder, when its
	// evasion ends.
	Expires time.Time

	// Source is where the failures came from, as VMS writes it
	// (ADDRESS::USERNAME, ADDRESS::).
	Source string

	// address and username are the breakin source the record is.
	address, username string
}

// The intrusion classes, in the order SHOW INTRUSION lists them (VMS 7.1
// listed TERMINAL before TERM_USER whatever their order in time:
// testdata/fit184's I01 and testdata/web180; the rest of the order is
// govax's choice).
var intrusionClasses = []string{"TERMINAL", "TERM_USER", "NETWORK", "USERNAME"}

// Intrusions returns the intrusion database's records, by class and then
// by source; none when the System has no database.
func (s *System) Intrusions() []Intrusion {
	if s.intrusions == nil {
		return nil
	}

	var list []Intrusion

	for _, r := range s.intrusions.Records() {
		list = append(list, Intrusion{
			Class: intrusionClass(r.Address, r.Username), Intruder: r.Intruder, Count: r.Failures, Expires: r.Expires,
			Source:  IntrusionSource(r.Address, r.Username),
			address: r.Address, username: r.Username,
		})
	}

	slices.SortFunc(list, func(a, b Intrusion) int {
		return cmp.Or(
			cmp.Compare(slices.Index(intrusionClasses, a.Class), slices.Index(intrusionClasses, b.Class)),
			cmp.Compare(a.Source, b.Source))
	})

	return list
}

// IsTerminalSource reports whether address is a terminal's, as a
// break-in source at the console is ("_OPA0:"), not a network
// address.
func IsTerminalSource(address string) bool {
	return strings.HasPrefix(address, "_") && strings.HasSuffix(address, ":")
}

// intrusionClass is the class of the source address and username: a
// terminal's, TERM_USER or TERMINAL, else NETWORK.
func intrusionClass(address, username string) string {
	switch {
	case address == breakin.AnyAddress:
		return "USERNAME"
	case !IsTerminalSource(address):
		return "NETWORK"
	case username == "":
		return "TERMINAL"
	}

	return "TERM_USER"
}

// IntrusionSource is a source as SHOW INTRUSION writes it: a terminal's
// as its device and the username ("_OPA0:O185", "_OPA0:"); an account's
// from every address as the username alone; a listener's
// as the address, in brackets if it is IPv6 (its letters in uppercase, as
// DCL gives back what is typed without quotation marks), "::", and the
// username, "" for the usernames with no account.
func IntrusionSource(address, username string) string {
	if IsTerminalSource(address) || address == breakin.AnyAddress {
		return address + username
	}

	if strings.Contains(address, ":") {
		address = "[" + strings.ToUpper(address) + "]"
	}

	return address + "::" + username
}

// DeleteIntrusion is the outcome of DeleteIntrusionRecord.
type DeleteIntrusion int

const (
	// IntrusionDeleted: the record is gone.
	IntrusionDeleted DeleteIntrusion = iota

	// NoSuchIntruder: no record has the source (SECSRV-E-NOSUCHINTRUDER).
	NoSuchIntruder

	// IntrusionsEmpty: there are no records at all (SECSRV-E-CIADBEMPTY).
	IntrusionsEmpty
)

// DeleteIntrusionRecord forgets the record whose source is source,
// written as SHOW INTRUSION writes it (any case): VMS 7.1 matched a
// source only in that form ("_OPA0:F184" deleted the record, "OPA0:F184"
// matched nothing; testdata/fit184's I03).
func (s *System) DeleteIntrusionRecord(source string) DeleteIntrusion {
	list := s.Intrusions()
	if len(list) == 0 {
		return IntrusionsEmpty
	}

	for _, r := range list {
		if strings.EqualFold(r.Source, source) && s.intrusions.Delete(r.address, r.username) {
			return IntrusionDeleted
		}
	}

	return NoSuchIntruder
}
