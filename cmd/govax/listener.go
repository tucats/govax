package main

import (
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/tucats/govax/internal/breakin"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/sshline"
	"github.com/tucats/govax/internal/uaf"
)

// The SSH listener of a multiuser system (docs/planning/PHASE-147 -
// SSH.md). runMultiuser starts it once the system is up, when
// --multiuser names a port other than 0, and closes it first thing at
// shutdown. The listener is internal/sshline's; this file supplies what it
// is given: the host key, the password check (against the authorization
// file, read afresh at each try), the logins (posted to the machine), the
// announcement, and the break-in rules (the System's LGI_ parameters).

// defaultListenAddress is where a listener listens when --ssh or --web
// (or its key) gives only a port: the loopback,
// so that only this computer's own users can connect until the operator
// opens it (Phase 141's review, question 1).
const defaultListenAddress = "127.0.0.1"

// hostKeyFile is the host key's file: vax.multiuser.hostkey, or its
// default in the profile's root, "~/" the home directory and a relative
// path from the root.
func hostKeyFile() (string, error) {
	path := strings.TrimSpace(settings.Get(hostKeyKey))
	if path == "" {
		path = defaultHostKey()
	}

	return fromRoot(path)
}

// listenAddress is where the listener listens: the address --ssh or
// vax.multiuser.ssh named, else the loopback; and its port.
func listenAddress(host string, port int) string {
	if host == "" {
		host = defaultListenAddress
	}

	return net.JoinHostPort(host, strconv.Itoa(port))
}

// noRemoteWarning is the listener's warning, after where it listens,
// that no account may log in over SSH: none that may log in has a
// password (corevms's RemoteLoginPossible). A new authorization file's
// accounts have none, so a first multiuser system says so (the author's
// request, 2026-12-06).
const noRemoteWarning = "%GOVAX-W-NOREMOTE, no remote logins are permitted until remote accounts have passwords"

// noUnprivilegedWarning is noRemoteWarning in a system that refuses
// privileged accounts their remote logins (vax.multiuser.unprivileged,
// docs/SECURITY.md's S6-2): accounts have passwords, and each of them
// holds a privilege that controls the system or a system group's UIC.
const noUnprivilegedWarning = "%GOVAX-W-NOREMOTE, no account that has a password may log in remotely\n" +
	"-GOVAX-I-REASON, " + corevms.MultiuserUnprivilegedSetting + " is true"

// remoteWarning is the listener's warning that no account may log in
// remotely at now, from the authorization file f under the system's
// rules: noRemoteWarning, noUnprivilegedWarning when the rules alone
// keep every account out, or "" when an account may log in.
func remoteWarning(rules corevms.RemoteRules, f *uaf.File, now time.Time) string {
	switch {
	case rules.Possible(f, now):
		return ""
	case corevms.RemoteLoginPossible(f, now):
		return noUnprivilegedWarning
	}

	return noRemoteWarning
}

// alarmEvents are the "Auditable event" names of the listener's security
// alarms (docs/planning/PHASE-150 - operators and users.md, Decision 13;
// the names are govax's, unconfirmed).
var alarmEvents = map[breakin.AlarmKind]string{
	breakin.AlarmEvasion: "Network breakin detection",
	breakin.AlarmRefused: "Network login failure, break-in evasion",
}

// newChecker makes the break-in Checker every listener of sys shares
// (internal/breakin; docs/planning/PHASE-180 - web login dialog.md,
// Decision 4): the password check against the authorization file, the
// System's LGI_ parameters, event (if not nil) told of failures and
// evasions, and, with alarms, an evasion and a login refused under one
// raised as OPCOM's security alarms. With LGI_BRK_DISUSER, an evasion of
// an account's source disables the account (disableIntruder). The
// System is given the Checker as its intrusion database, for SHOW
// INTRUSION and DELETE/INTRUSION_RECORD (docs/planning/PHASE-184 - web
// terminal milestone.md, Decision 2).
func newChecker(sys *corevms.System, event func(string), alarms bool) (*breakin.Checker, error) {
	sg := sys.Sysgen

	checker, err := breakin.New(breakin.Config{
		Authenticate:        authenticator(sys.AuthorizationFile(), sys.RemoteRules().Check),
		ConsoleAuthenticate: authenticator(sys.AuthorizationFile(), corevms.CheckConsoleLogin),
		ConsoleExempt:       corevms.IsSystemAccount,
		Rules: breakin.Rules{
			Limit:  int(sg.LGIBrkLim),
			Window: time.Duration(sg.LGIBrkTmo) * time.Second,
			Hide:   time.Duration(sg.LGIHidTim) * time.Second,

			AccountLimit: accountFailures(),
		},
		Event: event,
		Alarm: checkerAlarm(sys, alarms),
	})
	if err != nil {
		return nil, err
	}

	sys.SetIntrusionDatabase(checker)

	return checker, nil
}

// checkerAlarm is what the Checker tells of an evasion's start and of a
// login refused under one: with alarms, OPCOM's security alarm; and
// under LGI_BRK_DISUSER, an evasion of an account's source disables the
// account (disableIntruder).
func checkerAlarm(sys *corevms.System, alarms bool) func(breakin.AlarmKind, string, string) {
	disuser, path := sys.Sysgen.LGIBrkDisuser, sys.AuthorizationFile()

	return func(kind breakin.AlarmKind, username, address string) {
		if kind == breakin.AlarmEvasion && username != "" && disuser {
			disableIntruder(path, username)
		}

		if alarms {
			sys.PostSecurityAlarm(alarmEvents[kind], username, address)
		}
	}
}

// disableIntruder sets DISUSER in username's account, whose source has
// become an intruder, under LGI_BRK_DISUSER (the Guide to System
// Security's 5.7.9): the account stays disabled until the system manager
// clears the flag with AUTHORIZE. The file is changed under its lock; a
// file with no such account, or one that can't be changed, is left as it
// is.
func disableIntruder(path, username string) {
	if path == "" {
		return
	}

	_ = uaf.Update(path, func(f *uaf.File) error {
		if r, ok := f.Find(username); ok {
			r.Flags |= uaf.FlagDISUSER
		}

		return nil
	})
}

// listener is a running listener, SSH's or the web's (weblistener.go).
type listener struct {
	srv  server
	done chan struct{}
}

// server is what a listener needs of its server, sshline's or webline's:
// Close stops it and closes the connections not yet logged in, and Wait
// waits for every connection to end.
type server interface {
	Close() error
	Wait()
}

// startListener starts the SSH listener of sys at address, its tries
// checked by checker (newChecker), and writes to out where it listens and
// the host key's fingerprint (and that the key was made, the first time).
// event, if not nil, is told of the listener's events
// (sshline.Config.Event).
func startListener(sys *corevms.System, address string, checker *breakin.Checker, out io.Writer, event func(string)) (*listener, error) {
	path, err := hostKeyFile()
	if err != nil {
		return nil, err
	}

	key, err := sshline.LoadHostKey(path)
	if err != nil {
		return nil, err
	}

	limits := configuredLoginLimits()

	srv, err := sshline.New(sshline.Config{
		LoginGrace:           limits.grace,
		MaxPending:           limits.pending,
		MaxPendingPerAddress: limits.perAddress,
		HostKey:              key.Signer,
		Checker:              checker,
		Login:                func(l *sshline.Line) error { return sys.PostLogin(l, l.Username()) },
		Banner:               sys.Announcement,
		MaxAuthTries:         int(sys.Sysgen.LGIRetryLim),
		Event:                event,
	})
	if err != nil {
		return nil, err
	}

	l, err := net.Listen("tcp", address)
	if err != nil {
		return nil, fmt.Errorf("can't listen for SSH logins at %s: %w", address, err)
	}

	if key.Made {
		fmt.Fprintf(out, "%%GOVAX-I-HOSTKEYMADE, a new SSH host key was made in %s\n", path)
	}

	fmt.Fprintf(out, "%%GOVAX-I-LISTENING, listening for SSH logins at %s\n", l.Addr())
	fmt.Fprintf(out, "-GOVAX-I-HOSTKEY, host key %s\n", key.Fingerprint)

	if f, err := uaf.Load(sys.AuthorizationFile()); err == nil {
		if warning := remoteWarning(sys.RemoteRules(), f, time.Now()); warning != "" {
			_, _ = io.WriteString(out, warning+"\n")
		}
	}

	ls := &listener{srv: srv, done: make(chan struct{})}

	go func() {
		defer close(ls.done)

		_ = srv.Serve(l)
	}()

	return ls, nil
}

// close stops the listener: no new connections, and those not yet
// logged in closed (a shutdown's first step).
func (ls *listener) close() {
	if ls == nil {
		return
	}

	_ = ls.srv.Close()
	<-ls.done
}

// wait waits, up to limit, for every connection to have ended, once the
// sessions are gone.
func (ls *listener) wait(limit time.Duration) {
	if ls == nil {
		return
	}

	done := make(chan struct{})

	go func() {
		ls.srv.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(limit):
	}
}

// authenticator is the listener's password check against the
// authorization file at path, read at each try (its writes are whole-file
// renames, so a read never sees half of one) under rules, a remote
// login's or the console's, its verdict as sshline's, a failure for an account that exists counted
// in the account (noteLoginFailure). A file that can't be read refuses
// everyone.
func authenticator(path string, rules loginRules) func(username, password string) sshline.AuthResult {
	return func(username, password string) sshline.AuthResult {
		if path == "" {
			return sshline.AuthRefused
		}

		f, err := uaf.Load(path)
		if err != nil {
			return sshline.AuthRefused
		}

		check := rules(f, username, password, time.Now())
		if check.Failed() {
			noteLoginFailure(path, username)
		}

		switch check {
		case corevms.RemoteOK:
			return sshline.AuthOK
		case corevms.RemoteWrongPassword:
			return sshline.AuthWrongPassword
		case corevms.RemoteUnknownUser:
			return sshline.AuthUnknownUser
		}

		return sshline.AuthRefused
	}
}

// loginRules is a login's rules over the authorization file: a remote
// login's (corevms.CheckRemoteLogin) or the console's
// (corevms.CheckConsoleLogin, under which a disabled SYSTEM may log in
// and an account with no password needs none).
type loginRules func(f *uaf.File, username, password string, now time.Time) corevms.RemoteCheck

// noteLoginFailure counts a failed login (corevms.RemoteCheck.Failed) in
// username's account, uaf.Record.LoginFailures, which its next
// interactive login reports. The file is changed under its lock, as
// AUTHORIZE changes it; a failure to change it loses only the count.
func noteLoginFailure(path, username string) {
	_ = uaf.Update(path, func(f *uaf.File) error {
		f.NoteLoginFailure(username)

		return nil
	})
}
