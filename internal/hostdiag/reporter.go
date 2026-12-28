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

// ProcessFailed reports that a process was ended because govax failed
// while carrying out something for it: pid and user say whose, pc where
// its code was, outcome what was done about it (a clause: "its image
// was ended in user mode with SS$_BUGCHECK"), and cause govax's own
// error, which no user is shown. It returns the lines for the console:
// nil for a repeat, or when the console isn't to be told.
//
// A program that fails in a loop mustn't fill the console or the log, so
// one kind of failure of one user's is reported once and then counted,
// until repeatAfter has passed. The kind is the cause with its numbers
// left out (failureKind): the same failure at another stack pointer is
// the same kind. A user who has had maxFailureKinds kinds reported in
// that time has any further kind counted together, as one more.
func (r *Reporter) ProcessFailed(pid uint32, user string, pc uint32, outcome, cause string) []string {
	if r == nil {
		return nil
	}

	lines := []string{
		"%" + vmserrors.New(vmserrors.GOVAX_PROCFAIL, fmt.Sprintf("%08X", pid), printable(user), fmt.Sprintf("%08X", pc)).Error(),
		reason(outcome),
		"-GOVAX-I-CAUSE, " + printable(cause),
	}

	prefix := "fail " + user + " "
	key := prefix + failureKind(cause)

	if r.failureKinds(prefix, key) >= maxFailureKinds {
		key = prefix + "(others)"
	}

	return r.reportCounted(key, "", "(the same kind of failure happened %d more times)", lines)
}

// maxFailureKinds is how many kinds of failure one user has reported
// apart within repeatAfter.
const maxFailureKinds = 8

// failureKinds forgets the failures told under prefix (a user's) longer
// ago than repeatAfter, and returns how many are left, not counting key's
// own: the kinds lately reported for that user.
func (r *Reporter) failureKinds(prefix, key string) int {
	r.mu.Lock()
	defer r.mu.Unlock()

	n := 0

	for k, t := range r.told {
		if !strings.HasPrefix(k, prefix) {
			continue
		}

		// One left out since is still to be counted in the log; it goes
		// when its own kind is next reported.
		if r.now().Sub(t.when) >= repeatAfter && t.repeats == 0 {
			delete(r.told, k)

			continue
		}

		if k != key {
			n++
		}
	}

	return n
}

// failureKind is a failure's cause with its numbers left out, each run of
// digits (and of the hexadecimal digits beside them) a single "#": what
// two failures at the same place in govax have in common.
func failureKind(cause string) string {
	var kind strings.Builder

	number := false

	for i, c := range cause {
		digit := c >= '0' && c <= '9'

		// A letter A to F counts as a digit of a number already begun,
		// or of one of eight hexadecimal digits, an address.
		if !digit && (c >= 'A' && c <= 'F') && (number || hexRun(cause[i:]) >= 8) {
			digit = true
		}

		switch {
		case digit && !number:
			kind.WriteByte('#')
		case !digit:
			kind.WriteRune(c)
		}

		number = digit
	}

	return kind.String()
}

// hexRun is how many hexadecimal digits (0-9, A-F) s begins with.
func hexRun(s string) int {
	n := 0

	for n < len(s) && (s[n] >= '0' && s[n] <= '9' || s[n] >= 'A' && s[n] <= 'F') {
		n++
	}

	return n
}

// report logs lines and returns them for the console, unless what they are
// about, key, was last reported in the same state.
func (r *Reporter) report(key, state string, lines []string) []string {
	return r.reportCounted(key, state, "(the last lock was refused %d more times)", lines)
}

// reportCounted is report with the line, again, that counts the reports
// left out since the last one shown (a format with one %d).
func (r *Reporter) reportCounted(key, state, again string, lines []string) []string {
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

	r.Log.Write(repeatedAs(again, repeats, lines...)...)

	if r.LogOnly {
		return nil
	}

	return lines
}

// repeated is lines after one that counts the refusals not reported.
func repeated(n int, lines ...string) []string {
	return repeatedAs("(the last lock was refused %d more times)", n, lines...)
}

// repeatedAs is lines after one, again with n in it, that counts the
// reports not made; just lines when n is 0.
func repeatedAs(again string, n int, lines ...string) []string {
	if n == 0 {
		return lines
	}

	return append([]string{fmt.Sprintf(again, n)}, lines...)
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
