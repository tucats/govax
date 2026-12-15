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
// USERNAME (a detached process's creator). Every failure govax counts
// comes from a listener, so every record is NETWORK: its source is the
// client's address and the username, ADDRESS::USERNAME, as VMS writes a
// node's, or ADDRESS:: for the usernames with no account, which VMS
// counts by terminal (a listener's unit is a new one at each
// connection, so the address stands for the terminal). An IPv6 address
// is written in brackets, so its colons don't run into the two that end
// it.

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
	// Class is NETWORK, TERMINAL, TERM_USER, or USERNAME: govax's are
	// all NETWORK.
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
			Class: "NETWORK", Intruder: r.Intruder, Count: r.Failures, Expires: r.Expires,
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

// IntrusionSource is a listener's source as SHOW INTRUSION writes it:
// the address, in brackets if it is IPv6 (its letters in uppercase, as
// DCL gives back what is typed without quotation marks), "::", and the
// username, "" for the usernames with no account.
func IntrusionSource(address, username string) string {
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
