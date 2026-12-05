package main

import (
	"bytes"
	"errors"
	"io"
	"sync/atomic"
	"testing"

	"github.com/tucats/govax/internal/corevms"
)

// The host terminal's line is a Line that can say whether a read waits.
var (
	_ corevms.Line           = (*hostLine)(nil)
	_ corevms.TerminalSource = (*hostLine)(nil)
)

// TestHostLine: the host terminal as a corevms.Line (PHASE-141, subtask
// 7). Its keys are attentionStdin's, and the pump calls the wake-up for
// each it delivers and when the input ends; its output is promptOutput's;
// output that isn't a terminal has no size; its type is TERM's; hanging
// it up ends its reads.
func TestHostLine(t *testing.T) {
	t.Setenv("TERM", "vt220")

	r, w := io.Pipe()
	in, _, _ := newTestStdin(r, false, nil)

	var out bytes.Buffer

	l := newHostLine(in, newPromptOutput(&out))

	var wakes atomic.Int32

	l.SetWakeUp(func() { wakes.Add(1) })

	if _, err := w.Write([]byte("ab")); err != nil {
		t.Fatal(err)
	}

	buf := make([]byte, 1)

	for _, want := range "ab" {
		if n, err := l.Read(buf); n != 1 || err != nil || rune(buf[0]) != want {
			t.Fatalf("read %q, %v; want %q", buf[:n], err, want)
		}
	}

	if wakes.Load() != 2 {
		t.Errorf("%d wake-ups for two keys; want 2", wakes.Load())
	}

	_, _ = l.Write([]byte("$ "))

	if out.String() != "$ " {
		t.Errorf("output %q; want $ ", out.String())
	}

	if c, rows := l.Size(); c != 0 || rows != 0 || l.Type() != "vt220" {
		t.Errorf("size %dx%d, type %q; want 0x0, vt220", c, rows, l.Type())
	}

	l.HangUp()

	if !l.Ready() {
		t.Error("not ready after the hang-up")
	}

	if _, err := l.Read(buf); !errors.Is(err, io.EOF) {
		t.Errorf("read after the hang-up: %v; want io.EOF", err)
	}

	_ = w.Close()
}
