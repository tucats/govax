package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/credential"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/vmserrors"
)

// A run's connection (docs/planning/PHASE-177 - connections.md,
// Decisions 2 to 4): how `govax script` reaches the VMS a script types
// at. --connection names one; with none, the configuration key
// vax.script.connection does; with neither, it is the built-in "manual"
// connection, where the operator connects and leaves by hand. --command
// is an ad-hoc connection of its own (a host program, no CONNECT or
// DISCONNECT), and can't be given with --connection.
//
// A name is looked for as a file NAME.connection in the connections
// directory of the profile's root, then in govax's built-in library, as
// an INCLUDE is looked for beside the script and then in the library. So
// a developer's own simh.connection is the one used, and the library's
// is the example it was copied from. A name with a directory in it, or
// ending in .connection, is a host file's path.
//
// `govax script` finds the root without making it: a run with no root
// has only the library's connections.

// scriptConnectionKey is the configuration key naming the default
// connection.
const scriptConnectionKey = "vax.script.connection"

// defaultConnection is the connection a run uses when nothing names one.
const defaultConnection = "manual"

// connectionsDir is the directory of the root that holds a developer's
// connections.
const connectionsDir = "connections"

// scriptRoot is the profile's root if it exists, "" otherwise: the
// tests' (rootOverride), vax.root's, or the profile's default, as
// ensureRoot finds it, but never made.
func scriptRoot() string {
	root := rootOverride

	if root == "" {
		profileDir, err := profileDirectory()
		if err != nil {
			return ""
		}

		if root, err = rootPath(settings.Get(rootKey), profileDir, settings.ProfileName); err != nil {
			return ""
		}
	}

	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return ""
	}

	return root
}

// connectionName is the connection a run uses: --connection's, the
// configuration's, or the default.
func connectionName(option string) string {
	if name := strings.TrimSpace(option); name != "" {
		return name
	}

	if name := strings.TrimSpace(settings.Get(scriptConnectionKey)); name != "" {
		return name
	}

	return defaultConnection
}

// isConnectionPath says whether a connection's name is a host file's
// path: it has a directory in it, or it ends in .connection.
func isConnectionPath(name string) bool {
	return strings.ContainsAny(name, `/\`) || strings.HasSuffix(strings.ToLower(name), termscript.ConnectionSuffix)
}

// findConnection reads the connection a name names: a host file, or
// NAME.connection in the root's connections directory, or the library's.
func findConnection(name string) (*termscript.ConnectionFile, error) {
	if isConnectionPath(name) {
		return readConnectionFile(name)
	}

	if root := scriptRoot(); root != "" {
		path := filepath.Join(root, connectionsDir, name+termscript.ConnectionSuffix)

		cf, err := readConnectionFile(path)
		if err == nil || !errors.Is(err, fs.ErrNotExist) {
			return cf, err
		}
	}

	if cf, ok := termscript.LibraryConnection(name); ok {
		return cf, nil
	}

	where := "govax's library"
	if root := scriptRoot(); root != "" {
		where = rms.QuoteHost(filepath.Join(root, connectionsDir)) + " or govax's library"
	}

	return nil, fmt.Errorf("the connection %s isn't in %s, which has %s", name, where,
		strings.Join(termscript.LibraryConnections(), ", "))
}

// readConnectionFile reads a connection file on the host. An error that
// it isn't there wraps fs.ErrNotExist.
func readConnectionFile(path string) (*termscript.ConnectionFile, error) {
	src, err := os.ReadFile(path)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("the connection file %s isn't there: %w", rms.QuoteHost(path), fs.ErrNotExist)
	case err != nil:
		return nil, fmt.Errorf("the connection file %s can't be read", rms.QuoteHost(path))
	}

	return &termscript.ConnectionFile{Name: path, Src: string(src)}, nil
}

// loadConnection reads and loads a connection alone (with an empty
// script), showing a syntax error in it as SCRIPTSYNTAX.
func loadConnection(name string) (*termscript.ConnectionFile, *termscript.Connection, error) {
	cf, err := findConnection(name)
	if err != nil {
		return nil, nil, scriptFailure(err)
	}

	sc, err := parseScriptText("", "", "", cf)
	if err != nil {
		return nil, nil, err
	}

	return cf, sc.Connection, nil
}

// errBrowserTransport is the refusal of a connection by TRANSPORT
// BROWSER (docs/planning/PHASE-184 - web terminal milestone.md, subtask
// 6): a browser is driven only by the test harness, which govax itself
// doesn't hold, so such a script runs under tools/look, or a test.
func errBrowserTransport(command string, conn *termscript.Connection) error {
	return scriptFailure(fmt.Errorf("%s: the connection %s is a browser's (TRANSPORT BROWSER), which only the test harness drives: run the script with go run ./tools/look -script FILE",
		command, conn.Name))
}

// passwordTerminal is where a run's passwords are asked for: the host
// terminal, standard input with its echo off and the prompts on standard
// error, so they stay out of anything standard output is piped to. A test
// gives its own.
var passwordTerminal = func() credential.Terminal { return credential.Operator(os.Stdin, os.Stderr) }

// askPasswords asks for the passwords the script's login dialogs type
// (Script.Passwords), once each, before the run (docs/planning/PHASE-177
// - connections.md, Decision 5), and returns the store holding them; nil,
// with nothing asked, when the script types none. With no one at a
// terminal, or the asking ended (Ctrl/D), the run is refused:
// SCRIPTPWD, with the reason.
func askPasswords(name string, sc *termscript.Script) (*credential.Store, error) {
	store, err := askAccounts(sc.Connection, sc.Passwords())
	if err != nil {
		return nil, scriptFailure(vmserrors.Wrap(vmserrors.GOVAX_SCRIPTPWD, vmserrors.Reason(err.Error()), name))
	}

	return store, nil
}

// askAccounts asks for the accounts' passwords, once each, on the
// operator's terminal, naming the connection c (VMS when nil) as where
// they are for, and returns the store holding them: nil, with nothing
// asked, for no accounts. The error is the asking's: no one at a
// terminal, or the asking ended.
func askAccounts(c *termscript.Connection, accounts []string) (*credential.Store, error) {
	if len(accounts) == 0 {
		return nil, nil
	}

	where := "VMS"
	if c != nil {
		where = c.Name
	}

	store, err := credential.New()
	if err == nil {
		err = credential.Ask(store, where, accounts, passwordTerminal())
	}

	if err != nil {
		if store != nil {
			store.Forget()
		}

		return nil, err
	}

	return store, nil
}
