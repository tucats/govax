package multitest_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/hostdiag"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/testproc"
)

// TestStub210: a session's command interpreter runs in supervisor mode on
// the supervisor stack, and each image it runs leaves that context
// exactly as it was (docs/planning/PHASE-210 - DCL in supervisor mode.md,
// subtask 4).
//
// ALICE, an unprivileged user of a multiuser system, runs one program
// after another. Before the first and after each, with DCL waiting at its
// prompt, the test reads the process's context: the PSL, the stack
// pointer, FP, AP, the PC, and the user stack pointer. Each reading must
// be the first one over again, whatever the image did:
//
//   - ZRET returns from its main routine, and ZEXIT calls $EXIT.
//   - ZPSL and ZFP report what an image starts with: a PSL of 03C00000,
//     and a chain of call frames that ends in 0.
//   - ZFAULT stores at address 0.
//   - ZRUIN clears FP, makes SP 4, and returns.
//   - ZOVER writes over its whole stack, the frame it was started on
//     among it, and calls $EXIT.
//   - ZTBIT sets the T bit and the trap enables, and ends on the trace
//     trap that follows.
//   - ZSHIM executes the interpreter's own XFC, which is refused in user
//     mode (F1).
//
// Then a subprocess, whose interpreter starts and ends the same way, and
// the session's LOGOUT, which ends the process by $EXIT from supervisor
// mode with no exit handler declared.
func TestStub210(t *testing.T) {
	testproc.Parallel(t)

	for name, settings := range map[string]map[string]string{
		"fixed":  nil,
		"paging": {"vax.sysgen.paging.enable": "true"},
	} {
		t.Run(name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			stub210(t, settings)
		})
	}
}

// stubContext is what TestStub210 reads of a process whose command
// interpreter waits at its prompt.
type stubContext struct {
	PSL, SP, FP, AP, PC, USP uint32
}

func (c stubContext) String() string {
	return fmt.Sprintf("PSL %08X SP %08X FP %08X AP %08X PC %08X USP %08X", c.PSL, c.SP, c.FP, c.AP, c.PC, c.USP)
}

// stubContextOf reads env's context: the CPU's registers while env holds
// the CPU, and otherwise the hardware PCB that the scheduler saved them
// in.
func stubContextOf(s *multitest.System, env *corevms.Environment) (stubContext, error) {
	if s.C.RTL.System.Current() == env {
		c := s.C.CPU

		return stubContext{
			PSL: uint32(c.PSL()), SP: c.GPR(registers.SP), FP: c.GPR(registers.FP),
			AP: c.GPR(registers.AP), PC: c.GPR(registers.PC), USP: c.PR(registers.USP),
		}, nil
	}

	pcb, err := cpu.ReadPCB(s.C.Mem, env.Stacks.PCBB)
	if err != nil {
		return stubContext{}, err
	}

	return stubContext{
		PSL: uint32(pcb.PSL), SP: pcb.SP[registers.Supervisor], FP: pcb.R[registers.FP],
		AP: pcb.R[registers.AP], PC: pcb.PC, USP: pcb.SP[registers.User],
	}, nil
}

func stub210(t *testing.T, settings map[string]string) {
	t.Helper()

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}, Settings: settings})
	s.C.RTL.System.HostReports = &hostdiag.Reporter{}

	exit := func(status int) []string {
		return []string{fmt.Sprintf("\tPUSHL\t#%d", status), "\tCALLS\t#1,G^SYS$EXIT"}
	}

	security1Program(s, "ZRET", nil, "\tMOVL\t#1,R0")
	security1Program(s, "ZEXIT", nil, exit(9)...)
	security1Program(s, "ZPSL", nil, "\tMOVPSL\tR0")
	security1Program(s, "ZFP", nil, "\tMOVL\t12(FP),R0", "\tMOVL\t12(R0),R0")
	security1Program(s, "ZFAULT", nil, "\tCLRL\t@#0")
	security1Program(s, "ZRUIN", nil, "\tCLRL\tFP", "\tMOVL\t#4,SP")
	security1Program(s, "ZOVER", nil, append([]string{
		"\tMOVL\tSP,R0",
		"10$:\tMOVL\t#^X7F7F7F7F,(R0)+",
		fmt.Sprintf("\tCMPL\tR0,#^X%08X", uint32(corevms.UserStackTop)),
		"\tBLSSU\t10$",
	}, exit(5)...)...)
	security1Program(s, "ZTBIT", nil, "\tBISPSW\t#^XF0", "\tNOP", "\tNOP")
	security1Program(s, "ZSHIM", nil, "\tMOVL\t#64,R0", "\t.BYTE\t^XFC,^X7D")

	programs := []struct{ name, status string }{
		{"ZRET", "%X00000001"},
		{"ZEXIT", "%X00000009"},
		{"ZPSL", "%X03C00000"},
		{"ZFP", "%X00000000"},
		{"ZFAULT", "%X1000000C"},
		{"ZRUIN", ""},
		{"ZOVER", "%X00000005"},
		{"ZTBIT", ""},
		{"ZSHIM", "%X00000024"},
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	remote, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	// The context is read each time the session is back at its prompt
	// with one more status shown, and a comment line typed then lets the
	// script go on.
	var contexts []stubContext

	sample := func(shown int) {
		remote.TypeWhen(func() bool {
			text := remote.Transcript()
			if strings.Count(text, "$STATUS ==") != shown || !strings.HasSuffix(text, "$ ") {
				return false
			}

			ctx, err := stubContextOf(s, remote.Env)
			if err != nil {
				t.Errorf("after %d programs: %v", shown, err)
			}

			contexts = append(contexts, ctx)

			return true
		}, fmt.Sprintf("! %d", shown))
	}

	remote.Type("SET NOON")

	for _, p := range programs {
		remote.Type("MACRO "+p.name, "LINK "+p.name)
	}

	remote.Type("SHOW SYMBOL $STATUS")
	sample(1)

	for i, p := range programs {
		remote.Type("RUN "+p.name, "SHOW SYMBOL $STATUS")
		sample(i + 2)
	}

	remote.Type("SPAWN RUN ZEXIT", "SHOW SYMBOL $STATUS", "SHOW TIME", "LOGOUT")
	op.Type("WAIT 0:00:01", "SHOW TIME", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("the system stopped: %v\n%s\n%s", err, remote.Transcript(), op.Transcript())
	}

	got := remote.Transcript()

	if !strings.Contains(got, "$ SHOW TIME\n  ") || !strings.Contains(got, "ALICE        logged out at ") {
		t.Fatalf("ALICE's session didn't go on to its LOGOUT:\n%s", got)
	}

	if !strings.Contains(op.Transcript(), "$ SHOW TIME\n  ") {
		t.Errorf("the operator's session didn't go on:\n%s", op.Transcript())
	}

	if strings.Contains(op.Transcript(), "PROCFAIL") || strings.Contains(s.Out.String(), "PROCFAIL") {
		t.Errorf("the operator was told of a failure:\n%s\n%s", op.Transcript(), s.Out.String())
	}

	// Each program's status.
	for _, p := range programs {
		_, after, _ := strings.Cut(got, "$ RUN "+p.name+"\n")
		_, rest, _ := strings.Cut(after, "$ SHOW SYMBOL $STATUS\n")
		status, _, _ := strings.Cut(rest, "\n")

		if p.status != "" && !strings.Contains(status, p.status) {
			t.Errorf("RUN %s left%s, want %s", p.name, status, p.status)
		}
	}

	// The subprocess ran its image and logged out, and its status came
	// back.
	if _, after, _ := strings.Cut(got, "$ SPAWN RUN ZEXIT\n"); !strings.Contains(after, `$STATUS == "%X00000009"`) {
		t.Errorf("SPAWN RUN ZEXIT didn't leave %%X00000009:\n%s", after)
	}

	// The interpreter's context: supervisor mode, on the supervisor
	// stack just below its exit control block, no call frame, the user
	// stack pointer at the user stack's high end, and the same before
	// the first image and after every one.
	if len(contexts) != len(programs)+1 {
		t.Fatalf("%d contexts read, want %d:\n%s", len(contexts), len(programs)+1, got)
	}

	first := contexts[0]

	const stubPSL = uint32(registers.Supervisor)<<24 | uint32(registers.Supervisor)<<22

	if first.PSL != stubPSL || first.SP != corevms.SupervisorStackTop-20 || first.FP != 0 ||
		first.USP != corevms.UserStackTop || first.PC < 0x80000000 || first.AP != first.PC+15 {
		t.Errorf("the interpreter's context at its prompt: %v\nwant PSL %08X, SP %08X, FP 0, USP %08X, and PC and AP in its stub, in S0",
			first, stubPSL, uint32(corevms.SupervisorStackTop-20), uint32(corevms.UserStackTop))
	}

	for i, ctx := range contexts[1:] {
		if ctx != first {
			t.Errorf("after %s: %v\nwant what it was before: %v", programs[i].name, ctx, first)
		}
	}

	if t.Failed() {
		t.Logf("ALICE's session:\n%s", got)
	}
}
