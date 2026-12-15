package corevms

import (
	"testing"
	"time"

	"github.com/tucats/govax/internal/breakin"
)

// fakeIntrusions is an intrusion database over a list.
type fakeIntrusions struct{ list []breakin.Record }

func (f *fakeIntrusions) Records() []breakin.Record { return append([]breakin.Record(nil), f.list...) }

func (f *fakeIntrusions) Delete(address, username string) bool {
	for i, r := range f.list {
		if r.Address == address && r.Username == username {
			f.list = append(f.list[:i], f.list[i+1:]...)

			return true
		}
	}

	return false
}

// TestIntrusionSource: a listener's source as SHOW INTRUSION writes it.
func TestIntrusionSource(t *testing.T) {
	t.Parallel()

	for _, c := range []struct{ address, username, want string }{
		{"192.0.2.7", "ALICE", "192.0.2.7::ALICE"},
		{"192.0.2.7", "", "192.0.2.7::"},
		{"2001:db8::1", "BOB", "[2001:DB8::1]::BOB"},
		{"::1", "", "[::1]::"},
		{"::ffff:192.0.2.7", "ALICE", "[::FFFF:192.0.2.7]::ALICE"},
	} {
		if got := IntrusionSource(c.address, c.username); got != c.want {
			t.Errorf("%s, %q: %q, want %q", c.address, c.username, got, c.want)
		}
	}
}

// TestIntrusions: the records by source (every one NETWORK), and
// DeleteIntrusionRecord's three outcomes; a System with no database has
// no records.
func TestIntrusions(t *testing.T) {
	t.Parallel()

	var s System

	if s.Intrusions() != nil || s.DeleteIntrusionRecord("X::") != IntrusionsEmpty {
		t.Error("a System with no database")
	}

	when := time.Date(2026, 12, 14, 20, 57, 2, 950_000_000, time.Local)
	db := &fakeIntrusions{list: []breakin.Record{
		{Address: "192.0.2.9", Failures: 6, Expires: when, Intruder: true},
		{Address: "192.0.2.7", Username: "ALICE", Failures: 1, Expires: when},
	}}
	s.SetIntrusionDatabase(db)

	list := s.Intrusions()
	if len(list) != 2 || list[0].Source != "192.0.2.7::ALICE" || list[1].Source != "192.0.2.9::" ||
		list[1].Class != "NETWORK" || !list[1].Intruder || list[1].Count != 6 || !list[1].Expires.Equal(when) {
		t.Fatalf("records %+v", list)
	}

	// The source as SHOW writes it, in any case; anything else matches
	// nothing.
	if got := s.DeleteIntrusionRecord("192.0.2.7::"); got != NoSuchIntruder {
		t.Errorf("a source that isn't one: %d", got)
	}

	if got := s.DeleteIntrusionRecord("192.0.2.7::alice"); got != IntrusionDeleted || len(db.list) != 1 {
		t.Errorf("ALICE's record: %d, left %+v", got, db.list)
	}

	if s.DeleteIntrusionRecord("192.0.2.9::") != IntrusionDeleted || s.DeleteIntrusionRecord("192.0.2.9::") != IntrusionsEmpty {
		t.Error("the last record, then an empty database")
	}
}
