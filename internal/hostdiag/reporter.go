package hostdiag

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/tucats/govax/internal/hostlock"
	"github.com/tucats/govax/internal/vmserrors"
)

// Reporter makes reports, logs them, and gives back what the console is to
// show. Any goroutine may use it. A nil Reporter reports nothing.
type Reporter struct {
	// Log is the host log, nil for none.
	Log *Log

	// Profile is this session's, which a holder's is compared with.
	Profile string

	// LogOnly keeps reports off the console: a one-shot command's, whose
	// output must stay what the command writes.
	LogOnly bool

	// Now is the host's clock, time.Now when nil.
	Now func() time.Time

	mu   sync.Mutex
	told map[string]*told
}

func (r *Reporter) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}

	return time.Now()
}

// told is a file's lock as it was last reported.
type told struct {
	state   string // who held it
	repeats int    // refusals since, not reported
	when    time.Time
}

// repeatAfter is how long an unchanged lock stays unreported: long enough
// that no user can fill the console, short enough that an operator who
// tries again later is told again.
const repeatAfter = 5 * time.Minute

// Locked reports that the file at path is locked, so that why (a clause:
// "the queue manager cannot run in this session"). It returns the lines
// for the console: nil for a repeat, or when the console isn't to be told.
func (r *Reporter) Locked(path, why string) []string {
	if r == nil {
		return nil
	}

	path = full(path)
	holders := hostlock.Holders(path)
	lines := append([]string{"%" + vmserrors.New(vmserrors.GOVAX_HOSTLOCK, quote(path)).Error(), reason(why)}, r.holderLines(holders)...)

	var state strings.Builder

	for _, h := range holders {
		fmt.Fprintf(&state, "%s/%d/%d ", h.Host, h.PID, h.Since.UnixNano())
	}

	return r.report("lock "+path, state.String(), lines)
}

// Obtained says that the lock on path was taken, so that a later refusal
// is news again.
func (r *Reporter) Obtained(path string) {
	if r == nil {
		return
	}

	path = full(path)

	r.mu.Lock()
	t := r.told["lock "+path]
	delete(r.told, "lock "+path)
	r.mu.Unlock()

	if t != nil {
		r.Log.Write(repeated(t.repeats, "%"+vmserrors.New(vmserrors.GOVAX_HOSTFREE, quote(path)).Error())...)
	}
}

// NoLocks reports that the file at path is in use without a lock, since
// its file system has none, once for each file.
func (r *Reporter) NoLocks(path string) []string {
	if r == nil {
		return nil
	}

	path = full(path)

	return r.report("none "+path, "", []string{
		"%" + vmserrors.New(vmserrors.GOVAX_NOLOCK, quote(path)).Error(),
		reason("its file system has no locks"),
	})
}

// Waiting reports a wait for the lock on path that has lasted, the
// holders found already (hostlock.OnLongWait).
func (r *Reporter) Waiting(path string, holders []hostlock.Holder) []string {
	if r == nil {
		return nil
	}

	lines := append([]string{"%" + vmserrors.New(vmserrors.GOVAX_HOSTWAIT, quote(path)).Error()}, r.holderLines(holders)...)

	r.Log.Write(lines...)

	if r.LogOnly {
		return nil
	}

	return lines
}

// Detail logs a lock taken or released, for --log host.
func (r *Reporter) Detail(text string) {
	if r != nil {
		r.Log.Write(printable(text))
	}
}

// report logs lines and returns them for the console, unless what they are
// about, key, was last reported in the same state.
func (r *Reporter) report(key, state string, lines []string) []string {
	r.mu.Lock()

	last := r.told[key]
	if last != nil && last.state == state && r.now().Sub(last.when) < repeatAfter {
		last.repeats++
		r.mu.Unlock()

		return nil
	}

	if r.told == nil {
		r.told = map[string]*told{}
	}

	r.told[key] = &told{state: state, when: r.now()}
	r.mu.Unlock()

	repeats := 0
	if last != nil {
		repeats = last.repeats
	}

	r.Log.Write(repeated(repeats, lines...)...)

	if r.LogOnly {
		return nil
	}

	return lines
}

// repeated is lines after one that counts the refusals not reported.
func repeated(n int, lines ...string) []string {
	if n == 0 {
		return lines
	}

	return append([]string{fmt.Sprintf("(the last lock was refused %d more times)", n)}, lines...)
}

// HolderLines are the lines that say who holds the lock on path.
func (r *Reporter) HolderLines(path string) []string { return r.holderLines(hostlock.Holders(path)) }

func (r *Reporter) holderLines(holders []hostlock.Holder) []string {
	if len(holders) == 0 {
		return []string{reason("the holder of the lock is not known")}
	}

	lines := make([]string, 0, len(holders))
	for _, h := range holders {
		lines = append(lines, "-"+vmserrors.New(vmserrors.GOVAX_HOLDER, r.holder(h)).Error())
	}

	return lines
}

// holder is h as the HOLDER message names it: its profile and host only
// when they aren't this session's.
func (r *Reporter) holder(h hostlock.Holder) string {
	text := fmt.Sprintf("process %d", h.PID)

	if h.PID == os.Getpid() {
		text = "this process"
	}

	if h.Command != "" {
		text += " (" + printable(h.Command) + ")"
	}

	if here, _ := os.Hostname(); h.Host != "" && h.Host != here {
		text += " on " + printable(h.Host)
	}

	if h.Profile != "" && h.Profile != r.Profile {
		text += ", profile " + printable(h.Profile)
	}

	return text + ", since " + vmsTime(h.Since.Local(), "15:04")
}

// full is path in full, so that the log says which file it was, and a file
// spelled another way is no new one to report.
func full(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}

	return path
}

func reason(why string) string { return "-GOVAX-I-REASON, " + why }

func quote(path string) string { return `"` + printable(path) + `"` }

// printable is s with its control characters made "?", so that a file's
// name can't write to the console's terminal or begin a line of the log.
func printable(s string) string {
	return strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return '?'
		}

		return c
	}, s)
}
