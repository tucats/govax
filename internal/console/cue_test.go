package console_test

import (
	"bytes"
	"strings"
	"sync"
	"testing"

	"github.com/tucats/govax/internal/cpu"
)

// A key typed on a cue (docs/planning/PHASE-208 - flaky tests.md,
// subtask 11). A test that types Ctrl/Y "while the image runs" from
// another goroutine can't do it by the clock: 20 ms, or 100, after the
// command was dispatched is, on a busy host, before the procedure has
// established its ON CONTROL_Y, or before SPAWN has made its subprocess,
// and DCL rightly does something else with a key typed there. The image
// says when instead: it writes a line before it begins to loop
// (cuedSpinSource), the console's output is a cueBuffer, and the key is
// typed when the line has been written.

// spinCue is the line a cued image writes as it begins.
const spinCue = "spinning"

// cuedSpinSource is spinSource with the image writing spinCue first.
var cuedSpinSource = strings.NewReplacer(
	"spun:\t.ascid\t/spun/\n", "spun:\t.ascid\t/spun/\ngoing:\t.ascid\t/"+spinCue+"/\n",
	"\tmovl\t#COUNT,r2\n", "\tpushaq\tgoing\n\tcalls\t#1,g^lib$put_output\n\tmovl\t#COUNT,r2\n",
).Replace(spinSource)

// cueBuffer is a console's output that another goroutine may wait on:
// what is written is kept, as in a bytes.Buffer, and a channel is closed
// when a given text has been written (await). Its methods are safe to
// call from any goroutine.
type cueBuffer struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	text string
	seen chan struct{}
}

func (b *cueBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	n, err := b.buf.Write(p)
	b.check()

	return n, err
}

// WriteString is Write for a string.
func (b *cueBuffer) WriteString(s string) (int, error) { return b.Write([]byte(s)) }

// check closes the channel of an await whose text has now been written.
// b.mu is held.
func (b *cueBuffer) check() {
	if b.seen != nil && strings.Contains(b.buf.String(), b.text) {
		close(b.seen)
		b.seen = nil
	}
}

// Reset empties the buffer.
func (b *cueBuffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.buf.Reset()
}

// String is what has been written since the last Reset.
func (b *cueBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// await returns a channel that is closed once text is in the buffer. One
// await holds at a time.
func (b *cueBuffer) await(text string) <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()

	seen := make(chan struct{})
	b.text, b.seen = text, seen
	b.check()

	return seen
}

// typeCtrlYOnCue types one Ctrl/Y at engine when out has spinCue in it:
// when a cued image (cuedSpinSource) has begun, or a procedure has
// written the line. Call it before dispatching the command, and call
// the function it returns when the command is done: it reports an error
// if the cue never came, and the key is not typed afterwards.
func typeCtrlYOnCue(t *testing.T, engine *cpu.Engine, out *cueBuffer) (done func()) {
	t.Helper()

	seen := out.await(spinCue)
	quit := make(chan struct{})
	typed := make(chan bool, 1)

	go func() {
		select {
		case <-seen:
			engine.AttentionKey(cpu.AttentionCtrlY)
			typed <- true
		case <-quit:
			typed <- false
		}
	}()

	return func() {
		t.Helper()
		close(quit)

		if !<-typed {
			t.Errorf("the command ended without writing %q: no Ctrl/Y was typed", spinCue)
		}
	}
}

// withoutCue is text without the cue's lines, for comparing with what a
// test expects.
func withoutCue(text string) string {
	return strings.ReplaceAll(text, spinCue+"\n", "")
}
