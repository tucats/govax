package corevms

import (
	"bytes"
	"strings"
	"testing"
)

// TestTerminal_console: the console's Terminal is in the System's table
// as TTA0, found by any spelling of its name; the process made on it
// reads its input and writes its output through it; a subprocess $CREPRC
// makes shares it, and one made with streams of its own has a Terminal in
// no table.
func TestTerminal_console(t *testing.T) {
	base, _ := fixture()
	sys := NewSystem(base.cpu, base.mem, base.Devices, base.Mounts)
	sys.SetSysgen(DefaultSysgen())

	var out bytes.Buffer

	term := sys.NewConsoleTerminal(strings.NewReader("HELLO\r"), &out)
	if term.Device() != "TTA0" {
		t.Fatalf("console's device %q; want TTA0", term.Device())
	}

	for _, name := range []string{"TTA0", "_TTA0:", "tta0:"} {
		if got := sys.Terminal(name); got != term {
			t.Errorf("Terminal(%q) = %p; want the console's, %p", name, got, term)
		}
	}

	if got := sys.Terminal("TTB0"); got != nil {
		t.Errorf("Terminal(TTB0) = %p; want none", got)
	}

	env, err := NewEnvironmentOn(sys, base.Logicals, term)
	if err != nil {
		t.Fatal(err)
	}

	if env.Terminal() != term {
		t.Fatalf("process 1's terminal %p; want the console's, %p", env.Terminal(), term)
	}

	env.writeConsole("$ ")

	if line, ok := readTerminalLine(env, 80); !ok || line != "HELLO" {
		t.Errorf("read %q, %v; want HELLO, true", line, ok)
	}

	if out.String() != "$ " {
		t.Errorf("console output %q; want %q", out.String(), "$ ")
	}

	child, err := newSubprocessOn(env, env.terminal)
	if err != nil {
		t.Fatal(err)
	}

	if child.Terminal() != term {
		t.Errorf("subprocess's terminal %p; want its owner's, %p", child.Terminal(), term)
	}

	own, err := NewSubprocess(env, nil, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}

	if own.Terminal() == nil || own.Terminal() == term || own.Terminal().Device() != "" {
		t.Errorf("subprocess with its own streams: terminal %+v; want one of its own, in no table", own.Terminal())
	}
}

// TestTerminal_none: a process made with no streams has no terminal; its
// writes go nowhere and its reads find the end of the input.
func TestTerminal_none(t *testing.T) {
	base, _ := fixture()

	env, err := NewEnvironment(base.System, base.Logicals, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	if env.Terminal() != nil {
		t.Fatalf("terminal %+v; want none", env.Terminal())
	}

	env.writeConsole("lost")

	if line, ok := readTerminalLine(env, 80); ok || line != "" {
		t.Errorf("read %q, %v; want the end of the input", line, ok)
	}

	if env.TerminalBuffer() != nil {
		t.Error("TerminalBuffer of no terminal: want nil")
	}
}
