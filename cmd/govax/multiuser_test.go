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
		{maxUsersKey, "176", true},
		{maxUsersKey, "177", false},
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
		{portKey, "2222", true},
		{portKey, "0", true},
		{portKey, "65535", true},
		{portKey, "65536", false},
		{portKey, "-1", false},
		{portKey, "0.0.0.0:2222", false},
		{headlessKey, "true", true},
		{headlessKey, "false", true},
		{headlessKey, "maybe", false},
	} {
		err := settings.Check(tc.key, tc.value)
		if (err == nil) != tc.ok {
			t.Errorf("%s=%q: %v; want ok %v", tc.key, tc.value, err, tc.ok)
		}
	}
}

// TestMultiuserFromConfig: vax.multiuser.port and vax.multiuser.headless
// are defaults for a run started as a system; what the command line gives
// wins, and a one-shot run ignores them.
func TestMultiuserFromConfig(t *testing.T) {
	t.Parallel()

	cmdline := func(port int) multiuserOptions { return multiuserOptions{set: true, port: port} }
	headlessFlag := func(m multiuserOptions, on bool) multiuserOptions {
		m.headless, m.headlessGiven = on, true

		return m
	}

	for _, tc := range []struct {
		name     string
		in       multiuserOptions
		port     string
		headless bool
		oneShot  bool
		want     multiuserOptions
		wantErr  string
	}{
		{name: "no keys", want: multiuserOptions{}},
		{name: "port", port: "2222", want: multiuserOptions{set: true, port: 2222, fromConfig: true}},
		{name: "port, spaces", port: " 2222 ", want: multiuserOptions{set: true, port: 2222, fromConfig: true}},
		{name: "port 0", port: "0", want: multiuserOptions{set: true, fromConfig: true}},
		{
			name: "port and headless", port: "2222", headless: true,
			want: multiuserOptions{set: true, port: 2222, headless: true, fromConfig: true},
		},
		{name: "port 0 and headless", port: "0", headless: true, want: multiuserOptions{set: true, fromConfig: true}},
		{name: "headless alone", headless: true, want: multiuserOptions{}},
		{name: "--multiuser wins", in: cmdline(3333), port: "2222", want: cmdline(3333)},
		{
			name: "--multiuser with an address wins", in: multiuserOptions{set: true, host: "0.0.0.0", port: 3333}, port: "2222",
			want: multiuserOptions{set: true, host: "0.0.0.0", port: 3333},
		},
		{
			name: "--multiuser and the headless key", in: cmdline(3333), headless: true,
			want: multiuserOptions{set: true, port: 3333, headless: true},
		},
		{name: "--multiuser 0 for the console", in: cmdline(0), port: "2222", headless: true, want: cmdline(0)},
		{
			name: "--headless=false wins", in: headlessFlag(multiuserOptions{}, false), port: "2222", headless: true,
			want: multiuserOptions{set: true, port: 2222, headlessGiven: true, fromConfig: true},
		},
		{
			name: "--headless with the port key", in: headlessFlag(multiuserOptions{}, true), port: "2222",
			want: multiuserOptions{set: true, port: 2222, headless: true, headlessGiven: true, fromConfig: true},
		},
		{name: "one-shot", port: "2222", headless: true, oneShot: true, want: multiuserOptions{}},
		{name: "bad port", port: "lots", wantErr: `vax.multiuser.port is "lots"`},
		{name: "port too big", port: "70000", wantErr: "from 0 to 65535"},
		{name: "bad port, --multiuser given", in: cmdline(3333), port: "lots", want: cmdline(3333)},
	} {
		got, err := multiuserFromConfig(tc.in, tc.port, tc.headless, tc.oneShot)

		switch {
		case tc.wantErr != "":
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("%s: %v; want an error naming %q", tc.name, err, tc.wantErr)
			}
		case err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case got != tc.want:
			t.Errorf("%s: %+v; want %+v", tc.name, got, tc.want)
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
