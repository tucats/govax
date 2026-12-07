package main

import (
	"strings"
	"testing"
	"time"

	"github.com/tucats/gopackages/app-cli/settings"
)

// TestParseListenAddress: --multiuser's value is a port, alone or after an
// address, and 0 is the console alone.
func TestParseListenAddress(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		text, host string
		port       int
		bad        bool
	}{
		{text: "0", port: 0},
		{text: "2222", port: 2222},
		{text: "65535", port: 65535},
		{text: "127.0.0.1:2222", host: "127.0.0.1", port: 2222},
		{text: "[::1]:22", host: "::1", port: 22},
		{text: "vax.local:2222", host: "vax.local", port: 2222},
		{text: "65536", bad: true},
		{text: "-1", bad: true},
		{text: "ssh", bad: true},
		{text: "", bad: true},
		{text: "host:", bad: true},
		{text: "bad_host:22", bad: true},
		{text: "-host:22", bad: true},
		{text: "::1:22", bad: true},
	} {
		host, port, err := parseListenAddress(tc.text)

		switch {
		case tc.bad && err == nil:
			t.Errorf("%q: %q, %d; want it refused", tc.text, host, port)
		case !tc.bad && (err != nil || host != tc.host || port != tc.port):
			t.Errorf("%q: %q, %d, %v; want %q, %d", tc.text, host, port, err, tc.host, tc.port)
		}
	}
}

// TestCheckMultiuser: --multiuser is refused with a run limit, a command,
// or no terminal unless headless, and is nothing to check when not given;
// --headless needs --multiuser and a port.
func TestCheckMultiuser(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		set      bool
		headless bool
		port     int
		limit    int
		time     time.Duration
		args     []string
		terminal bool
		want     string
	}{
		{name: "not given", limit: 5, args: []string{"SHOW TIME"}},
		{name: "fine", set: true, terminal: true},
		{name: "instruction limit", set: true, limit: 5, terminal: true, want: "--instruction-limit"},
		{name: "time limit", set: true, time: time.Second, terminal: true, want: "--time-limit"},
		{name: "command", set: true, args: []string{"SHOW TIME"}, terminal: true, want: "a command or a subcommand"},
		{name: "no terminal", set: true, want: "give --headless"},
		{name: "headless", set: true, headless: true, port: 2222},
		{name: "headless at a terminal", set: true, headless: true, port: 2222, terminal: true},
		{name: "headless alone", headless: true, want: "give --multiuser too"},
		{name: "headless, no port", set: true, headless: true, want: "needs a port"},
	} {
		err := checkMultiuser(tc.set, tc.headless, tc.port, tc.limit, tc.time, tc.args, tc.terminal)

		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: %v; want it to name %q", tc.name, err, tc.want)
		}
	}
}

// TestMultiuserKeys: the multiuser keys' values are checked as the code
// that reads them takes them.
func TestMultiuserKeys(t *testing.T) {
	t.Parallel()

	// The keys' validators are registered by reserveConfigKeys, as main
	// does; this test mustn't rely on another having done it first.
	reserveConfigKeys()

	for _, tc := range []struct {
		key, value string
		ok         bool
	}{
		{maxUsersKey, "8", true},
		{maxUsersKey, "1", true},
		{maxUsersKey, "254", true},
		{maxUsersKey, "0", false},
		{maxUsersKey, "255", false},
		{maxUsersKey, "many", false},
		{addressKey, "127.0.0.1", true},
		{addressKey, "::", true},
		{addressKey, "vax.example.com", true},
		{addressKey, "not an address", false},
		{hostKeyKey, "~/.govax/ssh_host_ed25519_key", true},
		{idleKey, "0", true},
		{idleKey, "30", true},
		{idleKey, "-5", false},
		{idleKey, "an hour", false},
	} {
		err := settings.Check(tc.key, tc.value)
		if (err == nil) != tc.ok {
			t.Errorf("%s=%q: %v; want ok %v", tc.key, tc.value, err, tc.ok)
		}
	}
}

// TestCapacity: the users and the console must fit in S0's free pages.
func TestCapacity(t *testing.T) {
	t.Parallel()

	if err := capacityError(9*232, 232, 8); err != nil {
		t.Errorf("8 users and the console in room for 9: %v", err)
	}

	err := capacityError(9*232-1, 232, 8)
	if err == nil || !strings.Contains(err.Error(), "vax.multiuser.maxusers is 8") || !strings.Contains(err.Error(), "room for 8 sessions") {
		t.Errorf("8 users and the console in room for 8: %v", err)
	}
}
