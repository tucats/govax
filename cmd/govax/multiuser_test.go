package main

import (
	"strings"
	"testing"
	"time"

	"github.com/tucats/gopackages/app-cli/settings"
)

// TestParseListenAddress: --ssh's and --web's value is a port, alone or
// after an address, and 0 is no listener.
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

// TestCheckMultiuser: --ssh, --web, --headless, and --verbose are for a
// multiuser system; --multiuser is refused with a run limit or a
// command; --headless needs a listener, and so does a console with no
// terminal (inferred), which runs headless (docs/planning/PHASE-185 -
// console logins.md, D.10); --verbose needs the web listener.
func TestCheckMultiuser(t *testing.T) {
	t.Parallel()

	type m = multiuserOptions

	for _, tc := range []struct {
		name  string
		in    m
		limit int
		time  time.Duration
		args  []string
		want  string
	}{
		{name: "not given", limit: 5, args: []string{"SHOW TIME"}},
		{name: "--multiuser=false", in: m{given: true}},
		{name: "fine", in: m{set: true}},
		{name: "ssh", in: m{set: true, sshGiven: true, port: 2222}},
		{name: "web", in: m{set: true, webGiven: true, webPort: 8080}},
		{name: "ssh alone", in: m{sshGiven: true, port: 2222}, want: "--ssh is for a multiuser system: give --multiuser too"},
		{name: "ssh 0 alone", in: m{sshGiven: true}, want: "--ssh is for a multiuser system"},
		{name: "web alone", in: m{webGiven: true, webPort: 8080}, want: "--web is for a multiuser system: give --multiuser too"},
		{name: "headless alone", in: m{headless: true}, want: "--headless is for a multiuser system: give --multiuser too"},
		{name: "verbose alone", in: m{verbose: true}, want: "--verbose is for a multiuser system"},
		{name: "instruction limit", in: m{set: true}, limit: 5, want: "--multiuser can't be used with --instruction-limit"},
		{name: "time limit", in: m{set: true}, time: time.Second, want: "--multiuser can't be used with --time-limit"},
		{name: "command", in: m{set: true}, args: []string{"SHOW TIME"}, want: "a command or a subcommand"},
		{name: "headless", in: m{set: true, headless: true, port: 2222}},
		{name: "headless, web", in: m{set: true, headless: true, webPort: 8080}},
		{name: "headless, no listener", in: m{set: true, headless: true}, want: "--headless needs a listener"},
		{name: "no terminal", in: m{set: true, headless: true, headlessInferred: true, port: 2222}},
		{name: "no terminal, web", in: m{set: true, headless: true, headlessInferred: true, webPort: 8080}},
		{name: "no terminal, no listener", in: m{set: true, headless: true, headlessInferred: true}, want: "would have no users"},
		{name: "no terminal, a command", in: m{set: true, headless: true, headlessInferred: true}, args: []string{"SHOW TIME"}, want: "a command or a subcommand"},
		{name: "verbose, web", in: m{set: true, verbose: true, webPort: 8080}},
		{name: "verbose, no web", in: m{set: true, verbose: true, port: 2222}, want: "--verbose is for the web listener"},
		{name: "verbose, no terminal, no listener", in: m{set: true, verbose: true, headless: true, headlessInferred: true}, want: "--verbose is for the web listener"},
	} {
		err := checkMultiuser(tc.in, tc.limit, tc.time, tc.args)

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
		{hostKeyKey, "~/.govax/ssh_host_ed25519_key", true},
		{idleKey, "0", true},
		{idleKey, "30", true},
		{idleKey, "-5", false},
		{idleKey, "an hour", false},
		{defaultKey, "true", true},
		{defaultKey, "false", true},
		{defaultKey, "2222", false},
		{sshKey, "2222", true},
		{sshKey, "0", true},
		{sshKey, "65535", true},
		{sshKey, "0.0.0.0:2222", true},
		{sshKey, "[::1]:2222", true},
		{sshKey, "vax.example.com:22", true},
		{sshKey, "65536", false},
		{sshKey, "-1", false},
		{sshKey, "ssh", false},
		{sshKey, "not an address:22", false},
		{webKey, "8080", true},
		{webKey, "0", true},
		{webKey, "127.0.0.1:8443", true},
		{webKey, "web", false},
		{webKey, "70000", false},
		{headlessKey, "true", true},
		{headlessKey, "false", true},
		{headlessKey, "maybe", false},
		// Retired by Phase 187: no longer keys config set takes.
		{"vax.multiuser.port", "2222", false},
		{"vax.multiuser.address", "0.0.0.0", false},
		{"vax.web.port", "8080", false},
		{"vax.web.address", "0.0.0.0", false},
	} {
		err := settings.Check(tc.key, tc.value)
		if (err == nil) != tc.ok {
			t.Errorf("%s=%q: %v; want ok %v", tc.key, tc.value, err, tc.ok)
		}
	}
}

// TestMultiuserFromConfig: vax.multiuser.default makes a multiuser
// system, vax.multiuser.ssh and vax.multiuser.web are its listeners, and
// vax.multiuser.headless gives a listening one no console session; the
// command line wins (--multiuser=false, --ssh 0, --web 0,
// --headless=false), the keys mean nothing to single-user govax, and a
// one-shot run ignores them (docs/planning/PHASE-187 - starting a
// multiuser system.md).
func TestMultiuserFromConfig(t *testing.T) {
	t.Parallel()

	type m = multiuserOptions

	given := m{set: true, given: true}
	with := func(base m, change func(*m)) m {
		change(&base)

		return base
	}

	// server is a server profile's keys: everything a headless server
	// needs, with no options.
	server := multiuserConfig{multiuser: true, ssh: "0.0.0.0:2222", web: "0.0.0.0:8443", headless: true}

	for _, tc := range []struct {
		name    string
		in      m
		cfg     multiuserConfig
		oneShot bool
		want    m
		wantErr string
	}{
		{name: "nothing", want: m{}},
		{name: "--multiuser alone", in: given, want: given},
		{name: "listener keys, single-user", cfg: multiuserConfig{ssh: "2222", web: "8080", headless: true}, want: m{}},
		{name: "default key", cfg: multiuserConfig{multiuser: true}, want: m{set: true, fromConfig: true}},
		{
			name: "--multiuser=false beats the default key", in: m{given: true}, cfg: server,
			want: m{given: true},
		},
		{name: "ssh key", in: given, cfg: multiuserConfig{ssh: "2222"}, want: with(given, func(x *m) { x.port = 2222 })},
		{
			name: "ssh key with an address", in: given, cfg: multiuserConfig{ssh: " 0.0.0.0:2222 "},
			want: with(given, func(x *m) { x.host, x.port = "0.0.0.0", 2222 }),
		},
		{
			name: "web key", in: given, cfg: multiuserConfig{web: "[::1]:8080"},
			want: with(given, func(x *m) { x.webHost, x.webPort = "::1", 8080 }),
		},
		{
			name: "--ssh beats the ssh key", in: with(given, func(x *m) { x.sshGiven, x.port = true, 3333 }), cfg: multiuserConfig{ssh: "0.0.0.0:2222"},
			want: with(given, func(x *m) { x.sshGiven, x.port = true, 3333 }),
		},
		{
			// The author's example: both keys set, --ssh 0 leaves the
			// web listener alone.
			name: "--ssh 0 beats the ssh key", in: with(given, func(x *m) { x.sshGiven = true }), cfg: multiuserConfig{ssh: "2222", web: "8080"},
			want: with(given, func(x *m) { x.sshGiven, x.webPort = true, 8080 }),
		},
		{
			name: "--web 0 beats the web key", in: with(given, func(x *m) { x.webGiven = true }), cfg: multiuserConfig{ssh: "2222", web: "8080"},
			want: with(given, func(x *m) { x.webGiven, x.port = true, 2222 }),
		},
		{
			// The author's request: a profile alone runs a headless
			// server, listening for both, with no options.
			name: "a server profile, no options", cfg: server,
			want: m{set: true, fromConfig: true, host: "0.0.0.0", port: 2222, webHost: "0.0.0.0", webPort: 8443, headless: true},
		},
		{
			name: "a server profile, SSH alone", cfg: multiuserConfig{multiuser: true, ssh: "2222", headless: true},
			want: m{set: true, fromConfig: true, port: 2222, headless: true},
		},
		{
			name: "a server profile, web alone", cfg: multiuserConfig{multiuser: true, web: "8443", headless: true},
			want: m{set: true, fromConfig: true, webPort: 8443, headless: true},
		},
		{
			name: "a server profile at its console", in: m{sshGiven: true, webGiven: true}, cfg: server,
			want: m{set: true, fromConfig: true, sshGiven: true, webGiven: true},
		},
		{
			name: "--headless=false beats the headless key", in: m{headlessGiven: true}, cfg: server,
			want: m{set: true, fromConfig: true, host: "0.0.0.0", port: 2222, webHost: "0.0.0.0", webPort: 8443, headlessGiven: true},
		},
		{name: "headless key, no listener", in: given, cfg: multiuserConfig{headless: true}, want: given},
		{name: "one-shot", cfg: server, oneShot: true, want: m{}},
		{name: "one-shot, --multiuser kept for its refusal", in: given, cfg: server, oneShot: true, want: given},
		{name: "bad ssh key", in: given, cfg: multiuserConfig{ssh: "lots"}, wantErr: `vax.multiuser.ssh is "lots"`},
		{name: "bad web key", in: given, cfg: multiuserConfig{web: "70000"}, wantErr: `vax.multiuser.web is "70000"`},
		{name: "bad key, single-user", cfg: multiuserConfig{ssh: "lots"}, want: m{}},
		{
			name: "bad key, --ssh given", in: with(given, func(x *m) { x.sshGiven, x.port = true, 3333 }), cfg: multiuserConfig{ssh: "lots"},
			want: with(given, func(x *m) { x.sshGiven, x.port = true, 3333 }),
		},
	} {
		got, err := multiuserFromConfig(tc.in, tc.cfg, tc.oneShot)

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

// TestWebAddressError: the web listener's own port, and the loopback only
// until HTTPS.
func TestWebAddressError(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		ssh, web string
		want     string
	}{
		{"", "127.0.0.1:8080", ""},
		{"", "[::1]:8080", ""},
		{"", "localhost:8080", ""},
		{"127.0.0.1:2222", "127.0.0.1:8080", ""},
		{"127.0.0.1:8080", "127.0.0.1:8080", "a port of its own"},
		{"0.0.0.0:8080", "127.0.0.1:8080", "a port of its own"},
		{"vax.example.com:8080", "127.0.0.1:8080", "a port of its own"},
		{"192.168.1.5:8080", "127.0.0.1:8080", ""},
		{"", "0.0.0.0:8080", ""},
		{"", "192.168.1.5:8080", ""},
		{"", "vax.example.com:8080", ""},
	} {
		err := webAddressError(tc.ssh, tc.web)

		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%q and %q: %v", tc.ssh, tc.web, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%q and %q: %v; want it to say %q", tc.ssh, tc.web, err, tc.want)
		}
	}
}

// TestRetiredOptionError: a command line written for the options before
// Phase 187 is refused with what replaced them, and any other is left to
// the options library.
func TestRetiredOptionError(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{}, ""},
		{[]string{"--multiuser"}, ""},
		{[]string{"--multiuser", "--ssh", "2222"}, ""},
		{[]string{"--multiuser", "--headless"}, ""},
		{[]string{"--multiuser=true"}, ""},
		{[]string{"--multiuser=false"}, ""},
		{[]string{"--multiuser", "SHOW TIME"}, ""},
		{[]string{"--web", "8080", "--multiuser"}, ""},
		{[]string{"--multiuser", "2222"}, "--multiuser takes no value: for SSH logins at 2222, give --multiuser --ssh 2222"},
		{[]string{"--multiuser", "0.0.0.0:2222", "--headless"}, "give --multiuser --ssh 0.0.0.0:2222"},
		{[]string{"--multiuser=2222"}, "give --multiuser --ssh 2222"},
		{[]string{"--multiuser", "0"}, "--multiuser alone is the system with the console alone"},
		{[]string{"--multiuser=0"}, "--multiuser alone is the system with the console alone"},
		{[]string{"--multiuser=1"}, "--multiuser takes no value"},
		{[]string{"--webserver", "8080"}, "--webserver is now --web, for a multiuser system: give --multiuser --web 8080"},
		{[]string{"--webserver=0.0.0.0:8443"}, "give --multiuser --web 0.0.0.0:8443"},
		{[]string{"--webserver"}, "give --multiuser --web [address:]port"},
	} {
		err := retiredOptionError(tc.args)

		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%q: %v", tc.args, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%q: %v; want %q", tc.args, err, tc.want)
		}
	}
}

// TestRetiredKeyLines: each retired key in a profile is told with what
// replaced it, then the new keys that start the system the old ones
// started, those the profile hasn't set already; a profile with none
// is told nothing.
func TestRetiredKeyLines(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		keys map[string]string
		want []string
	}{
		{name: "none", keys: map[string]string{sshKey: "2222"}},
		{
			name: "an SSH server",
			keys: map[string]string{"vax.multiuser.port": "2222", "vax.multiuser.address": "0.0.0.0"},
			want: []string{
				"%GOVAX-W-KEYRETIRED, configuration key vax.multiuser.port is retired",
				"-GOVAX-I-REASON, vax.multiuser.default and vax.multiuser.ssh replace it",
				"%GOVAX-W-KEYRETIRED, configuration key vax.multiuser.address is retired",
				"-GOVAX-I-REASON, the address is now part of vax.multiuser.ssh",
				"%GOVAX-I-KEYSET, the same system needs vax.multiuser.default=true",
				"%GOVAX-I-KEYSET, the same system needs vax.multiuser.ssh=0.0.0.0:2222",
			},
		},
		{
			name: "the console alone",
			keys: map[string]string{"vax.multiuser.port": "0"},
			want: []string{
				"%GOVAX-W-KEYRETIRED, configuration key vax.multiuser.port is retired",
				"-GOVAX-I-REASON, vax.multiuser.default and vax.multiuser.ssh replace it",
				"%GOVAX-I-KEYSET, the same system needs vax.multiuser.default=true",
			},
		},
		{
			name: "both, an IPv6 web address, the default set already",
			keys: map[string]string{"vax.multiuser.port": "2222", "vax.web.port": "8443", "vax.web.address": "::1", defaultKey: "true"},
			want: []string{
				"%GOVAX-W-KEYRETIRED, configuration key vax.multiuser.port is retired",
				"-GOVAX-I-REASON, vax.multiuser.default and vax.multiuser.ssh replace it",
				"%GOVAX-W-KEYRETIRED, configuration key vax.web.port is retired",
				"-GOVAX-I-REASON, vax.multiuser.default and vax.multiuser.web replace it",
				"%GOVAX-W-KEYRETIRED, configuration key vax.web.address is retired",
				"-GOVAX-I-REASON, the address is now part of vax.multiuser.web",
				"%GOVAX-I-KEYSET, the same system needs vax.multiuser.ssh=2222",
				"%GOVAX-I-KEYSET, the same system needs vax.multiuser.web=[::1]:8443",
			},
		},
		{
			name: "an address alone",
			keys: map[string]string{"vax.web.address": "0.0.0.0"},
			want: []string{
				"%GOVAX-W-KEYRETIRED, configuration key vax.web.address is retired",
				"-GOVAX-I-REASON, the address is now part of vax.multiuser.web",
			},
		},
	} {
		got := retiredKeyLines(func(key string) string { return tc.keys[key] })

		var lines []string
		for _, line := range got {
			lines = append(lines, strings.Split(line, "\n")...)
		}

		if strings.Join(lines, "\n") != strings.Join(tc.want, "\n") {
			t.Errorf("%s:\n%s\nwant\n%s", tc.name, strings.Join(lines, "\n"), strings.Join(tc.want, "\n"))
		}

		for _, line := range lines {
			if len(line) > 80 {
				t.Errorf("%s: %d columns: %s", tc.name, len(line), line)
			}
		}
	}
}
