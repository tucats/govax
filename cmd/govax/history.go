package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/ergochat/readline"
)

// The prompt's command history, one for each of its modes: the console's
// $, the debugger's DBG>, and the assembler's ASM>. Each mode recalls its
// own commands, so the debugger's don't come back at the console's prompt
// after EXIT, nor the console's at DBG>; each is kept between sessions in
// a file of its own, in a historyStore: the account's files on a govax
// volume (historyvol.go), or the host's files in ~/.govax when there is no
// volume to keep them on (hostHistory).
//
// readline keeps one history, in memory, which it adds each line read to.
// It can switch history files (SetHistoryPath), but then starts the new
// history empty, and switching whole configurations reloads a file over
// what it has. So govax keeps the files itself: readline has no history
// file, each mode's lines are kept here and added to its file as they are
// read, and when the mode changes, readline's history is emptied and
// filled again with the new mode's lines.

// historyLimit is how many of a mode's commands are kept, as readline's
// own default limit.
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
// script) they are kept in memory only, and readline keeps its single
// in-memory history of every mode's lines.
type modeHistories struct {
	store   historyStore
	lines   map[string][]string
	loaded  map[string]bool
	current string
	started bool
}

// newModeHistories returns the histories kept in store, or none if store
// is nil.
func newModeHistories(store historyStore) *modeHistories {
	return &modeHistories{store: store, lines: map[string][]string{}, loaded: map[string]bool{}}
}

// recaller is the part of readline's Instance the histories fill: its
// in-memory history.
type recaller interface {
	ResetHistory()
	SaveToHistory(content string) error
}

var _ recaller = (*readline.Instance)(nil)

// use makes mode's history the one rl recalls, if it isn't already.
func (h *modeHistories) use(rl recaller, mode string) {
	if h.store == nil || (h.started && mode == h.current) {
		return
	}

	h.started, h.current = true, mode

	rl.ResetHistory()

	for _, line := range h.load(mode) {
		_ = rl.SaveToHistory(line)
	}
}

// load returns mode's lines, read from its file the first time. A file
// grown past the limit is cut back to its last lines.
func (h *modeHistories) load(mode string) []string {
	if h.loaded[mode] || h.store == nil {
		return h.lines[mode]
	}

	h.loaded[mode] = true

	lines := h.store.load(mode)

	if len(lines) > historyLimit {
		lines = lines[len(lines)-historyLimit:]
		h.store.replace(mode, lines)
	}

	h.lines[mode] = lines

	return lines
}

// add records line, just read at the current mode's prompt (its caller
// adds it to readline's history), and adds it to the mode's file.
func (h *modeHistories) add(line string) { h.addTo(h.current, line) }

// addTo records line, just read at mode's prompt, and adds it to the
// mode's file.
func (h *modeHistories) addTo(mode, line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}

	lines := append(h.load(mode), line)
	if len(lines) > historyLimit {
		lines = lines[len(lines)-historyLimit:]
	}

	h.lines[mode] = lines

	if h.store != nil {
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

// consoleRecall is process 1's DCL recall buffer (dclshell's recall.go):
// the console mode's history. What DCL stores in it goes into readline's
// history too, so that the up arrow recalls it; RECALL numbers the newest
// of it, and RECALL/ERASE empties both, and the history's file, since
// the DCL Dictionary advises erasing it after a password has been typed
// (docs/planning/PHASE-143 - terminal line editing.md, Decision 7).
type consoleRecall struct {
	rl recaller
	h  *modeHistories
}

func (r consoleRecall) Lines() []string { return r.h.load("") }

func (r consoleRecall) Add(line string) {
	_ = r.rl.SaveToHistory(line)
	r.h.add(line)
}

func (r consoleRecall) Erase() {
	r.rl.ResetHistory()
	r.h.erase("")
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
// RECALL/ERASE empties it and its file, as consoleRecall does. It is
// process 1's at a driven single-user console, and the operator's
// session's at a multiuser system's console.
type historyRecall struct{ h *modeHistories }

func (r historyRecall) Lines() []string { return r.h.load("") }

func (r historyRecall) Add(line string) { r.h.addTo("", line) }

func (r historyRecall) Erase() { r.h.erase("") }

// promptHistories are the debugger's and the assembler's histories as
// the driven console's reading loop recalls them (console.PromptHistory).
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
