//go:build windows

package main

import (
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// These tests play the keyboard on a real console: they put key events in
// the console's input buffer (WriteConsoleInputW) and read them with
// terminalInput. They need a console, so run them from a console window
// (Windows Terminal, or a conhost window):
//
//	go test ./cmd/govax -run Console -v
//
// They skip where the test process has none (output piped, a CI runner).
// Don't type while they run: keys typed go into the same buffer.

var procWriteConsoleInputW = kernel32.NewProc("WriteConsoleInputW")

// openConsole opens the console's input buffer (CONIN$), in govax's input
// mode without VT input, so that keys with no character are translated by
// govax, and empty; the test's cleanup puts the mode back. It skips the
// test without a console.
func openConsole(t *testing.T) windows.Handle {
	t.Helper()

	name, _ := windows.UTF16PtrFromString("CONIN$")

	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Skipf("no console to test on (%v): run from a console window", err)
	}

	var saved uint32
	if err := windows.GetConsoleMode(h, &saved); err != nil {
		_ = windows.CloseHandle(h)
		t.Skipf("CONIN$ isn't a console: %v", err)
	}

	if err := windows.SetConsoleMode(h, govaxInputMode(saved, false)); err != nil {
		t.Fatalf("setting the console's mode: %v", err)
	}

	_ = windows.FlushConsoleInputBuffer(h)

	t.Cleanup(func() {
		_ = windows.FlushConsoleInputBuffer(h)
		_ = windows.SetConsoleMode(h, saved)
		_ = windows.CloseHandle(h)
	})

	return h
}

// writeConsoleKeys puts key events in the console's input buffer, as if
// typed.
func writeConsoleKeys(console windows.Handle, keys ...consoleKey) error {
	records := make([]inputRecord, len(keys))

	for i, k := range keys {
		records[i].eventType = keyEventType
		kr := (*keyEventRecord)(unsafe.Pointer(&records[i].event[0]))

		if k.Down {
			kr.keyDown = 1
		}

		kr.repeatCount = k.Repeat
		kr.virtualKeyCode = k.VirtualKey
		kr.unicodeChar = k.Char
		kr.controlKeyState = k.State
	}

	var written uint32

	r, _, err := procWriteConsoleInputW.Call(uintptr(console), uintptr(unsafe.Pointer(&records[0])),
		uintptr(len(records)), uintptr(unsafe.Pointer(&written)))
	if r == 0 {
		return fmt.Errorf("writing the console: %w", err)
	}

	if int(written) != len(records) {
		return errors.New("the console took fewer events than written")
	}

	return nil
}

// typed is a key pressed and released, as a keyboard sends it.
func typed(vk, char uint16) []consoleKey {
	return []consoleKey{
		{Down: true, Repeat: 1, VirtualKey: vk, Char: char},
		{Down: false, Repeat: 1, VirtualKey: vk, Char: char},
	}
}

// keysOf is a string's characters typed, a key each.
func keysOf(s string) []consoleKey {
	var keys []consoleKey

	for _, r := range s {
		keys = append(keys, typed(0, uint16(r))...)
	}

	return keys
}

// readWithin reads t on a goroutine, and returns what one Read gave, or
// fails the test if it gives nothing within the time.
func readWithin(t *testing.T, in *terminalInput, within time.Duration) (string, error) {
	t.Helper()

	type result struct {
		s   string
		err error
	}

	done := make(chan result, 1)

	go func() {
		buf := make([]byte, 256)
		n, err := in.Read(buf)
		done <- result{string(buf[:n]), err}
	}()

	select {
	case r := <-done:
		return r.s, r.err
	case <-time.After(within):
		t.Fatalf("Read gave nothing in %v", within)

		return "", nil
	}
}

// TestConsoleKeys: keys typed come out as a Unix terminal's bytes,
// releases and shift keys making nothing.
func TestConsoleKeys(t *testing.T) {
	h := openConsole(t)
	in := newTerminalInput(int(h))

	keys := keysOf("ab")
	keys = append(keys, typed(0x10, 0)...) // Shift alone
	keys = append(keys, typed(vkUp, 0)...)
	keys = append(keys, typed(vkBack, 0x08)...)
	keys = append(keys, typed(0, 0xD83D)[0], typed(0, 0xDE00)[0]) // a surrogate pair
	keys = append(keys, typed(0x0D, '\r')...)

	if err := writeConsoleKeys(h, keys...); err != nil {
		t.Fatal(err)
	}

	var got string

	for len(got) < len("ab\x1b[A\x7f\U0001F600\r") {
		s, err := readWithin(t, in, 5*time.Second)
		if err != nil {
			t.Fatal(err)
		}

		got += s
	}

	if want := "ab\x1b[A\x7f\U0001F600\r"; got != want {
		t.Errorf("read %q, want %q", got, want)
	}
}

// TestConsoleWake: wake ends a wait with no key, and the next Read waits
// for keys again.
func TestConsoleWake(t *testing.T) {
	h := openConsole(t)
	in := newTerminalInput(int(h))

	go func() {
		time.Sleep(100 * time.Millisecond)
		in.wake()
	}()

	if s, err := readWithin(t, in, 5*time.Second); s != "" || err != nil {
		t.Fatalf("woken Read = %q, %v; want nothing, no error", s, err)
	}

	if err := writeConsoleKeys(h, keysOf("x")...); err != nil {
		t.Fatal(err)
	}

	if s, err := readWithin(t, in, 5*time.Second); s != "x" || err != nil {
		t.Fatalf("Read = %q, %v; want %q", s, err, "x")
	}
}

// TestConsolePause is why the reader waits before it reads: while paused,
// a Read waiting takes nothing from the console, so a host program gets
// the keys; after resume it reads again.
func TestConsolePause(t *testing.T) {
	h := openConsole(t)
	in := newTerminalInput(int(h))

	in.pause()

	got := make(chan string, 1)

	go func() {
		buf := make([]byte, 256)
		n, _ := in.Read(buf)
		got <- string(buf[:n])
	}()

	time.Sleep(50 * time.Millisecond) // the Read is waiting

	if err := writeConsoleKeys(h, keysOf("k")...); err != nil {
		t.Fatal(err)
	}

	time.Sleep(200 * time.Millisecond)

	var count uint32
	if err := windows.GetNumberOfConsoleInputEvents(h, &count); err != nil {
		t.Fatal(err)
	}

	if count != 2 {
		t.Errorf("paused: the console holds %d events, want the 2 written, untaken", count)
	}

	select {
	case s := <-got:
		t.Fatalf("paused Read returned %q", s)
	default:
	}

	in.resume()

	select {
	case s := <-got:
		if s != "k" {
			t.Errorf("Read after resume = %q, want %q", s, "k")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Read after resume gave nothing")
	}
}

// TestConsoleUnderDiscipline: the console reader under the line
// discipline gives the pump a cooked terminal's reads, and a line half
// typed goes to the prompt as soon as wake is called, with no further key.
func TestConsoleUnderDiscipline(t *testing.T) {
	h := openConsole(t)
	in := newTerminalInput(int(h))

	var atPrompt atomic.Bool

	echo := &lockedBuffer{}
	d := newLineDiscipline(in, atPrompt.Load, echo)

	keys := keysOf("hi")
	keys = append(keys, typed(vkBack, 0x08)...)
	keys = append(keys, keysOf("o\r")...)

	if err := writeConsoleKeys(h, keys...); err != nil {
		t.Fatal(err)
	}

	buf := make([]byte, 256)

	n, err := d.Read(buf)
	if err != nil || string(buf[:n]) != "ho\n" {
		t.Fatalf("read %q, %v; want %q", buf[:n], err, "ho\n")
	}

	// Backspace is DEL (keyTranslator), which the editor erases with:
	// back, then erase to the end of the row.
	if want := "hi\b\x1b[Ko\r\n"; echo.String() != want {
		t.Errorf("echo %q, want %q", echo.String(), want)
	}

	// Type-ahead: half a line, then the prompt begins.
	got := make(chan string, 1)

	go func() {
		b := make([]byte, 256)
		n, _ := d.Read(b)
		got <- string(b[:n])
	}()

	if err := writeConsoleKeys(h, keysOf("SH")...); err != nil {
		t.Fatal(err)
	}

	time.Sleep(200 * time.Millisecond)
	atPrompt.Store(true)
	in.wake()

	select {
	case s := <-got:
		if s != "SH" {
			t.Errorf("at the prompt, read %q, want %q", s, "SH")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the half-typed line didn't reach the prompt on wake")
	}
}
