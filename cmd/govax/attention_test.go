package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vm"
)

func testAttentionEngine() *cpu.Engine {
	return cpu.NewEngine(registers.New(), vm.NewMemory(4096))
}

// lockedBuffer is a bytes.Buffer that the pump's goroutine and the test's
// can share.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// newTestStdin is newAttentionStdin on r, with the echoes going to the
// returned buffer and forceExit counting its calls in *exits.
func newTestStdin(r io.Reader, vmsMode bool, e *cpu.Engine) (s *attentionStdin, echoes *lockedBuffer, exits *int) {
	echoes = &lockedBuffer{}
	exits = new(int)

	s = newAttentionStdin(r, echoes, vmsMode, func() *cpu.Engine { return e }, func() { *exits++ })

	return s, echoes, exits
}

// readAll reads s until its input ends, and returns what it read. A read
// a CTRL/C in the input interrupted is read again.
func readAll(t *testing.T, s *attentionStdin) string {
	t.Helper()

	var got []byte

	buf := make([]byte, 1)

	for {
		_, err := s.Read(buf)
		if errors.Is(err, io.EOF) {
			return string(got)
		}

		if errors.Is(err, errReadInterrupted) {
			continue
		}

		if err != nil {
			t.Fatalf("Read: %v", err)
		}

		got = append(got, buf[0])
	}
}

// chunkReader returns its chunks one per Read, as a terminal in its
// ordinary mode returns lines: an empty chunk is a read that returned
// nothing (CTRL/Z on an empty line).
type chunkReader struct{ chunks []string }

func (r *chunkReader) Read(p []byte) (int, error) {
	if len(r.chunks) == 0 {
		return 0, io.EOF
	}

	chunk := r.chunks[0]
	r.chunks = r.chunks[1:]

	if chunk == "" {
		return 0, io.EOF
	}

	return copy(p, chunk), nil
}

func TestAttentionStdin_forwardsOrdinaryBytes(t *testing.T) {
	e := testAttentionEngine()
	s, _, _ := newTestStdin(strings.NewReader("AB"), false, e)

	if got := readAll(t, s); got != "AB" {
		t.Errorf("read %q, want %q", got, "AB")
	}

	if e.AttentionRequested() {
		t.Error("AttentionRequested() = true, want false (no Ctrl-C in the stream)")
	}
}

// TestAttentionStdin_filtersCtrlCAndCallsAttention: a CTRL/C byte outside
// a prompt (input that isn't a terminal in VMS mode) interrupts the
// program and isn't delivered as data.
func TestAttentionStdin_filtersCtrlCAndCallsAttention(t *testing.T) {
	e := testAttentionEngine()
	s, echoes, _ := newTestStdin(strings.NewReader("A\x03B"), false, e)

	if got := readAll(t, s); got != "AB" {
		t.Errorf("read %q, want %q (the CTRL/C isn't data)", got, "AB")
	}

	if e.PendingAttention() != cpu.AttentionCtrlC {
		t.Errorf("PendingAttention() = %#x, want CTRL/C", e.PendingAttention())
	}

	if echoes.String() != echoInterrupt+"\r\n" {
		t.Errorf("echoed %q, want %q", echoes.String(), echoInterrupt+"\r\n")
	}

	// The key is held for the command's program: a run that begins
	// after it doesn't forget it, as it would a CTRL/C typed while
	// nothing ran.
	e.BeginRun()

	if e.PendingAttention() != cpu.AttentionCtrlC {
		t.Errorf("after BeginRun, PendingAttention() = %#x, want the CTRL/C kept", e.PendingAttention())
	}

	// Before the next command it is forgotten.
	s.forgetKeys()

	if e.PendingAttention() != 0 {
		t.Errorf("after forgetKeys, %#x still pending", e.PendingAttention())
	}
}

// TestAttentionStdin_ctrlZ: in VMS mode, a read that returns nothing is
// CTRL/Z on an empty line (echoing *Exit*), and a line that ends without a
// newline was ended by CTRL/Z: its text, a CTRL/Z ending it, and a CTRL/Z
// for the next read.
func TestAttentionStdin_ctrlZ(t *testing.T) {
	e := testAttentionEngine()
	r := &chunkReader{chunks: []string{"one\n", "", "two", "three\n"}}
	s, echoes, _ := newTestStdin(r, true, e)

	if got, want := readAll(t, s), "one\n\x1Atwo\x1A\x1Athree\n"; got != want {
		t.Errorf("read %q, want %q", got, want)
	}

	if got, want := echoes.String(), echoExit+"\r\n\r\n"; got != want {
		t.Errorf("echoed %q, want %q", got, want)
	}
}

// TestAttentionStdin_ctrlZNotInVMSMode: input that isn't a terminal in VMS
// mode ends at its end, and a last line without a newline is just text.
func TestAttentionStdin_ctrlZNotInVMSMode(t *testing.T) {
	s, _, _ := newTestStdin(&chunkReader{chunks: []string{"one\n", "two"}}, false, testAttentionEngine())

	if got, want := readAll(t, s), "one\ntwo"; got != want {
		t.Errorf("read %q, want %q", got, want)
	}
}

// TestAttentionStdin_interruptsWaitingRead: CTRL/C ends a read that is
// waiting for a line.
func TestAttentionStdin_interruptsWaitingRead(t *testing.T) {
	e := testAttentionEngine()
	pr, pw := io.Pipe()

	defer pw.Close()

	s, _, _ := newTestStdin(pr, true, e)

	result := make(chan error, 1)

	go func() {
		_, err := s.Read(make([]byte, 1))
		result <- err
	}()

	time.Sleep(20 * time.Millisecond) // let the read start waiting
	s.ctrlC()

	select {
	case err := <-result:
		if !errors.Is(err, errReadInterrupted) {
			t.Errorf("Read = %v, want errReadInterrupted", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("CTRL/C didn't end the waiting read")
	}
}

// TestAttentionStdin_ctrlYTwice: a second CTRL/Y while the first is still
// waiting to be dealt with exits at once.
func TestAttentionStdin_ctrlYTwice(t *testing.T) {
	e := testAttentionEngine()
	s, _, exits := newTestStdin(strings.NewReader(""), true, e)

	s.ctrlY(true)

	if *exits != 0 {
		t.Fatal("one CTRL/Y exited at once")
	}

	s.ctrlY(true)

	if *exits != 1 {
		t.Errorf("forceExit called %d times after a second CTRL/Y, want 1", *exits)
	}
}

// TestAttentionStdin_ctrlYInterrupts: CTRL/Y typed while something runs
// is the engine's attention key, for DCL to take (dclshell's
// dclcontroly.go), and doesn't end govax.
func TestAttentionStdin_ctrlYInterrupts(t *testing.T) {
	e := testAttentionEngine()
	s, _, exits := newTestStdin(strings.NewReader(""), true, e)

	s.ctrlY(true)

	if e.PendingAttention() != cpu.AttentionCtrlY || s.abortRequested() || *exits != 0 {
		t.Errorf("after CTRL/Y: pending %#x, abortRequested() = %v, exits %d; want CTRL/Y, false, 0",
			e.PendingAttention(), s.abortRequested(), *exits)
	}
}

func TestAttentionStdin_eofOnUnderlyingEOF(t *testing.T) {
	s, _, _ := newTestStdin(strings.NewReader(""), false, testAttentionEngine())

	buf := make([]byte, 1)
	if _, err := s.Read(buf); err != io.EOF {
		t.Errorf("Read = %v, want io.EOF", err)
	}
}

// TestAttentionStdin_closeThenUnderlyingEOF confirms Close doesn't disturb
// ordinary EOF handling -- the narrower, harder-to-test-deterministically
// guarantee (Close aborting a pump goroutine already blocked delivering a
// buffered byte, see attentionStdin.Close's own doc comment) isn't
// exercised here, since doing so without a flaky sleep-based race would
// require plumbing a configurable buffer size purely for this test.
func TestAttentionStdin_closeThenUnderlyingEOF(t *testing.T) {
	s, _, _ := newTestStdin(strings.NewReader(""), false, testAttentionEngine())

	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	buf := make([]byte, 1)
	if _, err := s.Read(buf); err != io.EOF {
		t.Errorf("Read after Close = %v, want io.EOF", err)
	}
}

// TestAttentionStdin_nilEngineIsSafe covers the defensive nil checks --
// getEngine returning nil (Console.Engine not yet set, e.g. a Ctrl-C
// arriving before Init has ever run) must not panic.
func TestAttentionStdin_nilEngineIsSafe(t *testing.T) {
	s, _, _ := newTestStdin(strings.NewReader("\x03B"), false, nil)

	if got := readAll(t, s); got != "B" {
		t.Errorf("read %q, want %q", got, "B")
	}

	s.ctrlY(true)

	if s.abortRequested() {
		t.Error("abortRequested() = true after CTRL/Y with no engine")
	}
}

// TestModeHistory: the console's history file, and the debugger's and the
// assembler's beside it; none without the console's.
func TestModeHistory(t *testing.T) {
	console := filepath.Join("home", ".govax", "history.txt")

	for _, tc := range []struct{ mode, want string }{
		{"", console},
		{"debug", filepath.Join("home", ".govax", "debug_history.txt")},
		{"asm", filepath.Join("home", ".govax", "asm_history.txt")},
	} {
		if got := modeHistory(console, tc.mode); got != tc.want {
			t.Errorf("modeHistory(%q) = %q, want %q", tc.mode, got, tc.want)
		}
	}

	if got := modeHistory("", "debug"); got != "" {
		t.Errorf("with no console history: %q", got)
	}
}

// TestModeHistories: each mode recalls its own lines, which survive a
// switch to another mode and back, and are kept in its own file.
func TestModeHistories(t *testing.T) {
	console := filepath.Join(t.TempDir(), "history.txt")
	if err := os.WriteFile(console, []byte("DIRECTORY\nSHOW TIME\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	h := newModeHistories(hostHistory{console: console})

	h.addTo("", "RUN/DEBUG PROG")

	if lines := h.load("debug"); len(lines) != 0 {
		t.Errorf("the debugger's first history %q, want none", lines)
	}

	h.addTo("debug", "GO")
	h.addTo("debug", "EXIT")

	if got := strings.Join(h.load(""), "|"); got != "DIRECTORY|SHOW TIME|RUN/DEBUG PROG" {
		t.Errorf("the console's history %q", got)
	}

	if got := strings.Join(h.load("debug"), "|"); got != "GO|EXIT" {
		t.Errorf("the debugger's history %q", got)
	}

	data, err := os.ReadFile(modeHistory(console, "debug"))
	if err != nil || string(data) != "GO\nEXIT\n" {
		t.Errorf("the debugger's file %q, %v", data, err)
	}

	if data, _ := os.ReadFile(console); string(data) != "DIRECTORY\nSHOW TIME\nRUN/DEBUG PROG\n" {
		t.Errorf("the console's file %q", data)
	}
}

// TestAttentionStdin_forgetKeys: a CTRL/C or CTRL/Y left from the last
// command is forgotten before the next (or a WAIT would end at once, or
// the next run stop at once).
func TestAttentionStdin_forgetKeys(t *testing.T) {
	e := testAttentionEngine()
	s, _, _ := newTestStdin(strings.NewReader(""), true, e)

	for _, key := range []byte{cpu.AttentionCtrlC, cpu.AttentionCtrlY} {
		e.AttentionKey(key)
		s.forgetKeys()

		if e.PendingAttention() != 0 {
			t.Errorf("after forgetKeys, %#x still pending", e.PendingAttention())
		}
	}
}

// TestAttentionStdin_ctrlYFromAPipe: a CTRL/Y byte from a pipe is data,
// and doesn't ask govax to end (a terminal's CTRL/Y is SIGQUIT).
func TestAttentionStdin_ctrlYFromAPipe(t *testing.T) {
	p, _, _ := newTestStdin(strings.NewReader("A\x19B"), false, testAttentionEngine())

	if got := readAll(t, p); got != "A\x19B" {
		t.Errorf("from a pipe, read %q, want %q", got, "A\x19B")
	}

	if p.abortRequested() {
		t.Error("from a pipe, a CTRL/Y byte asked govax to end")
	}
}
