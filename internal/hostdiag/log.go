package hostdiag

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// LogName is the host log's name in the profile's root.
const LogName = "govax-host.log"

// maxLog is the size past which a log is renamed and a new one begun.
const maxLog = 1 << 20

// Log is the host log. Any goroutine may write it. A nil Log takes
// nothing.
type Log struct {
	path string
	also func(line string)
	max  int64

	mu sync.Mutex
}

// NewLog is the log at path. also, if not nil, is given each line too.
func NewLog(path string, also func(line string)) *Log {
	return &Log{path: path, also: also, max: maxLog}
}

// Write appends lines, each after the time and this process's ID, in one
// write to a file opened to append, so that another session's lines go
// before them or after. A log that can't be written is no reason to stop
// what is being reported: the lines are lost.
func (l *Log) Write(lines ...string) {
	if l == nil || len(lines) == 0 {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	var text strings.Builder

	when := vmsTime(time.Now(), "15:04:05")

	for _, line := range lines {
		fmt.Fprintf(&text, "%s [%d] %s\n", when, os.Getpid(), line)

		if l.also != nil {
			l.also(line)
		}
	}

	// Two sessions that find the log full together may both rename it; the
	// second's loses the first's old log, never the new lines.
	if info, err := os.Lstat(l.path); err == nil && info.Size() > l.max {
		_ = os.Rename(l.path, l.path+".old")
	}

	f, err := os.OpenFile(l.path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return
	}

	defer f.Close()

	_, _ = f.WriteString(text.String())
}

// vmsTime is t as VMS writes a date, with the time in clock's form.
func vmsTime(t time.Time, clock string) string {
	return strings.ToUpper(t.Format("2-Jan-2006 " + clock))
}
