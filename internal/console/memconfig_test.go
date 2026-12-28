package console

import (
	"testing"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vm"
)

// Tests of STARTUP.COM's memory sizes, which the vax.memory.* configuration
// items override (read with F$CONFIG).

// memoryLayout is what a boot's INITIALIZE/VAX and VMINIT made, as the
// machine shows it: physical pages, P0, P1, and S0 pages, the
// executive, supervisor, and interrupt stack pointers (VMINIT lays the
// interrupt stack out after the executive stack, so their distance gives
// the interrupt stack's size), and how many pages the supervisor stack
// has, in P1.
type memoryLayout struct {
	physical, p0, p1, s0 uint32
	esp, ssp, isp        uint32
	supervisor           uint32
}

// bootLayout boots STARTUP.COM with the configuration items values sets
// (and none of the others), and returns the layout it made.
func bootLayout(t *testing.T, values map[string]string) memoryLayout {
	t.Helper()

	for _, key := range []string{
		"vax.memory.size", "vax.memory.p0", "vax.memory.p1", "vax.memory.s0",
		"vax.memory.ksp", "vax.memory.esp", "vax.memory.ssp", "vax.memory.isp",
	} {
		if settings.Exists(key) {
			old := settings.Get(key)

			t.Cleanup(func() { settings.Set(key, old) })
		} else {
			t.Cleanup(func() { _ = settings.Delete(key) })
		}

		if v, ok := values[key]; ok {
			settings.Set(key, v)
		} else {
			_ = settings.Delete(key)
		}
	}

	c := bootedConsole(t)
	p0, p1 := c.VMInitSizes()

	if c.RTL.Space.Entries != p0+p1 {
		t.Errorf("process 1's table area has %d entries, want /P0 + /P1, %d", c.RTL.Space.Entries, p0+p1)
	}

	// The supervisor stack's pages are those below its top that
	// supervisor mode owns.
	supervisor := uint32(0)

	for addr := uint32(corevms.SupervisorStackTop) - 512; ; addr -= 512 {
		_, _, pte, err := c.Mem.LookupPTE(c.CPU, addr)
		if err != nil || pte.Protection() != vm.ProtURSW || registers.AccessMode(pte.Owner()) != registers.Supervisor {
			break
		}

		supervisor++
	}

	return memoryLayout{
		supervisor: supervisor,
		physical:   c.Mem.Size() >> 9,
		p0:         p0,
		p1:         p1,
		s0:         c.CPU.PR(registers.SLR),
		esp:        c.CPU.PR(registers.ESP),
		ssp:        c.CPU.PR(registers.SSP),
		isp:        c.CPU.PR(registers.ISP),
	}
}

// TestVaxInitMemoryConfig: with no vax.memory.* items, STARTUP.COM's own
// sizes; with them, theirs, in decimal or %X.
func TestVaxInitMemoryConfig(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}
	def := bootLayout(t, nil)

	if def.physical != 16384 || def.p0 != 16384 || def.p1 != 8192 {
		t.Errorf("default: %d physical, P0 %d, P1 %d pages, want 16384, 16384, 8192", def.physical, def.p0, def.p1)
	}

	// The supervisor stack is in P1, 32 pages below its top; the
	// interrupt stack (an S0 address, as the executive stack's is)
	// follows the executive stack.
	if def.ssp != corevms.SupervisorStackTop || def.supervisor != 32 {
		t.Errorf("default supervisor stack: SSP %08X, %d pages, want %08X, 32", def.ssp, def.supervisor, uint32(corevms.SupervisorStackTop))
	}

	if got := def.isp - def.esp; got != 512*4 {
		t.Errorf("default interrupt stack: %d bytes, want %d", got, 512*4)
	}

	conf := bootLayout(t, map[string]string{
		"vax.memory.size": "%X6000",
		"vax.memory.p0":   "4096",
		"vax.memory.p1":   "2048",
		"vax.memory.s0":   "10000",
		"vax.memory.ksp":  "24",
		"vax.memory.esp":  "10",
		"vax.memory.ssp":  "12",
		"vax.memory.isp":  "6",
	})

	if conf.physical != 0x6000 || conf.p0 != 4096 || conf.p1 != 2048 {
		t.Errorf("configured: %d physical, P0 %d, P1 %d pages, want %d, 4096, 2048", conf.physical, conf.p0, conf.p1, 0x6000)
	}

	// Physical memory the regions leave over is S0's too.
	if want := uint32(0x6000 - 4096 - 2048); conf.s0 != want {
		t.Errorf("configured S0: %d pages, want %d (10000 and what's left over)", conf.s0, want)
	}

	if conf.ssp != corevms.SupervisorStackTop || conf.supervisor != 12 {
		t.Errorf("configured supervisor stack: SSP %08X, %d pages, want %08X, 12", conf.ssp, conf.supervisor, uint32(corevms.SupervisorStackTop))
	}

	if got := conf.isp - conf.esp; got != 512*6 {
		t.Errorf("configured interrupt stack: %d bytes, want %d", got, 512*6)
	}

	// The kernel and executive stacks come first, after the page tables:
	// with the same regions, ESP moves by their growth.
	same := bootLayout(t, map[string]string{
		"vax.memory.p0":  "4096",
		"vax.memory.p1":  "2048",
		"vax.memory.s0":  "10000",
		"vax.memory.ksp": "24",
		"vax.memory.esp": "10",
	})
	base := bootLayout(t, map[string]string{
		"vax.memory.p0": "4096",
		"vax.memory.p1": "2048",
		"vax.memory.s0": "10000",
	})

	if got, want := same.esp-base.esp, uint32(512*((24-20)+(10-8))); got != want {
		t.Errorf("kernel and executive stacks: ESP moved %d, want %d", got, want)
	}
}
