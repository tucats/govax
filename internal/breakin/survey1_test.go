package breakin

import (
	"testing"
	"time"
)

// docs/SECURITY.md, Survey 1: findings S1-8 and S1-9.

// TestIPv6Network: a guesser's tries from many addresses of one IPv6 /64
// network are one source, and its evasion refuses every address in it;
// another network, and IPv4 addresses, are their own.
func TestIPv6Network(t *testing.T) {
	t.Parallel()

	c, _ := newChecker(t, Config{})

	for i := range DefaultLimit + 1 {
		c.Check("ALICE", "2001:db8:1:2::"+string(rune('a'+i)), "wrong")
	}

	if n := c.db.count(source{"2001:db8:1:2::", "ALICE"}); n != DefaultLimit+1 {
		t.Errorf("the network's failures are %d, want %d", n, DefaultLimit+1)
	}

	if c.Check("ALICE", "2001:db8:1:2:ffff:ffff:ffff:ffff", "secret") {
		t.Error("another address of the network in evasion was let in")
	}

	if !c.Check("ALICE", "2001:db8:1:3::1", "secret") || !c.Check("ALICE", "10.0.0.1", "secret") {
		t.Error("an address outside the network was refused")
	}
}

// TestAccountLimit: with Rules.AccountLimit, an account's failures from
// every address together put it in evasion from the network, its own
// source refused at any address and recorded as AnyAddress; tries at the
// console are not counted there, nor refused by it. Without the limit,
// as VMS, nothing is counted beyond each address's own.
func TestAccountLimit(t *testing.T) {
	t.Parallel()

	const limit = 3

	c, _ := newChecker(t, Config{Rules: Rules{AccountLimit: limit}})

	for i := range limit + 1 {
		c.Check("ALICE", "10.0.0."+string(rune('1'+i)), "wrong")
	}

	if c.Check("ALICE", "10.9.9.9", "secret") {
		t.Error("an account past its limit was let in from a new address")
	}

	// Another username is still checked (the fake knows only ALICE).
	if c.db.refused(SourceAddress("10.9.9.9"), "BOB") {
		t.Error("another username was refused under ALICE's evasion")
	}

	found := false

	for _, r := range c.Records() {
		if r.Address == AnyAddress && r.Username == "ALICE" {
			found = r.Intruder && r.Failures == limit+1
		}
	}

	if !found {
		t.Errorf("no intruder record for ALICE from every address: %+v", c.Records())
	}

	if !c.CheckConsole("ALICE", "_OPA0:", "secret") {
		t.Error("the account's evasion from the network refused it at the console")
	}

	if !c.Delete(AnyAddress, "ALICE") || !c.Check("ALICE", "10.9.9.9", "secret") {
		t.Error("deleting the account's record didn't end its evasion")
	}

	off, _ := newChecker(t, Config{})
	for i := range DefaultLimit {
		off.Check("ALICE", "10.0.1."+string(rune('1'+i)), "wrong")
	}

	if n := off.db.count(source{AnyAddress, "ALICE"}); n != 0 {
		t.Errorf("with no account limit, %d failures were counted for the account", n)
	}
}

// TestAccountLimitEvents: the events name the address tried from, not
// its source, so that a log watcher can block it, and the account's
// evasion from every address is told.
func TestAccountLimitEvents(t *testing.T) {
	t.Parallel()

	var events []string

	c, err := New(Config{
		Delay:        time.Millisecond,
		Rules:        Rules{AccountLimit: 1},
		Authenticate: func(string, string) Result { return WrongPassword },
		Event:        func(text string) { events = append(events, text) },
	})
	if err != nil {
		t.Fatal(err)
	}

	c.Check("ALICE", "2001:db8::7", "wrong")
	c.Check("ALICE", "2001:db8::8", "wrong")

	want := []string{
		"authentication failed for ALICE from 2001:db8::7",
		"authentication failed for ALICE from 2001:db8::8",
		"break-in evasion begins for ALICE from every address",
	}

	if len(events) != len(want) {
		t.Fatalf("events %q, want %q", events, want)
	}

	for i := range want {
		if events[i] != want[i] {
			t.Errorf("event %d is %q, want %q", i, events[i], want[i])
		}
	}
}
