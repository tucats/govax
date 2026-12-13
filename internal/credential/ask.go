package credential

import (
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// Terminal is where the operator is asked for passwords: the host
// terminal govax runs at (Operator), or a test's stand-in.
type Terminal interface {
	// Writer takes the prompts.
	io.Writer

	// IsTerminal reports whether someone is at a terminal to answer.
	IsTerminal() bool

	// ReadPassword reads one line without echoing it and gives it back
	// without its line end, in a slice the caller then owns.
	ReadPassword() ([]byte, error)
}

// operator is the host terminal: answers read from in, prompts written to
// out.
type operator struct {
	in  *os.File
	out io.Writer
}

// Operator is the host terminal govax runs at as a Terminal: answers read
// from in (standard input, normally), echo turned off while each is
// typed, and prompts written to out.
func Operator(in *os.File, out io.Writer) Terminal {
	return operator{in: in, out: out}
}

func (o operator) Write(p []byte) (int, error) { return o.out.Write(p) }

func (o operator) IsTerminal() bool { return term.IsTerminal(int(o.in.Fd())) }

// ReadPassword turns the terminal's echo off for the line and back on
// after it (golang.org/x/term), Ctrl/C still interrupting.
func (o operator) ReadPassword() ([]byte, error) {
	return term.ReadPassword(int(o.in.Fd()))
}

// NoTerminalError refuses a run that logs in when no one is at a terminal
// to give its passwords.
type NoTerminalError struct {
	// Accounts are the accounts whose passwords were wanted, in
	// capitals, in the order the run names them.
	Accounts []string

	// Connection is the connection's name.
	Connection string
}

func (e *NoTerminalError) Error() string {
	return "the run logs in as " + andList(e.Accounts) + " and no one is at a terminal to give " + pronoun(e.Accounts)
}

// andList joins names as prose: "A", "A and B", "A, B, and C".
func andList(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	case 2:
		return names[0] + " and " + names[1]
	}

	return strings.Join(names[:len(names)-1], ", ") + ", and " + names[len(names)-1]
}

// pronoun is "its password" for one account, "their passwords" for more.
func pronoun(names []string) string {
	if len(names) == 1 {
		return "its password"
	}

	return "their passwords"
}

// Ask asks the operator at t for each account's password, in the order
// given, once each, and puts it in s: "Password for SYSTEM on simh: ",
// the answer unechoed, then a line end, since the Return typed wasn't
// echoed either. An account s already holds isn't asked again. With no
// terminal at t, nothing is asked and the error is a *NoTerminalError
// naming the accounts. An answer that can't be read (the end of input:
// Ctrl/D) ends the asking with an error; an empty answer is taken as it
// is, for VMS to refuse or accept.
func Ask(s *Store, connection string, accounts []string, t Terminal) error {
	var wanted []string

	seen := map[string]bool{}

	for _, account := range accounts {
		name := accountKey(account)
		if name == "" || seen[name] || s.Has(name) {
			continue
		}

		seen[name] = true

		wanted = append(wanted, name)
	}

	if len(wanted) == 0 {
		return nil
	}

	if !t.IsTerminal() {
		return &NoTerminalError{Accounts: wanted, Connection: connection}
	}

	for _, name := range wanted {
		if _, err := fmt.Fprintf(t, "Password for %s on %s: ", name, connection); err != nil {
			return err
		}

		password, err := t.ReadPassword()

		// The line end goes out even when the read failed, so whatever
		// govax writes next starts a line of its own.
		fmt.Fprintln(t)

		if err != nil {
			clear(password)

			return fmt.Errorf("no password given for %s: %w", name, err)
		}

		if err := s.Put(name, password); err != nil {
			return err
		}
	}

	return nil
}
