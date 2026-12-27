package hostlock

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Who holds a lock (docs/planning/PHASE-207 - container locking.md,
// Decision 13).
//
// The host's lock says only that a file is locked, not by whom. So a
// process that takes a lock writes a small file, a record, naming itself,
// in a directory all of one user's govax processes share (Process), and
// deletes it with the lock. A process that is refused reads the records
// to tell the operator who has the file (Holders).
//
// A record decides nothing. Only the host's lock says whether a file is
// in use, and records are read only once it has refused. One left behind
// by a crash is therefore harmless; Holders deletes it when it finds that
// its process is gone.

// Process describes this process to those its locks refuse.
type Process struct {
	// Directory is where the records go; "" for none kept or read.
	Directory string

	// Profile is govax's profile, and Command the kind of command it runs
	// ("console", "tape", ...). Never the command line, which may hold what
	// isn't for others.
	Profile, Command string

	// Trace, if not nil, is told of each lock taken and released, in words.
	// Any goroutine may call it.
	Trace func(text string)
}

// Holder is a process that holds a lock, as its record says.
type Holder struct {
	PID     int       `json:"pid"`
	Host    string    `json:"host"`
	Profile string    `json:"profile,omitempty"`
	Command string    `json:"command,omitempty"`
	Path    string    `json:"path"`
	Shared  bool      `json:"shared,omitempty"`
	Since   time.Time `json:"since"`
}

// maxRecord is the most of a record that is read.
const maxRecord = 16 << 10

// longWait is how long Wait waits before it says so.
var longWait = 5 * time.Second

// process is what this process's records say, and longWaitTold what is
// told of a long wait. They belong to the process, as its host locks do:
// cmd/govax sets them once, as it starts.
var (
	processMu    sync.Mutex
	process      Process
	longWaitTold func(path string, holders []Holder)
	sequence     int
)

// SetProcess says what this process's records are to say. Until it is
// called no record is written, and Holders finds none.
func SetProcess(p Process) {
	processMu.Lock()
	defer processMu.Unlock()

	process = p
}

// OnLongWait gives the function told, once for each, of a Wait that has
// lasted 5 seconds: the file, and who holds it. It is called on a
// goroutine of its own, while the one that called Wait still waits.
func OnLongWait(told func(path string, holders []Holder)) {
	processMu.Lock()
	defer processMu.Unlock()

	longWaitTold = told
}

func reportLongWait(path string) {
	processMu.Lock()
	told := longWaitTold
	processMu.Unlock()

	if told != nil {
		told(path, Holders(path))
	}
}

// trace tells Process.Trace, if there is one, what was done to path.
func trace(what, path string) {
	processMu.Lock()
	told := process.Trace
	processMu.Unlock()

	if told != nil {
		told(what + ` "` + path + `"`)
	}
}

// writeRecord writes this process's record of its lock on f, and returns
// the record's path. A record that can't be written is no reason to
// refuse the lock: "".
func writeRecord(f *os.File, path string, mode Mode) string {
	processMu.Lock()
	p := process
	sequence++
	n := sequence
	processMu.Unlock()

	if p.Directory == "" {
		return ""
	}

	id, err := fileID(f)
	if err != nil {
		return ""
	}

	if full, err := filepath.Abs(path); err == nil {
		path = full
	}

	host, _ := os.Hostname()

	text, err := json.Marshal(Holder{PID: os.Getpid(), Host: host, Profile: p.Profile, Command: p.Command,
		Path: path, Shared: mode == Shared, Since: time.Now()})
	if err != nil {
		return ""
	}

	if err := os.MkdirAll(p.Directory, 0o700); err != nil {
		return ""
	}

	record := filepath.Join(p.Directory, fmt.Sprintf("%s-%d-%d.json", id, os.Getpid(), n))
	if err := os.WriteFile(record, text, 0o600); err != nil {
		return ""
	}

	return record
}

func removeRecord(record string) {
	if record != "" {
		_ = os.Remove(record)
	}
}

// Holders are the processes whose records say they hold the file at path,
// the longest first. None means not known: another host user's govax,
// another program, or a govax without records. A record of a process of
// this host that no longer runs is deleted.
func Holders(path string) []Holder {
	processMu.Lock()
	dir := process.Directory
	processMu.Unlock()

	if dir == "" {
		return nil
	}

	f, err := os.Open(path)
	if err != nil {
		return nil
	}

	defer f.Close()

	id, err := fileID(f)
	if err != nil {
		return nil
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	here, _ := os.Hostname()

	var holders []Holder

	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), id+"-") || !e.Type().IsRegular() {
			continue
		}

		record := filepath.Join(dir, e.Name())

		h, ok := readRecord(record)
		if !ok {
			continue
		}

		if h.Host == here && !processRuns(h.PID) {
			removeRecord(record)

			continue
		}

		holders = append(holders, h)
	}

	sort.SliceStable(holders, func(i, j int) bool { return holders[i].Since.Before(holders[j].Since) })

	return holders
}

func readRecord(path string) (Holder, bool) {
	f, err := os.Open(path)
	if err != nil {
		return Holder{}, false
	}

	defer f.Close()

	text, err := io.ReadAll(io.LimitReader(f, maxRecord))
	if err != nil {
		return Holder{}, false
	}

	var h Holder
	if json.Unmarshal(text, &h) != nil || h.PID <= 0 {
		return Holder{}, false
	}

	return h, true
}
