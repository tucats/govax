package main

import (
	"bytes"
	"io"
	"sync"
	"testing"
	"time"
)

// keySink collects what a hostKeyLine pushes to its driver.
type keySink struct {
	mu     sync.Mutex
	keys   []byte
	hungUp bool
}

func (k *keySink) push(p []byte) {
	k.mu.Lock()
	k.keys = append(k.keys, p...)
	k.mu.Unlock()
}

func (k *keySink) hangUp() {
	k.mu.Lock()
	k.hungUp = true
	k.mu.Unlock()
}

func (k *keySink) state() (string, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()

	return string(k.keys), k.hungUp
}

// waitFor waits up to a second for cond.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()

	for deadline := time.Now().Add(time.Second); !cond(); {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}

		time.Sleep(time.Millisecond)
	}
}

// TestHostKeyLine: keys typed before the driver is there are held for
// it, later ones pushed as they come, each with a wake-up; Ctrl/C and
// Ctrl/Y go as bytes; the end of the input hangs the line up; output
// goes to the host's until the line is hung up.
func TestHostKeyLine(t *testing.T) {
	t.Parallel()

	r, w := io.Pipe()

	var out bytes.Buffer

	l := newHostKeyLine(r, &out, -1)

	woken := make(chan struct{}, 16)
	l.SetWakeUp(func() { woken <- struct{}{} })

	if _, err := w.Write([]byte("SHOW")); err != nil {
		t.Fatal(err)
	}

	<-woken

	sink := &keySink{}
	l.SetKeys(sink.push, sink.hangUp)

	if _, err := w.Write([]byte(" TIME\r\x03\x19")); err != nil {
		t.Fatal(err)
	}

	waitFor(t, "the keys", func() bool { k, _ := sink.state(); return k == "SHOW TIME\r\x03\x19" })

	if _, err := l.Write([]byte("Line\r\n")); err != nil || out.String() != "Line\r\n" {
		t.Errorf("Write: %q, %v", out.String(), err)
	}

	if n, err := l.Read(make([]byte, 8)); n != 0 || err != io.EOF {
		t.Errorf("Read: %d, %v; want the end of the input", n, err)
	}

	_ = w.Close()

	waitFor(t, "the hang-up", func() bool { _, hung := sink.state(); return hung })

	if c, rows := l.Size(); c != 0 || rows != 0 {
		t.Errorf("Size with no terminal: %d, %d", c, rows)
	}
}

// TestHostKeyLineEndedEarly: an input that ended before the driver was
// there hangs the line up as soon as it is.
func TestHostKeyLineEndedEarly(t *testing.T) {
	t.Parallel()

	r, w := io.Pipe()
	l := newHostKeyLine(r, io.Discard, -1)

	_ = w.Close()

	waitFor(t, "the end", func() bool { l.mu.Lock(); defer l.mu.Unlock(); return l.ended })

	sink := &keySink{}
	l.SetKeys(sink.push, sink.hangUp)

	if _, hung := sink.state(); !hung {
		t.Error("the driver wasn't told of the hang-up")
	}
}

// TestHostKeyLineHangUp: hanging the line up throws its output away and
// tells the driver, once.
func TestHostKeyLineHangUp(t *testing.T) {
	t.Parallel()

	r, _ := io.Pipe()

	var out bytes.Buffer

	l := newHostKeyLine(r, &out, -1)
	sink := &keySink{}
	l.SetKeys(sink.push, sink.hangUp)

	l.HangUp()
	l.HangUp()

	if n, err := l.Write([]byte("lost")); n != 4 || err != nil || out.Len() != 0 {
		t.Errorf("Write after the hang-up: %d, %v, %q", n, err, out.String())
	}

	if _, hung := sink.state(); !hung {
		t.Error("the driver wasn't told of the hang-up")
	}
}
