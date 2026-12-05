package machine

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/lnm"
)

// TestSetConsoleDevice: a machine whose console is named OPA0 boots
// process 1 on a Terminal OPA0 (PHASE-141, subtask 5): its terminal's
// name, its process-permanent names, and the files LOGINOUT's step opens
// on it all say OPA0, and so does the next System an INIT makes.
func TestSetConsoleDevice(t *testing.T) {
	m := NewMachine(&bytes.Buffer{})
	if m.ConsoleDevice() != "TTA0" {
		t.Fatalf("default console %q; want TTA0", m.ConsoleDevice())
	}

	if err := m.SetConsoleDevice("_opa0:"); err != nil {
		t.Fatal(err)
	}

	if m.ConsoleDevice() != "OPA0" {
		t.Fatalf("console %q; want OPA0", m.ConsoleDevice())
	}

	translate := func(name string) string {
		t.Helper()

		e, err := m.ProcessOneLogicals().Translate(lnm.ProcessTableName, name, lnm.User, 0)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		return e.Equivalences[0].Value
	}

	if got := translate("TT"); got != "OPA0:" {
		t.Errorf("TT = %q before VMINIT; want OPA0:", got)
	}

	for range 2 {
		if err := m.Init(128 * 512); err != nil {
			t.Fatalf("Init: %v", err)
		}

		if err := m.VMInit(20, 20, 0, 2, 2, 2, 2, 8); err != nil {
			t.Fatalf("VMInit: %v", err)
		}

		env := m.ProcessOne()
		if env == nil {
			t.Fatal("no process 1")
		}

		if env.Terminal() == nil || env.Terminal().Device() != "OPA0" || env.Process.Terminal != "OPA0:" {
			t.Errorf("process 1's terminal %q, %v; want OPA0:", env.Process.Terminal, env.Terminal())
		}

		if env.System.ConsoleDevice() != "OPA0" {
			t.Errorf("System's console %q; want OPA0", env.System.ConsoleDevice())
		}

		if got := translate("TT"); got != "OPA0:" {
			t.Errorf("TT = %q; want OPA0:", got)
		}

		for _, name := range []string{"SYS$INPUT", "SYS$OUTPUT", "SYS$ERROR", "SYS$COMMAND"} {
			if got := translate(name); !strings.HasSuffix(got, "$OPA0:") {
				t.Errorf("%s = %q; want the process-permanent file on OPA0:", name, got)
			}
		}
	}
}

// TestHandleAttention_terminal: the engine's attention key is the
// console's, so the machine offers it as typed at the console's Terminal
// (PHASE-141, subtask 6); a key typed at another terminal reaches the
// same hook, with that terminal, when the System offers it.
func TestHandleAttention_terminal(t *testing.T) {
	m := NewMachine(&bytes.Buffer{})
	if err := m.Init(128 * 512); err != nil {
		t.Fatalf("Init: %v", err)
	}

	if err := m.VMInit(20, 20, 0, 2, 2, 2, 2, 8); err != nil {
		t.Fatalf("VMInit: %v", err)
	}

	var offered []string

	m.Hooks.HandleAttention = func(t *corevms.Terminal, _ byte) bool {
		offered = append(offered, t.Device())

		return true
	}

	if !m.HandleAttention(corevms.AttentionCtrlC) {
		t.Fatal("the hook's answer wasn't the machine's")
	}

	sys := m.ProcessOne().System
	tta1 := corevms.NewTerminal("TTA1", nil, nil)
	sys.AddTerminal(tta1)
	tta1.Interrupt(corevms.AttentionCtrlY)

	if !sys.TerminalAttention(tta1, corevms.AttentionCtrlY) {
		t.Fatal("the System's hook didn't answer as the machine's")
	}

	if len(offered) != 2 || offered[0] != "TTA0" || offered[1] != "TTA1" {
		t.Errorf("offered %q; want TTA0, then TTA1", offered)
	}
}
