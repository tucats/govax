package lnm

import "github.com/tucats/govax/internal/vmserrors"

// Logical name table quotas. A table made with a quota ($CRELNT's quota
// argument) may hold that many bytes: each name in it is charged its
// size, and each child table made with a quota of its own is charged that
// quota, as VMS charges a shareable table's quota to its parent (the phase
// doc's A.4: a table asking for its parent's whole quota was
// SS$_EXLNMQUOTA, one asking for less was made). A table with no quota (0)
// holds as much as it's given, and a child with no quota charges its
// parent nothing (VMS 7.1 made one under a table with a quota). The tables
// made at startup have none.
//
// A job's table has the job's JTQUOTA (SetJobTableQuota).
//
// A name's size is govax's model of VMS's logical name block, not VMS's
// own count: a 24-byte header, the name, 5 bytes and the text for each
// equivalence string, rounded up to 16 bytes. The numbers are chosen to
// fit the one measure there is: VMS 7.1 showed a job table's quota as
// "[Quota=(3904,4096)]" after SYSTEM's login (testdata/fit184), 192
// bytes for the three names a login defines there (SYS$LOGIN,
// SYS$LOGIN_DEVICE, and SYS$SCRATCH), which the model makes 64 each.

// nameCharge is the bytes a name of lognam with eqv takes from its
// table's quota.
func nameCharge(lognam string, eqv []Equivalence) uint32 {
	n := 24 + len(lognam)
	for _, q := range eqv {
		n += 5 + len(q.Value)
	}

	return uint32(n+15) &^ 15
}

// SetJobTableQuota gives the job table of db's process (JobTableName)
// the quota of quota bytes, the job's JTQUOTA, 0 for none. The names
// that the table already holds are charged to it, so the quota can be
// set once the job's quotas are known, after its first names are
// defined. It does nothing for a process whose job table isn't there.
func (db *Database) SetJobTableQuota(quota uint32) {
	e := db.SystemDirectory.atMode(db.JobTableName, Kernel)
	if e == nil || e.Target == nil {
		return
	}

	t := e.Target

	// What the names held of the old quota goes back first.
	for _, list := range t.names {
		for _, name := range list {
			if name.chargedTo == t {
				refund(name)
			}
		}
	}

	t.Quota = quota

	for _, list := range t.names {
		for _, name := range list {
			if name.Target == nil && name.chargedTo == nil {
				chargeEntry(name, t, nameCharge(name.Name, name.Equivalences))
			}
		}
	}
}

// room reports whether t can take charge more bytes once freed bytes
// (an entry being superseded) are given back: SS$_EXLNMQUOTA if not.
func (t *Table) room(charge, freed uint32) error {
	if t.Quota == 0 || charge == 0 {
		return nil
	}

	if t.Used-min(freed, t.Used)+charge > t.Quota {
		return status(vmserrors.SS_EXLNMQUOTA)
	}

	return nil
}

// chargeEntry charges n bytes of t's quota to e, if t has a quota.
func chargeEntry(e *Entry, t *Table, n uint32) {
	if t == nil || t.Quota == 0 || n == 0 {
		return
	}

	t.Used += n
	e.charge, e.chargedTo = n, t
}

// refund gives back what e was charged.
func refund(e *Entry) {
	if e.chargedTo == nil {
		return
	}

	e.chargedTo.Used -= min(e.charge, e.chargedTo.Used)
	e.charge, e.chargedTo = 0, nil
}

// chargeAt is what the entry for name at exactly mode in t holds of
// table's quota: what superseding it would give back.
func (t *Table) chargeAt(name string, mode Mode, table *Table) uint32 {
	if e := t.atMode(name, mode); e != nil && e.chargedTo == table {
		return e.charge
	}

	return 0
}
