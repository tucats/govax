# Performance studies

This file tracks performance audits of govax's emulator. Each audit is a
**study**: one workload, measured and profiled. Its **observations** record
where the time goes, with the evidence. Its **recommendations** are ranked by
expected gain against risk. Its **implementation log** records what was
changed, with before/after numbers. Later studies use other workloads and
reuse the method below. They also re-measure earlier studies' workloads, so
a fix that helps one program and hurts another shows up.

Contents:

- [Method](#method): tools, conventions, how to profile a run
- [Study index](#study-index)
- [Study 1: PI to 10,000 places](#study-1-pi-to-10000-places)
- [Deferred design issues](#deferred-design-issues)

## Method

### Measuring

`govax -s` prints emulation statistics when govax exits
(`cmd/govax/main.go`'s `printStats`). The ones a study cares about:

| Statistic | What it counts |
|---|---|
| Elapsed Time | Wall time since the process started. Startup (boot, `vax.init`, assembling `kernel.asm`) takes about 5 ms, so for a run of seconds this is effectively execution time. |
| Instructions | `Engine.Step` calls that ran an instruction. |
| Interrupts | Interrupts delivered (`deliverPendingInterrupt`). |
| Page Translations | Full **page-table walks**: TB misses that read a PTE from memory. |
| Single-Byte Reads | `LoadByte` calls. Most are instruction-stream bytes. |
| Multi-byte Reads/Writes | Word, longword, and quadword accesses that stayed within one page. |
| Sequential Cache Tries/Hits | Every virtual-address translation (the single-entry "STC" in front of the TB), and how many it satisfied. |
| TB Cache Tries/Hits | Translations that got past the STC to the 128-entry TB, and how many the TB satisfied. |

The headline metric for comparing studies is **ns per instruction**
(Elapsed ÷ Instructions), since different programs run very different
instruction counts.

With paging on (VMINIT/PAGING), the report ends with a **Paging**
section and a **Page File** section (`printPagingStats`, since Phase 64):
what SHOW MEMORY shows of paging, the page frames on the free and
modified lists and in use, the page faults by how each was resolved, the
pages the modified page writer wrote, the reclaimer's runs, and the page
file's size, use, and committed pages.

### Profiling

`--cpu-profile FILE` (added for Study 1, `cmd/govax/profile.go`) runs Go's
sampling CPU profiler over the whole govax run and writes a pprof profile:

```sh
go build -o /tmp/govax ./cmd/govax
/tmp/govax -s --cpu-profile /tmp/pi.prof run pi 10000
go tool pprof -top -nodecount=40 /tmp/govax /tmp/pi.prof      # flat/cum by function
go tool pprof -list 'cpu.decodeInstruction$' /tmp/govax /tmp/pi.prof  # by source line
go tool pprof -peek 'runtime.mapaccess2_fast64$' /tmp/govax /tmp/pi.prof  # who calls it
go tool pprof -http=:8080 /tmp/govax /tmp/pi.prof             # flame graph
```

Pass the binary as well as the profile so pprof can resolve symbols. The
profiler costs a few percent, so take timings from runs **without**
`--cpu-profile`.

`internal/console`'s `BenchmarkSieve` is an older, in-process benchmark
(Phase 12). It calls `bench.asm`'s SIEVE directly, without VMS, the RTL, or
the debugger's run loop. Use it for quick A/B checks of the CPU core.

### Configuration profiles

govax's settings change what the emulator does per instruction. The most
important is `vax.hardware.clock` (see Study 1, O1). Studies record which
settings they ran under. The `perf` configuration profile
(`~/.govax/govax.json`, created for Study 1) holds audit settings. It is the
same as `default` except that `vax.hardware.clock` is `false`
(deterministic, quantum-driven clock):

```sh
govax --profile perf -s run pi 10000     # quantum clock
govax -s run pi 10000                    # default profile: hardware clock
```

### Temporary instrumentation

Some questions need counters the statistics don't have, such as *why* the
TB misses. Add them as a throwaway patch: build a scratch binary, then
`git checkout` the files. Record the patch's idea and its result in the
study, and don't commit it. If a counter turns out to be useful for every
study, promote it to `-s` as a recommendation.

### Recording a study

1. Record the commit, machine, Go version, command, and configuration profile.
2. Run the baseline at least twice without the profiler, and record the
   `-s` numbers.
3. Profile. Record top functions (flat and cum) and the line-level hot
   spots that matter.
4. Write **observations** (O1, O2, ...): each one a measured fact, with its
   evidence and cost in seconds or percent.
5. Write **recommendations** (R1, R2, ...): change, expected gain, risk,
   fidelity notes, ranked. An estimate is labeled as an estimate.
6. As fixes land, append to the **implementation log**: what changed (commit),
   before/after numbers for this study's workload, and a re-check of earlier
   studies' workloads.

## Study index

| # | Workload | Date | Baseline | Status |
|---|---|---|---|---|
| 1 | `pi.mar`, `run pi 10000` | 2026-10-06 | 9.6 s, 83.3 M instr, 115 ns/instr | R1–R4 done: 3.7 s, 44–45 ns/instr (quantum mode 22.1 → 3.8 s) |

---

## Study 1: PI to 10,000 places

### Workload

`testdata/mar/pi.mar` (also in the default container). It computes π with
multi-precision longword arithmetic (BASE 10⁹) and prints it. The work is in
small loops over longword arrays. The hottest is DIVIDE's:

```
10$:	EMUL	R4, #BASE, (R2)[R5], R6
	EDIV	12(AP), R6, (R3)[R5], R4
	AOBLSS	WORDS, R5, 10$
```

This loop reads an array element (`(R2)[R5]`), reads an argument from the
stack (`12(AP)`), reads a static (`WORDS`), and writes an array element
(`(R3)[R5]`). Several of the loops divide in place, with source and
destination the same array. The run time is O(n²) in the digit count:
1,000 digits take 0.93 M instructions, 3,000 take 7.7 M, and 10,000 take
83.3 M.

### Environment

- Commit `a2ba8b3` plus `--cpu-profile`; Go 1.26.0, darwin/arm64; Apple M5 Max.
- `govax -s run pi 10000`, `default` configuration profile
  (`vax.hardware.clock` = true). Comparison runs used the `perf` profile
  (quantum clock).

### Baseline

Two runs, default profile, no profiler:

| | Run 1 | Run 2 |
|---|---|---|
| Elapsed | 9.589 s | 9.599 s |
| Instructions | 83,323,723 | 83,323,743 |
| Interrupts | 1,065 | 1,067 |
| Page-table walks | 21,034,383 | 21,034,612 |
| Single-byte reads | 329,963,441 | 329,963,487 |
| Multi-byte reads / writes | 89.1 M / 16.1 M | same |
| STC tries / hits | 435.1 M / 314.9 M (72%) | same |
| TB tries / hits | 120.2 M / 99.2 M (82.5%) | same |

That is **115 ns per instruction** (8.7 M instructions/s). Per instruction:
5.2 translations, 4.0 single-byte reads, and 0.25 page-table walks.

With the `perf` profile (quantum clock) the same program takes **21.5 s,
222.2 M instructions, and 13.9 M interrupts** (see O2).

### Profile summary

Default profile, 9.43 s of samples:

| Function | flat | cum | Notes |
|---|---|---|---|
| `time.Now` (`runtime.walltime` + `nanotime1`) | 3.0 s | **3.12 s (33%)** | `Engine.Step`'s hardware clock (O1) |
| `cpu.decodeInstruction` | 0.96 s | 3.53 s (37%) | includes operand decode and I-stream reads |
| `cpu.decodeOperand` | 1.08 s | 2.47 s (26%) | |
| `Engine.Step` | 0.65 s | 8.82 s | |
| instruction handlers (all) | | ~1.10 s (12%) | the actual work |
| `vm.(*Memory).LoadByte` | 0.29 s | 0.92 s | |
| `vm.(*Memory).translate` | 0.45 s | 0.61 s | |
| `vm.(*Memory).phys` | 0.37 s | 0.37 s | |
| `cpu.(*Table).HandlerFor` (map lookup) | | 0.28 s (3%) | O6 |
| debugger `runLoop` checks | | ~0.35 s (4%) | O7 |

So of 115 ns per instruction, about 38 ns is reading the clock, about 40 ns
is decode, about 14 ns is the instruction itself, and the rest is memory
access and loop bookkeeping.

### Observations

**O1. The hardware clock reads the wall clock on every instruction: 33% of
the run.** With `vax.hardware.clock` set, `Engine.Step`
(`internal/cpu/engine.go`) calls `time.Now().UnixMilli()` before every
instruction to see whether a millisecond has passed. On macOS that is a
real `walltime` + `nanotime` pair, about 37 ns, and costs 3.1 s of the 9.4 s.
Once per millisecond it also does a second `time.Now()` and a `time.Date`
for TODR.
- *Experiment:* reading the clock only every 1024th instruction (about every
  90 µs at this speed, still well under the 1 ms tick) took the run to
  **7.2–7.9 s** with identical digits.
- `checkLimits` has the same pattern: with `--time-limit` set it calls
  `time.Now()` every instruction. This run didn't set one.
- In hardware-clock mode, the number of clock interrupts depends on how fast
  the host runs, so the instruction count varies slightly from run to run.

**O2. In deterministic (quantum) mode, about 62% of instructions are the
clock interrupt handler.** `vax.init` (inherited from eVAX's) does `set
quantum 1`, so `tickQuantum` ticks the interval clock on *every*
instruction. `kernel.asm` sets NICR = −11, so the interval clock interrupts
every 11 instructions. Instrumented counts for the `perf` run: 222,168,241
ticks; 13,885,514 interval interrupts (vector `0xC0`), the only interrupt
apart from one console write. Each interrupt runs `exe$interval`
(INCL, PUSHL, MFPR, TSTL, BEQL, INCL, MTPR, MTPR, MOVL, REI, about 10
instructions). That adds about 139 M instructions to PI's 83 M: 2.7× the
instructions, 2.2× the time. Each interrupt also allocates a `*Fault` (O8),
and each REI runs `InvalidateProtection` over all 128 TB entries (5% of that
profile).
- The handler only counts ticks and increments TODR. In hardware-clock
  mode, `Step` *also* overwrites TODR from the host clock every millisecond,
  so the handler's increment is redundant there.
- Per the author (2026-10-06), the interval clock is a holdover from eVAX's
  hardware emulation. govax's focus is now running VMS programs, and the
  clock mainly serves the microkernel's console output. See R1 and the
  deferred design issues.

**O3. Decode copies a 360-byte struct about three times per instruction:
about 1.2 s (13%).** `Decoded` holds six 56-byte `Operand`s (360 bytes).
`decodeInstruction` builds one on its stack and returns it by value
(`return d`: 0.43 s). `Step` copies it into `e.decoded` (0.21 s). Each
`decodeOperand` builds an `Operand` and returns it by value
(0.15 s + 0.24 s for the `d.Operands[i] = op` store), and `decodeGeneral`
and `decodePCRelative` take and return one by value too. Most instructions
use two or three operands, but all six slots are zeroed and copied every
time. `Operand` itself is padded: `Access`, `Kind`, `Reg`, and `Size` are
each an 8-byte `int` holding values below 256.

**O4. TB misses are almost all read/write thrashing of one entry: 99.6% of
21 M page-table walks.** A TB entry (`internal/vm/tb.go`) keeps the access
type it was filled for (`protMode`), and `translate` hits only when
`entry.protMode == access`. A page that is read and then written (or the
reverse) misses every time the access type changes, and does a full walk:
- the P0 PTE's own address is translated (a recursive S0 translation,
  through the TB and STC again),
- the PTE is read from physical memory and its protection checked,
- the entry is refilled for the new access type.

Instrumented miss reasons for this run: 20,954,872 access-type mismatches,
81,253 tag (page) mismatches, and 55 invalid entries. By region: P0
20.87 M, P1 77 K, S0 88 K. PI's loops read and write the same arrays, and
the in-place divide reads and writes the same element, so nearly every
iteration pays a walk.
- With access type out of the key, the TB's geometry (direct-mapped, 32
  entries per region, indexed by the low 5 bits of the page number) isn't
  a problem for this workload. Only 81 K misses are conflicts. Other
  workloads with larger working sets may disagree; recheck it in later
  studies.
- On a hit, `translate` doesn't re-check protection against the current
  mode. Correctness depends on `InvalidateProtection` running at every mode
  change (REI, CHMx, AST delivery). This is eVAX's design. It is safe, but
  every REI then costs a 128-entry sweep (O2).

**O5. The instruction stream is read a byte at a time through full
translation: 330 M `LoadByte` calls, about 4 per instruction.** The
opcode, each operand specifier byte, and each byte displacement is its own
`LoadByte`. Each one is a call chain
(`LoadByte` → `Translate` → `translate` → `phys`) that checks MAPEN and the
STC, bounds-checks RAM against ROM and NVRAM, and returns a one-byte slice.
`translate` is too large to inline. The specifier-byte read alone in
`decodeOperand` costs 0.76 s. The STC is a single entry shared by
instruction fetch and data, so any operand in another page evicts the code
page. As a result 120 M of 435 M translations (28%) miss the STC, all of
them page mismatches.

**O6. Handler dispatch is a map lookup: 0.28 s (3%).** `Table.HandlerFor`
looks the handler up in a `map[*Instruction]Handler` every instruction
(`runtime.mapaccess2_fast64` + `memhash64`). `Table.Lookup` has already
found the `*Instruction` by array index, so the handler could be a field on
it.

**O7. The debugger's run loop adds per-instruction checks: about 0.35 s
(4%).** A plain `RUN` runs through `debugger.runLoop`
(`internal/debugger/runcontrol.go`). It calls `traceHit`, `breakpointHit`,
`instructionBreakpointHit`, `returnDue`, a `trace(pc)` closure and its
`finish`, `watchHit`, `signalBreak`, and `unhandledBreak` around every
`Step`, even with no breakpoint, watch, or trace set. `Step` itself also
calls `checkLimits`, `checkAttention` (an atomic load), and `deliverAST`
(through `console.NextAST` → `corevms.NextAST`) every instruction. Each is
cheap, but together they are a few nanoseconds per instruction.

**O8. Each interrupt allocates.** `deliverPendingInterrupt` returns
`HandleFault(&Fault{...})`, a heap allocation. This doesn't matter at
1 K interrupts (default profile). At 13.9 M (quantum mode) it shows as
`mallocgc` and GC work (about 3%). Exceptions on the instruction path use
the same `*Fault` pattern.

**O9. Smaller items, noted but not costed:**
- `phys()` checks the ROM and NVRAM ranges only after the RAM range, so the
  common case is cheap. But it returns a slice, so every access pays a slice
  header and a bounds check.
- The `-s` counters (`singlebyteReadCount++` and so on) are plain
  increments on the hot path. They are cheap, and they are what made this
  study possible, so keep them.
- About 2% of samples are Go runtime preemption wakeups (`gopreempt_m` →
  `wakep`). That is the scheduler's normal treatment of a goroutine that
  never blocks; nothing to fix.

### Recommendations

Ranked by expected gain for this workload against risk. Gains are estimates
from the profile, except where an experiment measured them. Expect them to
overlap: removing one cost makes the others a larger share of what's left.

**R1. Stop reading the wall clock per instruction, and rethink the interval
clock (O1, O2). Gain: 20–33% (measured: 9.6 → 7.2–7.9 s). Risk: low for the
first step.**
*Status (2026-10-06): done, by way of step 3 below. The microkernel no
longer uses the interval clock or the console transmit interrupt, and the
engine keeps time without either. Step 2's quantum change turned out
unnecessary (see the implementation log).*
1. *Short term:* in hardware-clock mode, check the time only every N
   instructions (N a power of two, e.g. 1024, so the test is a mask). Better
   still, have a goroutine with a `time.Ticker` set an atomic "tick due"
   flag that `Step` tests, as `checkAttention` already does for Ctrl-C/Y.
   Compute TODR from a base time when it's read (MFPR) or on the tick, not
   with `time.Date` per tick. Do the same for `checkLimits`'s
   `--time-limit` check.
2. *Deterministic mode:* `set quantum 1` makes the interval clock run 1.6
   handler instructions for every program instruction. Raising the quantum
   (e.g. 1000 instructions per emulated millisecond) would cut that to
   noise. That changes how many instructions a fixed-length emulated
   interval takes, so check what depends on it first: `$GETTIM`/`clockTicks`
   (`internal/cpu/systime.go`), any oracle test that counts instructions or
   interrupts, and the console-output path.
3. *Longer term (the author's note, 2026-10-06):* the interval interrupt
   mostly serves the microkernel's console output. Replacing that with an
   XFC or another emulator exit, and dropping the per-instruction clock
   tick, would remove the clock from the hot path in both modes. This needs
   a design decision; see [Deferred design
   issues](#deferred-design-issues).

**R2. Decode in place, and shrink `Operand` (O3). Gain: about 10–13%.
Risk: low; mechanical, and covered by the CPU tests and oracles.**
*Status (2026-10-06): done. The measured gain was much larger than the
estimate: 37–40% (see the implementation log).*
- Have `decodeInstruction` fill `*Decoded` (`&e.decoded`) and
  `decodeOperand` fill `*Operand`, not return values. Reset only the fields
  a decode sets, not all six slots.
- Narrow `Operand`'s fields: `AccessKind`, `OperandKind`, and the size to
  `uint8`, and `Reg` in `Operand` to a byte-sized type. That takes it from
  56 bytes to about 32, which shrinks every remaining copy (handlers take
  `Operand` by value in `Load`/`Store`).

**R3. Make a TB entry valid for both reads and writes (O4). Gain: about
5–8% here (21 M page-table walks removed), more for write-heavy programs.
Risk: medium. This is the VM core; fidelity matters.**
*Status (2026-10-06): done. The walks are gone (21.0 M → 59), but the
measured gain was smaller than the estimate: 2–4%, since a walk cost only
about 7 ns. It also fixed a PROBE bug (see the implementation log).*
- Key entries on the page alone. Cache the PTE's protection code and its
  modify (M) bit in the entry.
- On a hit, check protection against the current mode and access with a
  precomputed table (protection code × mode × access → allowed: 16 × 4 × 2
  bits). This is cheaper than a walk, and it means a mode change no longer
  needs `InvalidateProtection`'s 128-entry sweep. That also closes the
  "hit doesn't re-check protection" dependence noted in O4. The sweep can
  stay as a harmless flush.
- A write hit on an entry whose M bit is clear takes the slow path once, to
  set M in the PTE, and then marks the entry modified.
- Fault behavior (which fault, and its parameters) must stay exactly as it
  is. The existing `internal/vm` tests cover the TB and translation, and
  `TestTB*` should gain read-then-write cases.
- Leave the TB's geometry alone for now (only 81 K conflict misses). Look
  again when a study shows conflicts.

**R4. Fetch the instruction stream through a cached page (O5). Gain: about
8–10%. Risk: medium.**
*Status (2026-10-06): done, as an instruction-fetch window in
`internal/vm` that every TB invalidation empties, rather than with a
generation number. The measured gain was 15% (see the implementation
log).*
- Give the engine an instruction-fetch window: the physical base of the
  page holding the PC, the virtual page it maps, and a TB generation number
  (bumped on every TB invalidation) to tell when it is stale. Opcode,
  specifier, and displacement reads within the page then become
  `ram[base+offset]` with no call chain. Crossing a page, or a stale
  generation, refills the window through `translate`, so faults and access
  checks behave as they do now.
- A cheaper first step that captures part of the gain: split the STC into
  separate instruction and data entries, so data operands stop evicting the
  code page.

**R5. Add an inlinable fast path to the memory accessors (O5, O9). Gain:
about 3–5%. Risk: low.** `LoadByte`, `LoadLongword`, `StoreLongword`, and
the rest call `translate` and `phys` unconditionally. A small check that the
compiler can inline (STC hit, address inside `ram`) followed by a direct
`binary.LittleEndian` read on `ram` would skip both calls in the common
case, leaving the existing path as the slow path. Do this after R3 and R4,
since they change what the fast path checks.

**R6. Put each instruction's handler on its `Instruction` (O6). Gain:
about 3%. Risk: very low.** Register handlers into a field of
`Instruction` (or a parallel slice indexed by the table position) instead
of `Table.handlers`. Keep `HandlerFor` for callers outside the hot path.

**R7. Skip the debugger's per-instruction checks when nothing is armed
(O7). Gain: about 3–4%. Risk: low to medium; the debugger's oracle tests
cover it.** Keep a single "anything armed?" summary, updated when
breakpoints, watchpoints, traces, or step/return conditions change. When
it's false, run `Engine.Step` in a tight inner loop and leave only on a
stop condition: an error, a halt, Ctrl-C/Y, or a change to the armed
state. The same idea applies inside `Step`: fold the limit, attention, and
AST checks behind one "slow path pending" flag that their setters raise.

**R8. Avoid allocating on interrupt and exception delivery (O8). Gain:
negligible in the default profile; about 3% in quantum mode until R1 lands.
Risk: low.** Pass the `Fault` by value or use a per-engine scratch `Fault`
on the delivery path.

**Not recommended yet: a predecoded instruction cache.** Caching each
instruction's decode by physical PC is the usual next big step for
interpreters. Here decode has side effects (autoincrement and
autodecrement change registers; indexed and deferred modes read memory), so
only the *shape* of each specifier could be cached, not its resolved
operands. Code-page writes would also need invalidating. Reconsider once
R1–R7 have been measured, if decode still dominates.

**Instrumentation follow-ups:**
- Add a `BenchmarkPI` (`internal/console`, beside `BenchmarkSieve`) that runs
  `pi.exe` for a fixed, smaller digit count (e.g. 2,000), so each change can
  be A/B-tested with `go test -bench` and `benchstat`.
- Have `-s` print instructions per second and ns per instruction, and say
  which clock mode was used.
- Rename the `-s` labels to say what they count: "Page Translations" is
  page-table walks, and the "Sequential Cache Tries" line counts every
  translation. (Also fix the "Elapased" typo.)
- Consider a `-s` breakdown of TB misses by reason (tag, access type,
  invalid), like the temporary counters this study used.

### Implementation log

Instrumentation only so far:

- 2026-10-06: `--cpu-profile FILE` global option (`cmd/govax/profile.go`,
  `grammar.go`; stopped in `main.go` once `govaxApp.Run` returns).
- 2026-10-06: `perf` configuration profile in `~/.govax/govax.json`
  (local, not in git): the `default` profile's settings with
  `vax.hardware.clock` = false. `vax.debug.registers` was not copied over.

**R1: the microkernel off the clock; a synthetic clock (2026-10-06).**
Done as R1's step 3, in three commits, each tested on its own.

1. *Console output through an XFC* (`a01e8d0`). The microkernel's
   `exe$put_one` wrote the console a character at a time: a CHMK into
   kernel mode per character, `MTPR` to the transmit data register
   (TXDB), then a spin on `exe$tx_ready` until the console-transmit
   interrupt's handler (`exe$tx`) set it again. A queued interrupt is only
   admitted on a clock tick, so output needed the clock running. Now
   `exe$put_one` hands the emulator the whole string in one new XFC,
   `XFC$CONSOLE_PUT` (code 4, govax's own: R0 is a string descriptor's
   address; `internal/cpu/xfc.go`, `SystemServices.ConsoleWrite`), or a
   single character to `XFC$CONSOLE_WRITE`. CHMK 0 (`exe$$put_console`)
   uses `XFC$CONSOLE_WRITE` too. `exe$initialize` no longer enables the
   transmit interrupt, and `exe$tx_ready` is gone; `exe$tx` is left as a
   bare `REI` for a program that enables the interrupt itself. The TXCS/
   TXDB emulation in `procreg.go` is unchanged.
   - Output is byte-identical (ABOUT, the boot banner, PI).
   - Two regression fixtures, `input.asm` and `test.asm`, used to spin
     forever on the ready flag (their test doesn't run `exe$initialize`,
     so the interrupt was never enabled). They now complete, and
     `TestRegression_rtlDependentAsmFixtures` expects that.
     `TestAssemble_kernelThenHelloRunsBounded` no longer has to enable
     TXCS by hand.
2. *The interval clock stays stopped* (`482df1f`). `exe$initialize` no
   longer loads NICR, sets TODR, or starts ICCS. `exe$interval` stays in
   the SCB for a program that starts the clock itself. Nothing else
   depended on its interrupt: the RTL's timers and `$GETTIM` already run
   on `Engine.SystemTime` (`clockTicks` in quantum mode), not on the
   handler's tick count. PI to 2,000 places in quantum mode went from
   9.33 M instructions and 583 K interrupts to 3.50 M and none.
3. *A synthetic clock* (`5372e55`, `internal/cpu/clock.go`).
   - TODR is computed when it's read (`MFPR`, and the console's SHOW and
     SET through `Engine.ReadPR`/`TODR`/`SetTODR`): 10 ms units since
     January 1st by the emulated system time, plus an offset that a write
     sets. Nothing has to store it every millisecond. It also reads
     correctly now. Before, the console's `SHOW CLOCK` showed
     `JAN-01 00:00:00`, since TODR was written only while instructions ran
     (hardware mode) or counted from 1 (quantum mode).
   - In hardware-clock mode, `Step` reads the host clock only every 1,024
     instructions (a mask test on the instruction count), and then only
     while the interval clock is running or an interrupt is queued
     (`pollHostClock`). The `--time-limit` check in `checkLimits` is
     batched the same way.
   - Quantum mode is unchanged: `tickQuantum` still counts instructions
     into emulated milliseconds, which keeps timers deterministic.
   - New tests in `internal/cpu/clock_test.go` cover TODR, `MTPR`/`MFPR`
     of TODR, and when the host clock is polled.

Results, PI to 10,000 places (same machine, same session; the old build
is `0bdb2b3`, before R1):

| | Old, default | New, default | Old, `perf` (quantum) | New, `perf` (quantum) |
|---|---|---|---|---|
| Elapsed | 9.95 s | 7.22 s, 7.32 s | 22.10 s | 7.46 s, 7.78 s |
| Instructions | 83,324,133 | 83,313,083 | 222,168,223 | 83,313,083 |
| Interrupts | 1,106 | 0 | 13,885,515 | 0 |
| Page-table walks | 21.0 M | 21.0 M | 149.5 M | 21.0 M |
| ns per instruction | 119 | 87–88 | 99 | 90–93 |

- Default profile: 27% faster, within the 20–33% R1 estimated. `time.Now`
  no longer shows in the profile: of 6.7 s of samples, `Step`'s own
  decode and memory work is what's left (decode 52% cum, `LoadByte` 15%,
  the handler map lookup 6%), so R2–R6 now have larger shares.
- Quantum profile: 2.9× faster, and the program's instructions are now
  all it runs. The extra 128 M page-table walks that came with the
  interrupts are gone too; most likely they were refills after each
  handler REI's `InvalidateProtection` sweep (O2, O4), though this run
  didn't instrument that.
- Both modes now run exactly the same 83,313,083 instructions, run after
  run, with no interrupts. In hardware mode the count used to vary a
  little with host speed (O1).
- Quantum mode is still about 3% slower than default: with `set quantum 1`
  (`vax.init`), `tickQuantum` calls `tickIntervalClock` and
  `scanInterruptQueue` on every instruction, each of which now returns at
  once. Step 2 of R1 (a larger quantum) would remove that, but it also
  changes how fast emulated time runs for timers, so it isn't worth the
  behavior change for 3%. Folding these checks behind R7's "slow path
  pending" flag is the better route.
- The digits are identical in every run.
- Earlier workloads: `BenchmarkSieve` (Phase 12, quantum mode, no
  microkernel initialization, so no clock was ever running) is unchanged
  at 11.19 ms/op, old and new.

Found along the way, and fixed separately (2026-10-06): `govax --time-limit
1s run pi 10000` ran to completion, in the old build and the new. A one-shot
command runs from inside `vax.init` (`INCLUDE/COMMAND_LINE`), but
`cmd/govax` applied `--instruction-limit` and `--time-limit` only after
`vax.init` finished, to keep them off the boot sequence, so they never
reached a one-shot command. The console now holds the limits
(`Console.SetRunLimits`) and applies them (`ApplyRunLimits`) just before the
one-shot command and before the interactive prompt. With the fix the same
command stops at 1.0 s with `%GOVAX-I-TIMELIMIT`.
`TestRun_limitsStopAOneShotRun` covers both limits. A one-shot run that a
limit stops now also fails: govax exits with status 124 (timeout(1)'s
convention), showing the limit message only once.

**R2: decode in place; a 24-byte `Operand` (2026-10-06).** Two commits,
each tested on its own.

1. *Decode in place* (`f1933bb`). `decodeInstruction` fills in its
   caller's `*Decoded`, and `decodeOperand` (with `decodePCRelative`,
   `decodeGeneral`, `pcRelativeTarget`, and `displacementTarget`) an
   `*Operand`, rather than returning them by value. Each operand slot an
   instruction uses is reset as it is decoded. The slots past
   `OperandCount` are left as an earlier instruction left them, and
   `Decoded`'s comment says nothing may read them.
   - `Step` decodes straight into one of two buffers in the `Engine`
     (`decoded [2]Decoded`), the one that isn't current, and makes it
     current only if the decode succeeds. Decoding into a single buffer
     would have left a half-decoded instruction behind on a decode fault.
     `LastDecoded` (the debugger's `STEP`, the console's operand trace)
     would then show it, or, for an undefined opcode, an instruction with
     a nil `Instruction`. With two buffers it still shows the last
     instruction decoded whole, as it did when `Step` copied a decode into
     place only on success.
   - The tests keep the old value-returning shape through two helpers,
     `decodeInstructionValue` and `decodeOperandValue`
     (`internal/cpu/decodehelpers_test.go`).
2. *A narrower `Operand`* (`090cdd5`). `AccessKind`, `OperandKind`, and
   `vax.Reg` are now `uint8`, and `Operand.Size` is a `uint8` placed
   beside them, so Go packs the struct with no padding: 24 bytes, down from
   56 (`Decoded`: 168 bytes, down from 360). Where a size is passed on as
   an `int`, callers convert it with `int(op.Size)`. `TestOperandSize`
   keeps it at 24.

Results, PI to 10,000 places (same machine, same session; the old build
is `7b3e595`, after R1):

| | Old, default | New, default | Old, `perf` (quantum) | New, `perf` (quantum) |
|---|---|---|---|---|
| Elapsed | 7.27–7.99 s | 4.62 s, 4.62 s | 8.39 s, 8.44 s | 4.81 s, 4.83 s |
| Instructions | 83,313,083 | 83,313,083 | 83,313,083 | 83,313,083 |
| ns per instruction | 87–96 | 55 | 101 | 58 |

- Step 1 alone took the default run from 7.3–8.0 s to 4.4–4.6 s, about
  three times R2's estimate. O3 had costed only the lines that copy a
  `Decoded` or an `Operand` (1.2 s). The flat time in `decodeInstruction`
  and `Step` was nearly all that copying and the zeroing of a fresh
  360-byte `Decoded`, more than the line-level attribution showed. Flat
  time fell from 1.64 s to 0.14 s in `decodeInstruction`, and from 0.71 s
  to 0.20 s in `Step`.
- Step 2 is lost in the noise on PI (4.49–4.54 s before it, 4.49–4.57 s
  after). It mostly makes the remaining copies smaller (handlers pass an
  `Operand` by value to `Load` and `Store`), and those copies were already
  cheap.
- The output is byte-identical to the old build's.
- Earlier workloads: `BenchmarkSieve` went from 11.46 ms/op (old build) to
  6.40 ms/op after step 1, and to 6.28 ms/op after step 2.
- New profile, default run (4.27 s of samples): decode is 46% cum
  (`decodeOperand` 36%), `LoadByte` 19%, `translate` and `phys` 19% between
  them, and the handler map lookup 6%. So R4 and R5 (instruction fetch and
  the memory accessors) and R6 (the map) now have the largest shares.
  Page-table walks are unchanged at 21.0 M, which leaves R3's gain where
  it was in absolute terms and a larger share of the run.

**R3: one TB entry for reads and writes (2026-10-06).** One commit
(`b7be6f4`), done as R3 proposed.

- *The entry* (`internal/vm/tb.go`). A `tbEntry` caches the page's
  protection code and modify (M) bit, and `grants`: for each of the four
  access modes, how much a hit may let through, as a `tbGrant` (none,
  reads, or reads and writes). It comes from `protGrants`, the protection
  check precomputed for all 16 codes and 4 modes (`TestProtGrantsMatchesAllows`
  checks it against `Protection.allows`), and is held to reads while M is
  clear. The values are ordered so that a hit is one comparison,
  `tbGrant(access) < entry.grants[mode]`, and an empty entry (all zero)
  grants nothing.
- *The hit* (`translate`). The TB hits when the page matches and the
  grant for the CPU's current mode lets the access through. Everything else
  walks the page table, as before: a page not cached, a page's first write
  (the walk sets M in the PTE and refills the entry with M set), and an
  access the protection code denies, which the walk reports as the same
  fault, with the same parameters, it always has.
- *The STC*. It keeps one grant, the cached entry's for the mode at fill
  time, so a read hits a slot a write filled and the reverse once M is
  set. It doesn't check the mode on a hit, to stay as cheap as it was, so
  it must still be emptied at a mode change.
- *Mode changes*. Since a TB hit checks the current mode,
  `InvalidateProtection` no longer sweeps the 128 entries; it only empties
  the STC. Pages stay cached across REI, CHMx, and AST delivery.
- *A fidelity fix along the way*. PROBER/PROBEW lower the CPU's mode to
  the probed mode around their translations without
  `InvalidateProtection` (as eVAX's `emul_probe` does). With the old TB, an
  entry cached by a kernel-mode read hit any later read, whatever the
  mode, so probing a kernel-only page for user mode after the kernel had
  read it reported it accessible. Now the hit checks the probed mode.
  Logged in `docs/DEVIATIONS.md`; `TestProbeTranslateChecksProbedMode`
  fails on the old TB. The STC a probe fills under the lowered mode can
  only under-grant, since a less privileged mode never may do more.
- *SHOW TB*. Each entry's `MODE=` now says what a hit lets the current
  mode do (`KERNEL WRITE`, `KERNEL READ`, or `-NONE-`), not the access
  type it was last checked for (`vm.TBEntry.Permits`).
- *Tests*. New `internal/vm` tests cover read-then-write (one walk, to
  set M, then TB hits both ways), write-then-read (an STC hit), a hit
  checked against the current mode (a kernel-cached, kernel-only page
  faults from user mode, with the uncached fault's kind, address, and
  mask), and a write to a read-only page. The tests that expected a mode
  change to make the TB miss now expect the STC to empty and the TB to
  hit (`internal/vm`, `internal/cpu`'s `setModeStack`, the console's
  `SET PSL`).

Results, PI to 10,000 places (same machine, same session; the old build
is `3d107cf`, after R2):

| | Old, default | New, default | Old, `perf` (quantum) | New, `perf` (quantum) |
|---|---|---|---|---|
| Elapsed | 4.43–4.64 s | 4.28–4.50 s | 4.61 s, 4.63 s | 4.51 s, 4.52 s |
| Instructions | 83,313,083 | 83,313,083 | 83,313,083 | 83,313,083 |
| Page-table walks | 21,014,393 | 59 | | |
| Multi-byte reads | 89.1 M | 68.1 M | | |
| STC tries / hits | 435.1 M / 314.9 M | 414.1 M / 314.9 M | | |
| TB tries / hits | 120.2 M / 99.2 M | 99.2 M / 99.2 M | | |
| ns per instruction | 53–56 | 51–54 | 55–56 | 54 |

- In alternating runs of the two builds, the new one was faster every
  time, by 1–4% (old 4.55/4.56/4.64 s, new 4.50/4.46/4.45 s).
- That is less than R3's 5–8% estimate. The walks went (the 21 M
  multi-byte reads they did for PTEs, and the 21 M translations of the
  PTEs' own S0 addresses, went with them), but a walk was cheap: the PTE's
  S0 page was nearly always in the TB, so a walk cost about 7 ns. In the
  profile, `translate`'s cumulative time went only from 0.54 s to 0.52 s
  of about 4.1 s; its flat time went up a little (0.37 → 0.43 s) with
  the mode read and grant lookup on each TB hit.
- The TB now misses only 59 of its 99.2 M tries. What's left is the
  STC's 99.2 M misses (24% of translations), each now a TB hit. They are
  page mismatches (O5), mostly the single slot losing the code page to a
  data operand and back, which R4 (an instruction-fetch window, or
  separate instruction and data STC slots) addresses.
- The output is byte-identical to the old build's.
- Earlier workloads: `BenchmarkSieve` went from 6.60–6.69 ms/op to
  6.45–6.51 ms/op.
- The gain should be larger for programs that change mode often (system
  services, ASTs), since a mode change no longer costs a 128-entry sweep
  and the walks that followed it. PI changes mode only a few times.

**R4: an instruction-fetch window (2026-10-06).** One commit
(`8b1a6c1`), done as R4's first bullet proposed, with two changes of
detail: the window lives in `internal/vm` (beside the STC) rather than in
the engine, and it is emptied directly instead of being checked against a
TB generation number.

- *The window* (`internal/vm/fetch.go`). It holds one page of the
  instruction stream: the virtual address of its first byte, the physical
  address that byte maps to, and whether it is filled (`limit`, 512 or 0,
  so a hit is one subtraction and one comparison). `FetchByte`,
  `FetchWord`, and `FetchLongword` read a page in the window straight from
  `ram`. A fetch outside it, one that runs off the page's end, or one from
  a page not wholly in RAM (ROM, NVRAM) takes the old path (`LoadByte` and
  so on, unchanged) and then points the window at the fetched page. Data
  accesses never touch it, so an operand in another page no longer evicts
  the code page.
- *Keeping it correct*. The window can't hold a translation the old path
  wouldn't have made:
  - `stcFlush` empties it too, so everything that empties the STC (TBIA,
    TBIS, a console PTE write, `InvalidateProtection` at every mode
    change, every translation fault) empties the window.
  - `SyncFetchWindow`, which `Step` calls once before decoding each
    instruction (and `PeekInstruction` before its fetch), empties it when
    MAPEN or the current mode differs from when it was filled. MAPEN is
    written directly in several places (exception delivery turns it off
    to read the SCB; the console's VMINIT and SET MAPEN) that don't go
    through `internal/vm`. The mode check repeats what
    `InvalidateProtection` guarantees, as a safety net. Checking once per
    instruction, not per byte, keeps the fetch itself minimal; decode
    can't change MAPEN, the mode, or a mapping part-way through an
    instruction.
  - It caches where the page is, not its bytes, so a store into the code
    page is fetched at once.
  - A PTE rewritten in memory without TBIS keeps its old mapping in the
    window until something empties it. That is the rule a real VAX's TB
    imposes (and the old TB and STC already behaved this way); the only
    difference is that with TBDR set (TB disabled), an STC miss used to
    walk the page table, and a window hit doesn't.
- *The decoder* (`internal/cpu/decode.go`, `operand.go`). Every
  instruction-stream read uses a Fetch method: `fetchSized` (beside
  `loadSized`) for branch displacements and implicit and `I^#`
  immediates, and the Fetch methods for opcodes, specifiers,
  displacements, and absolute addresses. Data reads (a deferred mode's
  pointer) stay on the Load path. Sixteen-byte immediates (octaword,
  H_floating) also stay there, since they are rare.
- *Inlining*. `FetchByte` can't be inlined: its call to the slow path
  alone takes most of Go's inlining budget (cost 99–105 against 80).
  Non-inlined, it was 15% of the profile at about 1.7 ns a call. So
  `TryFetchByte`, the fast path with no call in it, is inlined at the two
  busiest sites, the opcode and each specifier byte, which fall back to
  `FetchByte` on a miss. That was worth a further 9% on its own (4.06–4.14 s
  without it, 3.71–3.75 s with it).
- *Statistics*. `-s` reports `Fetch Window Hits` and `Fetch Window Fills`.
  Window hits don't translate, so they no longer count as STC tries or
  single-byte reads.
- *Tests*. `internal/vm/fetch_test.go`: every Fetch method returns what
  the matching Load returns, including across a page boundary into an
  unrelated physical page; window hits don't translate; a data access
  leaves the window alone; a store is seen; TBIS, TBIA, and
  `InvalidateProtection` each empty it, and a remapped page is fetched
  from its new physical page; `SyncFetchWindow` empties it on a change of
  mode or MAPEN only; a fetch that faults reports the same fault as
  `LoadByte` and leaves the window empty; a ROM page isn't cached.
  `internal/cpu/fetch_test.go` decodes an instruction that runs from one
  page into an inaccessible one (an access violation at the second page's
  first byte), then, after the page is made valid and TBIS'd, decodes it
  whole.

Results, PI to 10,000 places (same machine, same session, alternating
runs; the old build is `7c91e4e`, after R3):

| | Old, default | New, default | Old, `perf` (quantum) | New, `perf` (quantum) |
|---|---|---|---|---|
| Elapsed | 4.33–4.37 s | 3.66–3.72 s | 4.61 s, 4.62 s | 3.83 s, 3.85 s |
| Instructions | 83,313,083 | 83,313,083 | 83,313,083 | 83,313,083 |
| Single-byte reads | 329.9 M | 93 K | | |
| STC tries / hits | 414.1 M / 314.9 M | 58.3 M / 6.1 M | | |
| TB tries / hits | 99.2 M / 99.2 M | 52.2 M / 52.2 M | | |
| Fetch window hits / fills | | 355.9 M / 56 K | | |
| ns per instruction | 52 | 44–45 | 55 | 46 |

- 15% faster in default mode, 17% in quantum mode, more than R4's 8–10%
  estimate. The window serves 356 M instruction-stream reads (about 4.3 per
  instruction) and is refilled only 56 K times.
- The output is byte-identical to the old build's, in both modes.
- Earlier workloads: `BenchmarkSieve` went from 6.31–6.40 ms/op to
  5.05–5.09 ms/op (20%).
- New profile, default run (3.26 s of samples): decode is 33% cum
  (`decodeOperand` 27%, `TryFetchByte` 5%, the non-inlined `FetchByte`
  and `FetchLongword` under 2% each). `translate` is down to 3% cum and
  `phys` under 1%. The handler map lookup (`HandlerFor`, R6) is now 12%,
  the largest single item, and the debugger's run loop (R7) about 8%.
  `Operand.Load` and `Store` are 11% and 5%.
- With the instruction stream gone from it, the STC sees only data, and
  hits only 10% of the time (6.1 M of 58.3 M); PI's loops touch two or
  three arrays in turn. Every miss is a TB hit, so this costs little now,
  but it bears on R5: its fast path should test the TB entry (or a few
  data slots), not just the single STC slot.

---

## Check: the scheduler hook (Phase 44, 2026-10-07)

Phase 44's subtask 2 gave `Engine.Step` a scheduling hook
(`internal/cpu/schedule.go`): with no scheduler installed, one nil test
per instruction; with one, a decrement and a compare, and a call into
`corevms.System.Schedule` only when the current process's quantum runs
out. The check was that one process runs no slower either way.

`BenchmarkSieve` and `BenchmarkSieveScheduled` (`internal/console`; the
second installs the scheduler at the default quantum, 20,000), 6 runs
each, Apple M5 Max, Go 1.26.0, quantum clock:

| | Before the hook (`f091056`) | Scheduler off | Scheduler on |
|---|---|---|---|
| ms/op | 4.63–4.72 | 4.58–4.70 | 4.64–4.68 |

- Scheduler off: no difference beyond run-to-run noise.
- Scheduler on: within noise of the old build, and at most about 1% over
  scheduler off. The open question in docs/planning/PHASE-44 - scheduler.md (fold the count
  into `tickQuantum`'s) isn't worth pursuing at this cost.
- Later in Phase 44 (subtask 8), the run loops call
  `Engine.SwitchIfDue` before each instruction. Called out of line it
  cost about 1.7% (`BenchmarkSieve`, A/B against the previous commit);
  with a one-compare fast path the compiler inlines into the loops (the
  slow half `//go:noinline`, and with no scheduler a huge budget so the
  one compare fails at once), the A/B shows no difference beyond noise
  (4.81–4.87 vs 4.80–4.82 ms/op, alternating runs). This machine's
  numbers drifted up about 4% over the day, so compare only runs made
  together.

## Check: context switches (Phase 48, 2026-10-08)

Phase 48's plan asked what a context switch costs, now that several
processes run. `BenchmarkContextSwitch` (`internal/console`) runs two
processes counting in their own P0s at the same priority, one
instruction per op, at a quantum of 10 instructions (a switch every 10)
and at the default, 20,000 (almost none). Apple M5 Max, Go 1.26.0,
quantum clock, 5 runs of 2,000,000 instructions each:

| Quantum | ns/instruction |
|---|---|
| 10 | 61.8–62.2 |
| 20,000 | 25.5–26.9 |

- A switch costs about 36 ns × 10 ≈ **360 ns**: the scheduler's choice
  (`System.Schedule`, `internal/sched`), saving and loading the PCB (the
  Go side of SVPCTX and LDPCTX), emptying the P0 and P1 translation
  buffer entries, and the next instructions' TB refills.
- At the default quantum that is 360 / 20,000 ≈ 0.02 ns per
  instruction, below the noise of the 25 ns an instruction costs. A
  quantum of 10 makes a CPU-bound pair about 2.4 times as slow.
- A profile at quantum 10 puts about half of the time in
  `System.Schedule`. The largest single part is `budget`'s scan of every
  process's timers (`nextTimer`), done at each quantum's end to bound
  the next one; the PCB copies are smaller. Keeping the next timer's time
  up to date as timers are set and cancelled would remove the scan.
  Not worth it at any quantum a user would choose; noted for a workload
  with many processes and timers.

---

## Study: PLIGRTL's OPEN, CLOSE, and number editing (Phase 131, 2026-12-01)

Phase 131's survey found the PL/I corpus spending 58% of its instructions
in PLIGRTL, 35% of that in opening and closing files (most of it
SYSPRINT's implicit opening) and 37% in PUT. Measured per instruction with
Phase 84's hook (`testdata/opt84/measure/measure.patch`, with
`testdata/opt131/measure`), the OPEN and CLOSE time was loops over all 53
ENVIRONMENT options for every file, whether any was given or not; PUT's
routines run straight through once per statement and item, with one
byte loop, editing a number's digits. The changes:

- `PLIG$$ENV_MERGE` returns at once when no option is given;
- `PLIG$$ENV_PREPARE` finds the given options with FFS;
- `PLIG$$ENV_CLOSE` walks the four CLOSE options only;
- `FIXED_TEXT` skips leading zeros with SKPC and copies digits with MOVC3;
- the condition handler's MAP search lost a test per entry.

The corpus's 127 programs went from 6,136,472 instructions to 5,890,613
(−4.0%), about 28% of their RTL time. What is left of PUT is per call:
IO_BEGIN, IO_PUT per item, IO_END, and the line routines, each tens of
instructions, which a different interface (one call per statement) would
be needed to cut. `planning/PHASE-131 - PLI optimizer.md` has the
measurements.

## Study: compiled PL/I's memory references (Phase 205, 2026-12-25)

Phase 205 measured compiled PL/I programs by their own data references
(one for each read or write, of any size) as well as by instructions,
with a measuring build that leaves out what isn't the program's: page
table reads, the second half of a value that crosses a page, and the
instruction stream's own reads (`testdata/opt205/measure`, a patch over
Phase 84's per-instruction hook). The workloads were 17 kernels, the
PL/I corpus, and a session of PCALC, each compared with what Phase 131's
`/OPTIMIZE` made of it.

Where the references were, in PCALC: 2 million calls of procedures of a
few statements each, at a dozen references and more a call; structures
copied by `MOVC3`, a byte a reference; parameters read through the
argument list at every use; floating values that never left the frame.
What took them away, in order of gain: whole variables copied by
quadwords (-17 points of PCALC's references), calls expanded in line
(-14), lowering's tests made blocks with the cheap forms of the first
step (-13), floating values, addresses, and live ranges in registers (-8
together), and the string functions' tables (-2).

A second round the next day took what was left of the kernels' and the
corpus's: a variable passed by reference to a procedure that only uses
the address while it runs, kept in a register between the calls
(`sorting` -62% references); a variable that is printed, in the frame
only for the statement that prints it (the kernels -3 points); words in
registers; subscripts stepped with their loops (`matmul` -15%
instructions); and in PLIGRTL, the 96-byte state block every GET and PUT
statement cleared with a `MOVC5`, a byte a reference and R2 to R5 saved
for it, cleared by twelve `CLRQ`s (the corpus -5 points). One thing was
measured and left: the blocks cleared at a file's opening, where a loop
of quadwords would make fewer references and take longer by any clock.
The count is the measure, not the goal.

The result: the kernels -15.3% instructions and -19.4% references, the
corpus -3.0% and -9.9% (it spends most of its time in PLIGRTL's stream
output, which the earlier study below describes), PCALC -18.1% and
-54.8%. `planning/PHASE-205 - PLI performance.md` has each step's
figures and what is left.

## Study: compiled FORTRAN's memory references (Phase 206, 2026-12-26)

Phase 206 did for FORTRAN what Phase 205 did for PL/I, with the same
measure (a reference for each read or write of the program's own data)
and the same measuring build (`testdata/opt206/measure`). The workloads
were fifteen kernels (Phase 84's five and ten new ones,
`testdata/opt206/kernels`), the two FORTRAN corpora, and FCALC run on its
nine scripts, each compared with what the compiler made of it before the
phase.

Where the references were, in FCALC: 57% in `MOVC3`, copying values of
derived types of 32 and 96 bytes a byte at a time, most of them a
function's value copied from a temporary to the variable it was assigned
to; 20% in `CALLS` and `RET`, 3.4 million calls at twelve references and
two more for each register saved. What took them away, as points of
FCALC's references at the start:

| Step | Points |
|---|---:|
| A function's value built where it is assigned, records moved by quadwords, entry masks without R2 to R5 | 59.8 |
| Variables that need no home in memory, each of a variable's lives in its own register, a register weighed against its save | 0.5 |
| A function's value read from R0, temporaries split by use | 0.3 |
| `FTN$VERIFY`'s table of 256 bytes cleared by 32 `CLRQ`s, not a `MOVC5` | 1.1 |
| Calls of a file's small procedures expanded in line | 5.5 |
| A record built in place through an expansion | 2.6 |

The second and third steps did little for FCALC and more for the kernels
(`arrayops` -34.7% references after them). Expansion did the most for the
kernels (`leaves` -73.5%, `intmix` -57.5%), and `dtypes`, FCALC's shape
in small, went from -59.9% after the first step to -86.1% at the end.

A last step, the ranges of integers (MOD by a power of two made a mask,
tests settled), takes instructions and no references: `intmix` went from
-1.6% instructions to -27.3%, and FCALC lost 30,000 of its 64 million.

After it, an array element that a loop keeps using, its subscript fixed
there, is held in a register through the loop as a variable is
(`opt/elements.go`): `whet`, whose `E1(1)` to `E1(4)` are such elements,
went from -18.2% references to -77.5%. A sixteenth kernel written for the
step, `elemloop`, makes 47.8% fewer references than before it and
executes 2.9% more instructions, the loads and stores of inner loops
that run only a few times.

The result: the kernels -9.2% instructions and -42.3% references; the
corpora -0.1% and -0.9% (they spend their time in FTNRTL's formatted
I/O); FCALC -12.0% and -69.8%, its image 13.6% larger for the expanded
calls. What is left of FCALC's references is mostly calls from one module
to another, each module a file of its own, which a compiler that sees one
file can't expand. `planning/PHASE-206 - FORTRAN performance.md` has each
step's figures and what is left.

One number worth keeping from the limit on expansion: FCALC's references
fell as the largest callee expanded went from 12 statements and blocks to
48 (121.2 million to 108.0) and not at all from 48 to 64, while its image
grew at every step.

## Study: response time with eight users (Phase 151, 2026-12-07)

A multiuser govax should feel like VMS to the person at a terminal while
other users compute: Phase 151 set a target of a 100 ms median and a
250 ms worst case for a short command, with eight users logged in and
four of them running CPU-bound images (`planning/PHASE-151 - multiuser
close-out.md`, Decision D.4).

**Method.** `internal/sshline/load_test.go`'s `TestLoad`, which runs only
when asked, because its numbers belong to the host:

```text
GOVAX_LOAD=1    go test -count=1 ./internal/sshline -run 'TestLoad$' -v
GOVAX_LOAD=idle go test -count=1 ./internal/sshline -run 'TestLoad$' -v
```

The test boots a multiuser system, with the host's clock driving the
interval timer (`vax.hardware.clock` true, as at an interactive
govax), and starts the SSH listener on the loopback. Eight users log in
over SSH, each a real client of Go's `x/crypto/ssh` with an 80 by 24
VT100 terminal:

- Four users assemble and link LSPIN, then run it. The image is a
  single SOBGTR loop of a billion instructions, longer than the
  measurement.
- Four users assemble and link HELLO, then type `SHOW TIME`,
  `DIRECTORY`, and `RUN HELLO` in turn, 30 commands each. Before each
  command they pause for a random 200 to 1200 ms (the seed is fixed).

Each command is timed on the host's clock, from the moment the client
sends its Return to the moment the client has received the next
prompt. That is the delay a person sees, network stack included. The
test fails only past five times either target, so that a busy host
doesn't fail it. With `GOVAX_LOAD=idle`, the four computing users build
their image but don't run it: the baseline.

**Environment.** Commit 1a6aaf13 plus the test; Apple M5 Max, 18 cores,
macOS; Go 1.26.0, darwin/arm64.

**Results** (120 commands a run, about 23 s; times to 0.1 ms):

| Run | Computing | SHOW TIME median / worst | DIRECTORY median / worst | RUN HELLO median / worst | All: median, 95th, worst | VAX instr/s meanwhile |
|---|---|---|---|---|---|---|
| idle | 0 | 0.6 / 6.4 ms | 0.6 / 0.9 ms | 2.0 / 2.9 ms | 0.7, 2.7, 6.4 ms | 0 |
| 1 | 4 | 0.5 / 1.2 ms | 0.7 / 1.0 ms | 1.1 / 1.2 ms | 0.7, 1.2, 1.2 ms | 29.5 M |
| 2 | 4 | 0.5 / 0.8 ms | 0.5 / 0.8 ms | 1.1 / 1.4 ms | 0.5, 1.2, 1.4 ms | 29.4 M |
| 3 | 4 | 0.5 / 0.7 ms | 0.7 / 0.7 ms | 1.1 / 1.4 ms | 0.7, 1.2, 1.4 ms | 29.0 M |

**Observations.**

- **O1.** The targets are met by two orders of magnitude. Under load the
  median is 0.5 to 0.7 ms, against 100 ms, and the worst is 1.4 ms,
  against 250 ms.
- **O2.** Four computing users don't slow a typing user's command. The
  key that ends a terminal read gives the reader's process a priority
  boost, as VMS's terminal driver does. The boosted process preempts the
  computing images at their base priority at once, so the command runs
  before the next quantum's end (the Internals book's chapter 10, which
  Phase 146's scheduler follows). Meanwhile the machine kept running
  about 29 million instructions a second for the four images.
- **O3.** RUN HELLO, which needs image activation and the CPU, costs
  about 0.5 ms more than DCL's own commands. That is the activation's
  file work and the image's few hundred instructions.
- **O4.** The idle baseline is no faster, and RUN HELLO and the worst
  case are slower there: 2.0 ms against 1.1 ms, and a single 6.4 ms
  SHOW TIME. An idle system waits in the host for its wake-up channel
  (`System.IdleWait`), which a key raises at once, so govax doesn't
  poll. The difference is most likely the host waking an idle core and
  the Go scheduler's goroutine. This is unconfirmed; it wasn't profiled.

**Recommendations.** None needed for response time. If the idle case's
extra millisecond ever matters, profile the idle wake-up first (O4).
`TestFairness` and `TestMilestone` (multitest) continue to bound the
scheduler's part on the instruction-count clock, in the normal suite.

## Study: the executable's size (Phase 160, 2026-12-09)

The govax executable had grown to 48.7 MB on macOS (arm64), and about
as much elsewhere (`planning/PHASE-160 - a smaller image.md`).

**Method.** `size -m` on the binary for its Mach-O sections, `go tool
nm -size -sort size` summed by package, and a search of the binary for
each embedded file's bytes. For time, the median of 20 runs of each
command, the two builds alternating.

**Where the bytes went** (before):

| Part | MB | What it is |
|---|---:|---|
| Machine code | 14.2 | govax's own packages 10.1 (the FORTRAN compiler 2.4, PL/I 1.7) |
| pclntab | 10.6 | Go's tables for tracebacks, the garbage collector, profiles |
| DWARF | 10.3 | debugging information |
| Symbol table | 3.6 | |
| String data | 6.0 | 5.2 of it the embedded files, stored uncompressed |
| Type and function metadata, data | 3.9 | |

**What was done**, each step's binary stripped from then on:

| Step | MB |
|---|---:|
| Before | 48.7 |
| Stripped: `-s -w -trimpath` | 35.8 |
| `gopackages` without its HTTP client (`net/http`, `crypto/tls`, `resty`) | 33.5 |
| Embedded files compressed (5.16 MB of files in 1.73) | 30.1 |

**The cost.** Each embedded file is decompressed when it is opened. A
one-shot command pays 1 to 3 ms: `govax --version` 9.6 against 10.4 ms,
`govax macro` of a small file with no system volume 22.1 against 24.8
ms, a console session's `SHOW TIME` with no system volume 23.9 against
25.2 ms. Most of it is the RTL and DCLSHR images, which their packages
read as govax starts.

**What's left** (not done): `init` functions that build large map
literals (`vmserrors`, `corevms`, `mthrtl`, `rms`, `cpu`, about 0.4 MB of
code) could be static tables, and `golang.org/x/text/message` could be
replaced by a small number formatter (about 0.25 MB). pclntab can't be
reduced, and UPX-style packers are unreliable on arm64 macOS.

## Check: the system volume's refresh at every start (2026-12-19)

**The question.** Every govax start that mounts the system volume for
writing brings it up to date with this govax's files
(`dclcmd.refreshSystemVolume`, `sysvol.Refresh`;
`planning/PHASE-87 - system volume.md`, Decision 3). The list of
supplied files grows with almost every phase. Does the refresh slow down
govax used as a one-shot command (`govax 'SHOW TIME'`, `govax run`,
`govax macro`, `govax pli`, `govax link`)? Every one of those goes through
`main.run` and mounts the volume.

**Environment.** Commit `8d2bffa38`, Apple M5 Max, Go 1.26.12. A scratch
`HOME` with the default profile. A dev build (`go build`) and a release
build (`cmd/govax/build.sh`: stripped, compressed embedded files). The
volume was made once by the first run; every later run found nothing to
update.

**What the refresh does.** It does the whole job on every start, even
when nothing has changed since the last one. For each of the volume's
350 files (about 14,000 blocks, 7 MiB), it:

1. opens the file on the volume by a full wildcard lookup, which walks the
   directory tree from the MFD for each file;
2. reads every record, one `pread` per block;
3. puts the records in canonical form and hashes them (SHA-256);
4. reads govax's own copy, which a release build inflates from its
   archive, and hashes that too;
5. compares the two digests with the manifest's.

A refresh that finds nothing to do writes nothing: the container's bytes
and mtime are unchanged after the run.

**Timings.** Means of 20 runs of `govax 'SHOW TIME'`. The rows after the
first come from a throwaway build whose environment switches skipped
parts of the startup (the method's temporary instrumentation; not
committed):

| | ms |
|---|---:|
| Today (dev build) | 73.4 |
| Refresh skipped | 31.6 |
| Refresh skipped, and no `VolumeStats` at the mount (O3) | 24.8 |
| `--system-file none` | 20.6 |

`/usr/bin/time` gave the same picture for the release build: 80 ms
against 60 ms for the dev build. The difference is the inflating in step 4.

**Observations.** From the pprof profiles of 40 runs of each build,
merged:

- **O1. With nothing to update, the refresh takes about 42 ms of each
  one-shot command's 73**, more than everything else govax does to start
  and run `SHOW TIME` put together. Its parts, per run (release build):
  - reading the volume's copies, ~30 ms: the per-file lookup walking the
    directories (`filespec.Glob` → `walkDirs` → `OpenDirectory`), ~18 ms;
    the records read one block per `pread` (`heldImage.ReadBlock`), ~11 ms;
  - govax's own copies (`File.Contents`), ~13 ms: inflating the archives,
    ~7 ms (release builds only); building FORSYSDEF.TLB and PLIGSYSDEF.TLB
    from code, ~5 ms;
  - hashing, ~1 ms.
- **O2. The cost grows with the volume**, at about 0.1 ms per file plus
  about 4 ms per MiB. Each phase that ships a library image, its sources,
  and its build procedure adds to it. At the present rate of growth, a
  one-shot command's startup roughly doubles for every 350 files added.
- **O3. Every volume mounted pays a scan of its index file.**
  `driveMounted` (`dclcmd/mount.go`) calls `MountTable.VolumeStats` only
  to set the drive's `MaxBlock`. `ods2`'s `volume.Stats` counts the
  files by reading and decoding every file header slot up to the
  volume's maximum (38,900 on the RD54 system volume; `countFiles`). That
  is ~7 ms per mount on every start, and more with `--mount` or the
  default volume, all to read a number the storage control block already
  holds.
- **O4. Creating a file on a volume extends it one block at a time.**
  `rms.createVolumeRecordsAllocated` never sets the file's
  `ExtendQuantity`. So every block `putRecords` writes past the end calls
  `volume.Extend` for one block, which writes a bitmap block
  (`Bitmap.Flush`) and the file header. Making the system volume
  (`Populate`) takes ~0.5 s, 73% of it in those bitmap writes and 84% in
  `pwrite` overall. This is the first start of a profile and
  `--system-initialize`, and every test system: about 70 test sites
  (`consoletest.NewSystem`, multitest's `SystemVolume`) make a fresh
  volume each. The same path writes MACRO, FORTRAN, and PL/I objects,
  LINK's images, LIBRARY's libraries, COPY's output, and more
  (`CreateRecordFile` has ~30 callers).
- **O5. A refresh that finds nothing to do still costs as much as one
  that updates.** Its only results are a deleted supplied file or
  directory restored, a damaged or deleted manifest rebuilt, and the
  manifest's records corrected. Each of those needs a change to the
  volume since the last refresh. When govax's files haven't changed since
  the last full refresh either, a supplied file the user edited is Kept
  with no new SYSKEPT, since the manifest already records the copy the
  user was told of.

**Recommendations**, ranked by gain against risk:

- **R1. Skip the refresh when neither side can have changed.**
  *Expected: 73 → ~32 ms per one-shot command (measured with the
  refresh skipped), and no further growth with the file count.* Keep a
  small stamp on the host, beside the container (for example
  `govax-system.dsk.refreshed`). It says that the volume, as it stood,
  was fully refreshed by this govax. Steady state then costs a stat of
  the executable, a stat of the container, and a read of the stamp.
  - *govax's side*: the executable's identity: `os.Executable`'s path,
    size, and mtime, with `BuildVersion`. A rebuild or an upgrade
    changes it, so a developer's every `go build` still refreshes, as
    today. `go run` links a new temporary binary each time, so it always
    refreshes. A digest computed at build time would be more exact, but
    it goes stale when a developer edits `internal/bootdata` without
    `go generate`.
  - *the volume's side*: delete the stamp when the volume is mounted for
    writing. Write it again at a clean dismount (after `DismountAll`
    flushes) only if a full refresh ran in this session and nothing wrote
    to the volume after it. That needs a write count or dirty flag on the
    mount; find one in `rms` or add it. Record the container's inode,
    size, and mtime in the stamp, and check them at the next start, so
    that a write from outside this rule also forces a full refresh (a
    container replaced, `--mount-write` of it from another profile, a
    host tool). A session that wrote the volume (an edit, a DELETE)
    leaves no stamp, and a crash leaves none. So the next start refreshes
    fully, and a deleted supplied file is restored exactly as it is now
    (O5).
  - *Risk*: low. A wrong "current" verdict only puts the updates off
    until the next new binary, or until R2's option is used. The stamp is
    a new host file in the root: list it in SECURITY.md's host files.
- **R2. A command-line option that forces the full refresh**, which the
  author proposed as `--upgrade`. With R1, it is the escape hatch: it
  ignores the stamp, refreshes fully, and writes the stamp afresh. It is
  for someone who doubts the stamp, or who changed the container by means
  the stamp can't see. Without R1 it has no use, since every start
  already refreshes fully. Consider naming it `--system-refresh`, beside
  `--system-file`, `--system-device`, and `--system-initialize` (the
  heavy version, which makes the volume again): `--upgrade` reads as
  upgrading govax itself. *Cost*: small; the option and a `Force` field
  on `dclcmd.SystemVolume`.
- **R3. A `vax.autoupdate` setting: not recommended as a plain on/off
  switch.** Off, it would save the 42 ms with no other change. But the
  volume's copies are what govax runs from: CONSOLE.DCL and DEBUG.DCL
  (read from the volume before govax's own, `sysvol.Resolved`),
  STARTUP.COM, the images DCL runs for its verbs (TYPE.EXE, VMOUNT.EXE,
  DISMOUNT.EXE), and the run-time library images in SYS$SHARE. A newer
  govax with the switch off would run an older grammar that lacks the new
  verbs, or names images that aren't there. Worse, images its own LINK
  makes would fail to activate against older libraries in SYS$SHARE that
  lack the new entries. With R1 in place, the switch could save only the
  one refresh after each new binary, at that risk. If a knob is wanted
  later, for example to pin a curated volume shared by several users, it
  should be a policy, `vax.autoupdate` = `auto` (R1, the default) or
  `manual`. `manual` would refresh only with R2's option, and at each start
  where the stamp's identity isn't this govax's, give a warning that the
  system volume's files are from another govax. That is a cheap check,
  given R1. A new key also needs its `configKeys` entry and HELP
  CONFIGURATION KEYS text.
- **R4. Take the drive's size without counting files** (O3). *Measured:
  ~7 ms per mounted volume per start.* Read the total from the storage
  control block or the home block, through a cheap accessor in `rms` (and
  in `ods2` if it has none). Use `volume.Stats` only where its file count
  is shown (SHOW DEVICE/FULL). *Risk*: very low.
- **R5. Extend a new file to its known size at once** (O4). The records
  are all in hand when `createVolumeRecordsAllocated` is called. Set
  `f.ExtendQuantity` to the blocks they need, or extend once before
  `putRecords`, as `dclfile.go` does for DCL's files
  (`sequentialExtendSize`). *Estimate*: making the system volume
  ~0.5 → ~0.1 s; a few seconds off the test suite; faster objects,
  images, and copies, and more contiguous files. *Risk*: low. Keep the
  disk-quota and device-full behavior (`DeviceFullError`, err113's FULL)
  for a file that can't have its whole size: fall back to block-at-a-time
  extension when the large extension fails.
- **R6. Make the full refresh itself cheaper.** It still runs once per
  new binary, which for a developer is every build, so this matters after
  R1. *Estimate*: ~42 → ~10–15 ms.
  - Look each directory up once. Have the `systemFiles` adapter (or
    `sysvol`, through a new `Volume` method) list a directory's files a
    single time, and open each file by its FID, not by a wildcard walk
    from the MFD (~18 ms).
  - Read a contiguous extent with one `ReadAt`, not a `pread` per block.
    This needs a multi-block read in `ods2`'s container interface, used by
    `readExtents`. It cuts ~14,000 syscalls to a few hundred, and helps
    every file govax reads from a volume (RUN's image activation, TYPE,
    LINK's input). It is an `ods2` change: tag, push, and `go get` (see
    CLAUDE.md).
  - FORSYSDEF.TLB and PLIGSYSDEF.TLB could be built by `go generate` and
    committed, with a `TestCommittedImage`-style check, not built at each
    refresh (~5 ms). Low priority once R1 is in. *(Resolved in Phase 195:
    `internal/sysdeflib`.)*

**Order.** R4 and R5 are small, self-contained fixes with no change to
what the user sees. R1 and R2 go together, as a subtask with tests: a
second start skips; an edit, a delete, a new binary, or a touched
container each forces the full refresh; R2's option forces it; a crash
leaves no stamp. Then a USERS-GUIDE.md note on the option, and
VAX-VMS-INTERNALS.md if it describes the refresh. R6 is for whenever
the full refresh's once-per-build cost starts to matter. R3 is not
recommended.

**Aside.** Two DCL gaps turned up while sizing the volume. DIRECTORY
refuses `/GRAND_TOTAL` (IVQUAL), which VMS's DIRECTORY has, and
`DIRECTORY/SIZE/TOTAL` reports "0 blocks" in its totals. *(Both fixed
2026-12-19; see the implementation log.)*

**Decisions** (the author, 2026-12-19). Do R4, R5, R1, and R2, and fix
the two DIRECTORY gaps. R3 is rejected. R6 waits.

**Implementation log.**

- **R4** (2026-12-19). `rms.MountTable.VolumeSpace` is VolumeStats
  without the file count. It reads the storage control block, and counts
  free blocks from the in-memory bitmap on a writable volume or from
  BITMAP.SYS on a read-only one. The drive's size at a mount
  (`driveMounted`, `mountedDiskOptions`), `$GETDVI`'s volume items, and
  SHOW DEVICE's brief listing use it. SHOW DEVICE/FULL, which shows the
  file count, keeps VolumeStats. `TestMountTable_volumeSpace` holds the
  two to the same numbers. `govax 'SHOW TIME'`: 70.4 and 68.2 → 60.6 and
  59.6 ms (dev build, means of 20 runs, alternating).
- **R5** (2026-12-19). `createVolumeRecordsAllocated` extends a new file
  once, by an estimate of its records' blocks (`recordBlocks`, each
  record's bytes plus four) or the allocation asked for if that is more.
  It truncates what the records didn't use, so each file keeps the
  allocation it had before. The one extension is made only where it
  takes the blocks a block-at-a-time extension would: the first free run
  holds it all (`inPlaceExtension`). Otherwise the file is extended a
  block at a time as before, so a file written into a fragmented volume
  keeps its place. ANALYZE's damage sample builds MANY.DAT in holes and
  is held to VMS's analysis of it; the first version, without the rule,
  failed anldisk's `TestListing` and `TestProbeRepairOracle`. An extension
  the volume or a disk quota can't give is left out, so a volume that
  fills is err113's FULL as before. `rms.MountTable.BlocksWritten` counts
  a container's block writes, and `TestCreateRecordFileExtendsOnce` holds
  a new file to about one block written per block of the file (393 for a
  97-block file before, three per block). `govax --system-initialize
  'SHOW TIME'`: 0.63 and 0.55 → 0.13 and 0.12 s.
- **DIRECTORY** (2026-12-19). `/GRAND_TOTAL` lists only the grand
  total line, after one directory as after several (the DCL Dictionary).
  The author's simh session confirmed the form: "Grand total of 1
  directory, 4 files, 6 blocks." for one directory, and 2 directories
  for `SYS$MANAGER`, whose `SYS$SYSROOT` is a search list of two. It
  also confirmed `/GRAND/FULL` ("6/12 blocks"), `/GRAND/NOTRAILING`
  (nothing), and `/GRAND/TOTAL` and `/GRAND/HEADING` (the grand total
  alone), all as govax had them. `/TOTAL` with `/SIZE` or `/FULL` sums the files' blocks, as
  VMS 7.1 did (idx88c's log). `TestSession_directoryTotals`.
- **R1 and R2** (2026-12-19). The refresh stamp, `FILE.refreshed` beside
  the container (`dclcmd/sysstamp.go`), as R1 describes. Its identity is
  `executableIdentity` (version, build time, path, size, modification
  time). It is deleted at a writable mount and written by
  `SystemStamp.Finish` after `DismountAll` if the container's block
  writes and modification time are as they were after the refresh. The
  first version found the stamp never made: the system volume's
  attachment leaves the mount table at `DismountAll`, taking its count
  with it. `BlocksWritten` now keeps a departed container's writes
  under its drive. `--system-refresh` is R2. A page file written under
  memory pressure counts as a write, so a session that paged leaves no
  stamp, and the next start refreshes once more (40 ms); not worth
  telling apart. `TestSystemVolumeStamp` walks the rules through twelve
  starts (made, current, another govax, a delete and its restoration,
  `--system-refresh`, a touched container, a damaged stamp, no identity).
  cmd/govax's `TestRun_systemVolume` checks the stamp through `run`.
  `govax 'SHOW TIME'` on a volume the same build refreshed (dev build,
  means of 20 runs): 77.1 and 70.7 ms before all three changes, 24.1
  and 24.6 ms after; with `--system-refresh` 60.6 ms; with no system
  volume 19.8 ms. A one-shot command now pays ~4 ms for the system
  volume, and that no longer grows with the files govax supplies.

## Deferred design issues

**Clock, console output, and context switching (from Study 1, 2026-10-06).**
*Console output and the clock: done (Study 1, R1). The microkernel writes
the console through `XFC$CONSOLE_PUT` and leaves the interval clock
stopped, and the engine keeps time itself (`internal/cpu/clock.go`).
Context switching is still deferred.* *(2026-10-07: Phase 44 gates it
with a per-process instruction count, as suggested below; see "Check: the
scheduler hook". 2026-10-08: what a switch costs is "Check: context
switches".)*

The interval clock interrupt is a holdover from eVAX's goal of emulating VAX
hardware. govax's focus is now running VMS programs, and the clock
mainly serves the microkernel's console output. (Its handler,
`kernel.asm`'s `exe$interval`, itself only counts ticks and advances
TODR.) That service could be provided by an XFC or another exit
into the emulator instead, which would let the per-instruction clock tick go
entirely (Study 1, R1.3). Something will eventually have to gate context
switching once govax supports multiple processes. That can be a scheduler
quantum checked cheaply (a counter or an atomic flag), not an interrupt
path run every few instructions. The multi-process design is deferred.
