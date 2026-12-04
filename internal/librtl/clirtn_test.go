package librtl

import (
	"io/fs"
	"regexp"
	"strconv"
	"testing"

	"github.com/tucats/govax/internal/bootdata"
)

// The CLI$ routines (clirtn.go): their statuses and copies, through a
// fake CLI's query; the end-to-end runs are internal/console's.

// fakeQuery answers as a parsed command whose only entities are P1, with
// the values "A" and "B", and the switch /Q, given.
type fakeQuery struct{ next int }

func (f *fakeQuery) Present(name string) uint32 {
	switch name {
	case "P1", "Q":
		return cliPresentStatus
	}

	return cliSyntax
}

func (f *fakeQuery) GetValue(name string) (string, uint32) {
	switch name {
	case "P1":
		vals := []string{"A", "B"}
		if f.next >= len(vals) {
			return "", cliAbsent
		}

		f.next++

		if f.next == len(vals) {
			return vals[f.next-1], ssNormal
		}

		return vals[f.next-1], cliCommaStatus
	case "Q":
		return "", cliAbsent
	}

	return name, cliSyntax
}

// CLI$_PRESENT and CLI$_COMMA, as the CLI returns them.
const (
	cliPresentStatus = 0x3FD19
	cliCommaStatus   = 0x3FD39
)

// TestCLIRoutines_noCLI: a process with no CLI gets CLI$_INVREQTYP from
// each (Decision 7).
func TestCLIRoutines_noCLI(t *testing.T) {
	env := fixture(t)
	a := newArena(t, env)

	if r0 := call(t, env, "CLI$PRESENT", a.desc("P1")); r0 != cliInvReqTyp {
		t.Errorf("CLI$PRESENT: %#x, want CLI$_INVREQTYP", r0)
	}

	if r0 := call(t, env, "CLI$GET_VALUE", a.desc("P1"), a.desc("    ")); r0 != cliInvReqTyp {
		t.Errorf("CLI$GET_VALUE: %#x, want CLI$_INVREQTYP", r0)
	}
}

// TestCLIRoutines_query: the statuses and values the command's query
// gives come back, the value copied into a fixed string (padded) and its
// length into retlength; with no parse yet, CLI$_ABSENT.
func TestCLIRoutines_query(t *testing.T) {
	env, cli, a := cliFixture(t)

	if r0 := call(t, env, "CLI$PRESENT", a.desc("P1")); r0 != cliAbsent {
		t.Errorf("no parse: %#x, want CLI$_ABSENT", r0)
	}

	cli.command = &fakeQuery{}

	if r0 := call(t, env, "CLI$PRESENT", a.desc("Q")); r0 != cliPresentStatus {
		t.Errorf("CLI$PRESENT Q: %#x", r0)
	}

	buf, length := a.desc("    "), a.word(0x5555)

	for _, want := range []struct {
		value  string
		status uint32
	}{{"A   ", cliCommaStatus}, {"B   ", ssNormal}, {"    ", cliAbsent}} {
		r0 := call(t, env, "CLI$GET_VALUE", a.desc("P1"), buf, length)

		got, err := readString(env, buf)
		if err != nil {
			t.Fatal(err)
		}

		n, _ := env.Memory().LoadWord(env.CPU(), length)

		if r0 != want.status || got != want.value {
			t.Errorf("CLI$GET_VALUE P1: %#x %q, want %#x %q", r0, got, want.status, want.value)
		}

		if wantLen := len(want.value) - len(regexp.MustCompile(` *$`).FindString(want.value)); int(n) != wantLen {
			t.Errorf("retlength %d, want %d", n, wantLen)
		}
	}
}

// TestCLIModuleCodes: clirtn.mar's stubs call the codes CLIRoutines has,
// which no other routine of the shim table uses.
func TestCLIModuleCodes(t *testing.T) {
	text, err := fs.ReadFile(bootdata.FS, "clirtn.mar")
	if err != nil {
		t.Fatal(err)
	}

	stubs := map[string]uint32{}

	for _, m := range regexp.MustCompile(`(?m)^\tSHIM\t(CLI\$\w+), (\d+)$`).FindAllStringSubmatch(string(text), -1) {
		code, _ := strconv.Atoi(m[2])
		stubs[m[1]] = uint32(code)
	}

	if len(stubs) != len(CLIRoutines) {
		t.Errorf("clirtn.mar has %d stubs, CLIRoutines %d", len(stubs), len(CLIRoutines))
	}

	others := map[uint32]string{}
	for _, r := range all() {
		others[r.Code] = r.Name
	}

	for _, r := range allJSB() {
		others[r.Code] = r.Name
	}

	for _, r := range CLIRoutines {
		if code, ok := stubs[r.Name]; !ok || code != r.Code {
			t.Errorf("%s: clirtn.mar's code %d, CLIRoutines' %d", r.Name, code, r.Code)
		}

		if name, ok := others[r.Code]; ok {
			t.Errorf("%s: code %d is %s's too", r.Name, r.Code, name)
		}
	}
}
