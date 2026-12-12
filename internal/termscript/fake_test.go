package termscript

import (
	"strings"
	"sync"
	"time"
)

// fakeTerm is a Terminal that plays back canned output on cue, so the
// engine's tests run in milliseconds with no machine behind them.
type fakeTerm struct {
	mu      sync.Mutex
	out     []byte
	fed     []byte // every key typed, in order
	pending []byte // keys typed since the last cue fired
	cues    []cue
	ch      chan struct{}
	waiting bool
	ended   bool
	hungUp  bool
	breaks  int
}

// A cue is output the fake sends once keys containing on have been typed
// (since the cue before it fired), after delay. It then sets the
// session's waiting-for-input state, and ends the session if end is set.
type cue struct {
	on      string
	send    string
	delay   time.Duration
	waiting bool
	end     bool
}

// newFake returns a fake that has already sent first and is waiting for
// input when waiting is set.
func newFake(first string, waiting bool, cues ...cue) *fakeTerm {
	return &fakeTerm{out: []byte(first), waiting: waiting, cues: cues, ch: make(chan struct{})}
}

func (f *fakeTerm) Feed(keys []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.fed = append(f.fed, keys...)
	f.pending = append(f.pending, keys...)

	if len(f.cues) == 0 || !strings.Contains(string(f.pending), f.cues[0].on) {
		return
	}

	c := f.cues[0]
	f.cues = f.cues[1:]
	f.pending = nil
	f.waiting = false

	if c.delay == 0 {
		f.fire(c)

		return
	}

	time.AfterFunc(c.delay, func() {
		f.mu.Lock()
		defer f.mu.Unlock()

		f.fire(c)
	})
}

// fire sends a cue's output; f.mu is held.
func (f *fakeTerm) fire(c cue) {
	f.out = append(f.out, c.send...)
	f.waiting = c.waiting
	f.ended = f.ended || c.end
	f.signal()
}

// signal wakes whoever waits on Changed; f.mu is held.
func (f *fakeTerm) signal() {
	close(f.ch)
	f.ch = make(chan struct{})
}

// emit sends output from outside a cue, as a program writing on its own.
func (f *fakeTerm) emit(s string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.out = append(f.out, s...)
	f.signal()
}

func (f *fakeTerm) Output() []byte {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]byte(nil), f.out...)
}

func (f *fakeTerm) Changed() <-chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.ch
}

func (f *fakeTerm) WaitingForInput() bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.waiting && !f.ended
}

func (f *fakeTerm) Ended() bool {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.ended
}

func (f *fakeTerm) HangUp() {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.hungUp = true
	f.ended = true
	f.signal()
}

func (f *fakeTerm) typed() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return string(f.fed)
}

// breakTerm is a fakeTerm with a BREAK.
type breakTerm struct{ *fakeTerm }

func (b breakTerm) Break() {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.breaks++
	b.fed = append(b.fed, "<BREAK>"...)
}

// fakeOperator records what an Operator is shown.
type fakeOperator struct {
	said, paused []string
	failed       []Failure
	answer       bool
}

func (o *fakeOperator) Say(text string) { o.said = append(o.said, text) }

func (o *fakeOperator) Pause(text string) bool {
	o.paused = append(o.paused, text)

	return o.answer
}

func (o *fakeOperator) Fail(f Failure) { o.failed = append(o.failed, f) }

// sizeTerm is a fakeTerm whose screen can be resized (a Resizer). refuse,
// when set, is the error Resize gives.
type sizeTerm struct {
	*fakeTerm
	sizes  [][2]int
	refuse error
}

func (r *sizeTerm) Resize(columns, rows int) error {
	if r.refuse != nil {
		return r.refuse
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.sizes = append(r.sizes, [2]int{columns, rows})

	return nil
}
