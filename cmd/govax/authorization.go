package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/uaf"
	"github.com/tucats/govax/internal/vmserrors"
)

// loginUser is --user's account, "" for SYSTEM (docs/planning/PHASE-95 -
// authentication.md, Decision 6).
var loginUser string

// loginAccount is the account process 1 logs in as: --user's, in
// capitals, or SYSTEM.
func loginAccount() string {
	if name := strings.ToUpper(strings.TrimSpace(loginUser)); name != "" {
		return name
	}

	// No --user saved, so let's check to see if there was an environment
	// variable set for the default user. If so, use that.
	defaultUser := strings.ToUpper(strings.TrimSpace(os.Getenv("GOVAX_DEFAULT_USER")))
	if defaultUser != "" {
		return defaultUser
	}

	// No --user saved, and no environment variable set, so let's check to see if there
	// is a configuration setting for the default user. If so, use that.
	defaultUser = strings.ToUpper(strings.TrimSpace(settings.Get("vax.default.user")))
	if defaultUser != "" {
		return defaultUser
	}

	// No --user saved, no environment variable set, and no configuration setting, so
	// let's just use the default username of the SYSTEM authorization record..
	return uaf.SystemRecord().Username
}

// checkLogin is LOGINOUT's check of username's account before anything
// runs, and returns its record: one the file doesn't have, or one with
// DISUSER, is its message on out ("%LOGIN-F-DISUSER, account is
// disabled") and an error already shown, which makes govax exit with
// status 1. SYSTEM alone is let past DISUSER, as the console lets it in
// (corevms's ConsoleLoginRecord); its record keeps the flag, so that the
// caller can say so. No password is asked, whether the account has one or not:
// whoever starts govax at the host is trusted to be any account, in a
// multiuser system as in single-user govax (the author's request,
// 2026-12-06, which reversed docs/planning/PHASE-95 - authentication.md,
// Decision 6's "The password"). A password guards remote logins alone
// (corevms's CheckRemoteLogin).
func checkLogin(path, username string, out io.Writer) (uaf.Record, error) {
	f, err := uaf.Load(path)
	if err != nil {
		return uaf.Record{}, err
	}

	r, err := corevms.ConsoleLoginRecord(f, username, time.Now())
	if err != nil {
		var le *corevms.LoginError
		if errors.As(err, &le) {
			fmt.Fprintln(out, le.Shown())
		} else {
			fmt.Fprintln(out, "%"+err.Error())
		}

		return uaf.Record{}, vmserrors.InhibitMessage(err)
	}

	return r, nil
}

// checkConsoleAccount is a multiuser system's check of the account
// logged in at the console: it must be authorized SYSPRV or SETPRV, so
// that its process can be given SYSPRV, which shutting the system down
// takes (LOGOUT at the console; corevms's ruleShutdown). An account that
// can't shut the system down can't start it (the author's request,
// 2026-12-06).
func checkConsoleAccount(r uaf.Record) error {
	var mask uaf.Privileges

	for _, name := range []string{"SYSPRV", "SETPRV"} {
		if bit, ok := uaf.PrivilegeBit(name); ok {
			mask |= 1 << bit
		}
	}

	if r.Privileges&mask != 0 {
		return nil
	}

	return fmt.Errorf("--multiuser needs a console account that can shut the system down: "+
		"%s is authorized neither SYSPRV nor SETPRV (give --user such an account, or AUTHORIZE MODIFY %s/PRIVILEGES=SYSPRV)",
		r.Username, r.Username)
}

// authorizationFile, when set, is the authorization file's path in place
// of vax.authorization.file's and the default: the tests' (TestMain
// gives each run a temporary one), never the author's own.
var authorizationFile string

// ensureAuthorizationFile returns the authorization file's host path
// (authorizationFile, else vax.authorization.file, "~/" the home
// directory and a relative path from the profile's root, else
// sysuaf.json in the root), making the file with
// uaf.Default's accounts if it isn't there (docs/planning/PHASE-95 -
// authentication.md, Decision 2). A file that exists but can't be read
// is an error naming the file and the line.
func ensureAuthorizationFile() (string, error) {
	path := authorizationFile
	if path == "" {
		path = strings.TrimSpace(settings.Get("vax.authorization.file"))
	}

	if path == "" {
		path = defaultAuthorizationFile()
	}

	path, err := fromRoot(path)
	if err != nil {
		return "", err
	}

	if _, err := uaf.Ensure(path); err != nil {
		return "", err
	}

	return path, nil
}
