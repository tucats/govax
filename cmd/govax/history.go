package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The prompt's command history, one for each of its modes: the console's
// $, the debugger's DBG>, and the assembler's ASM>. Each mode recalls its
// own commands, so the debugger's don't come back at the console's prompt
// after EXIT, nor the console's at DBG>; each is kept between sessions in
// a file of its own, in a historyStore: the account's files on a govax
// volume (historyvol.go), or the host's files in ~/.govax when there is no
// volume to keep them on (hostHistory). Each mode's lines are read from
// its file at its first use, and added to it as they are read: DCL's as
// its recall buffer (historyRecall), the others' as the reading loop's
// (promptHistories).

//
// # What the files leave out
//
// DCL's recall buffer holds what VMS's does: every command, and each
// reply to an INQUIRE. Some of those are passwords: AUTHORIZE takes a
// whole command on its line, /PASSWORD=value and all, and a command
// procedure asks for a password with INQUIRE. The DCL Dictionary's
// advice is RECALL/ERASE after typing one, which is enough where the
// buffer ends with the session. govax's files outlast it, on the host or
// a volume, so they leave those lines out (docs/SECURITY.md, finding
// S6-9): a command with a /PASSWORD value (holdsPassword) and every
// INQUIRE reply are recalled in the session that typed them and never
// written. A file from an earlier govax loses such commands when it is
// first read.

// passwordQualifier matches a /PASSWORD qualifier with a value, PASSWORD
// shortened as far as /PA: "/PASSWORD=", "/pass = ", "/PASSW:". It
// doesn't match /NOPASSWORD, which has no value, or /PAGE and /PARITY,
// which aren't PASSWORD's beginnings.
var passwordQualifier = regexp.MustCompile(`(?i)/\s*PA(S(S(W(O(R(D)?)?)?)?)?)?\s*[=:]`)

// holdsPassword reports whether line, a command, gives a password as a
// qualifier's value, so that the history files leave it out.
func holdsPassword(line string) bool { return passwordQualifier.MatchString(line) }

// historyLimit is how many of a mode's commands are kept.
const historyLimit = 500

// historyStore is where the modes' histories are kept between sessions.
// A mode is "" (the console), "debug", or "asm".
type historyStore interface {
	// load returns mode's lines, oldest first; none if it has no file.
	load(mode string) []string

	// add adds line at the end of mode's file, making the file if need
	// be.
	add(mode, line string)

	// replace makes mode's file lines, cutting back one grown past
	// historyLimit.
	replace(mode string, lines []string)
}

// modeHistories are the prompt modes' histories. With no store (a test's
// script) they are kept in memory only.
type modeHistories struct {
	store  historyStore
	lines  map[string][]string
	loaded map[string]bool
}

// newModeHistories returns the histories kept in store, or none if store
// is nil.
func newModeHistories(store historyStore) *modeHistories {
	return &modeHistories{store: store, lines: map[string][]string{}, loaded: map[string]bool{}}
}

// load returns mode's lines, read from its file the first time. A file
// grown past the limit is cut back to its last lines.
func (h *modeHistories) load(mode string) []string {
	if h.loaded[mode] || h.store == nil {
		return h.lines[mode]
	}

	h.loaded[mode] = true

	read := h.store.load(mode)

	// A file an earlier govax wrote may hold a command with a password.
	lines := slices.DeleteFunc(slices.Clone(read), holdsPassword)

	if len(lines) > historyLimit {
		lines = lines[len(lines)-historyLimit:]
	}

	if len(lines) != len(read) {
		h.store.replace(mode, lines)
	}

	h.lines[mode] = lines

	return lines
}

// addTo records line, just read at mode's prompt, and adds it to the
// mode's file, unless it is a command that holds a password.
func (h *modeHistories) addTo(mode, line string) {
	h.remember(mode, line, !holdsPassword(line))
}

// remember records line for this session's recall, and, if file, adds it
// to the mode's file for the next session's.
func (h *modeHistories) remember(mode, line string, file bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}

	lines := append(h.load(mode), line)
	if len(lines) > historyLimit {
		lines = lines[len(lines)-historyLimit:]
	}

	h.lines[mode] = lines

	if file && h.store != nil {
		h.store.add(mode, line)
	}
}

// erase empties mode's history and its file.
func (h *modeHistories) erase(mode string) {
	h.lines[mode], h.loaded[mode] = nil, true

	if h.store != nil {
		h.store.replace(mode, nil)
	}
}

// hostHistory keeps the histories in host files: the console's at console
// (~/.govax/history.txt), and each other mode's beside it (modeHistory).
type hostHistory struct{ console string }

// load reads mode's file's lines.
func (h hostHistory) load(mode string) []string {
	data, err := os.ReadFile(modeHistory(h.console, mode))
	if err != nil {
		return nil
	}

	var lines []string

	for _, l := range strings.Split(string(data), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}

	return lines
}

// add appends line to mode's file.
func (h hostHistory) add(mode, line string) {
	path := modeHistory(h.console, mode)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}

	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}

	_, _ = f.WriteString(line + "\n")
	_ = f.Close()
}

// replace writes mode's file anew.
func (h hostHistory) replace(mode string, lines []string) {
	_ = os.WriteFile(modeHistory(h.console, mode), []byte(strings.Join(lines, "\n")+"\n"), 0o600)
}

// historyRecall is a DCL session's recall buffer kept in the histories
// (docs/planning/PHASE-152 - one footing.md, D.3): the console mode's,
// read from its file at first use and added to as commands are typed, so
// that the up arrow and RECALL reach commands typed in earlier runs.
// RECALL/ERASE empties it and its file, since the DCL Dictionary advises
// erasing it after a password has been typed (docs/planning/PHASE-143 -
// terminal line editing.md, Decision 7). It is process 1's in
// single-user govax, and the operator's session's at a multiuser
// system's console.
type historyRecall struct{ h *modeHistories }

func (r historyRecall) Lines() []string { return r.h.load("") }

func (r historyRecall) Add(line string) { r.h.addTo("", line) }

// AddReply stores an INQUIRE's reply for this session's recall only
// (dclshell.ReplyRecall): a reply is what a procedure asked for, often a
// password, and no command to run again in a later session.
func (r historyRecall) AddReply(line string) { r.h.remember("", line, false) }

func (r historyRecall) Erase() { r.h.erase("") }

// promptHistories are the debugger's and the assembler's histories as
// the console's reading loop recalls them (console.PromptHistory).
type promptHistories struct{ h *modeHistories }

func (p promptHistories) Lines(mode string) []string { return p.h.load(mode) }

func (p promptHistories) Add(mode, line string) { p.h.addTo(mode, line) }

// lazyHistory is a historyStore chosen at its first use, by make: for a
// session whose login directory (SYS$LOGIN), where the store may be,
// isn't defined until its DCL has logged it in. make may return nil, for
// none.
type lazyHistory struct {
	make  func() historyStore
	store historyStore
	made  bool
}

// get is the store, made the first time.
func (l *lazyHistory) get() historyStore {
	if !l.made {
		l.made, l.store = true, l.make()
	}

	return l.store
}

func (l *lazyHistory) load(mode string) []string {
	if s := l.get(); s != nil {
		return s.load(mode)
	}

	return nil
}

func (l *lazyHistory) add(mode, line string) {
	if s := l.get(); s != nil {
		s.add(mode, line)
	}
}

func (l *lazyHistory) replace(mode string, lines []string) {
	if s := l.get(); s != nil {
		s.replace(mode, lines)
	}
}
