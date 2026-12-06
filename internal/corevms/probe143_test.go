package corevms

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/vmsdef"
)

// The Phase 143 probe's oracle (docs/planning/PHASE-143 - terminal line
// editing.md, subtask 8, Decision 16): the keys the probe typed at the
// author's VAX (testdata/tt143), replayed on a driven virtual line, and
// what govax echoes compared with what VMS sent.
//
// The log, testdata/tt143/vax/tt143.raw, is every byte VMS sent, with a
// marker line before each case and each run of keys typed (README.md).
// What is compared is the echo, not the commands' output: for a DCL case
// the line read at the "$ " prompt; for TTQIO's cases each $QIO read,
// its IOSB and buffer (TTQIO's "#R" lines), the keys left over before it
// ("#X"), the type-ahead count ("#T"), and a write made during it.
//
// Both sides are first brought to one convention (A.7): VMS's NUL fill
// characters are dropped, a run of carriage returns and line feeds with a
// line feed in it is one line end, and a carriage return that follows
// "CR ESC [K" is dropped (VMS's DCL prompt starts with one, govax's
// doesn't).

// probeLog is the log's path, from this package's directory.
const probeLog = "../../testdata/tt143/vax/tt143.raw"

// probeSend is one run of keys the probe typed, and what VMS sent after
// it, until the next marker.
type probeSend struct {
	keys string
	got  []byte
}

// loadProbe is the log's cases, by id: each the runs of keys typed in it.
// A case run twice (the program's cases, in both runs) is its last run.
func loadProbe(t *testing.T) map[string][]probeSend {
	t.Helper()

	raw, err := os.ReadFile(probeLog)
	if err != nil {
		t.Fatalf("the probe's log: %v", err)
	}

	cases := map[string][]probeSend{}

	var cur string

	for _, part := range bytes.Split(raw, []byte("\n#### "))[1:] {
		nl := bytes.IndexByte(part, '\n')
		if nl < 0 {
			nl = len(part)
		}

		marker, data := string(part[:nl]), part[min(nl+1, len(part)):]

		switch {
		case strings.HasPrefix(marker, "CASE "):
			// What came before the case's first keys, as a run of no keys.
			cur = strings.Fields(marker)[1]
			cases[cur] = []probeSend{{got: data}}
		case strings.HasPrefix(marker, "SEND "):
			keys, err := pythonString(strings.TrimPrefix(marker, "SEND "))
			if err != nil {
				t.Fatalf("SEND in %s: %v", cur, err)
			}

			cases[cur] = append(cases[cur], probeSend{keys: keys, got: data})
		}
	}

	return cases
}

// pythonString is the string a Python repr() of a str writes: in single
// or double quotes, with \\, \', \", \n, \r, \t, and \xHH escapes.
func pythonString(s string) (string, error) {
	if len(s) < 2 || s[0] != s[len(s)-1] || (s[0] != '\'' && s[0] != '"') {
		return "", fmt.Errorf("not a quoted string: %s", s)
	}

	s = s[1 : len(s)-1]

	var b strings.Builder

	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])

			continue
		}

		i++

		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'x':
			v, err := strconv.ParseUint(s[i+1:i+3], 16, 8)
			if err != nil {
				return "", err
			}

			b.WriteByte(byte(v))

			i += 2
		default:
			b.WriteByte(s[i])
		}
	}

	return b.String(), nil
}

// probeCanon brings echo to the comparison's convention (this file's
// opening comment).
func probeCanon(s []byte) string {
	s = bytes.ReplaceAll(s, []byte{0}, nil)
	s = bytes.ReplaceAll(s, []byte("\r\x1b[K\r"), []byte("\r\x1b[K"))

	var b strings.Builder

	for i := 0; i < len(s); {
		if s[i] != '\r' && s[i] != '\n' {
			b.WriteByte(s[i])
			i++

			continue
		}

		j := i
		for j < len(s) && (s[j] == '\r' || s[j] == '\n') {
			j++
		}

		if bytes.IndexByte(s[i:j], '\n') >= 0 {
			b.WriteByte('\n')
		} else {
			b.Write(s[i:j])
		}

		i = j
	}

	return b.String()
}

// probeKeys splits keys into what one key sends, as the probe typed
// them: an escape sequence whole.
func probeKeys(keys string) []string {
	var out []string

	for i := 0; i < len(keys); {
		if keys[i] == 0x1B && i+1 < len(keys) && (keys[i+1] == '[' || keys[i+1] == 'O') {
			j := i + 2
			for j < len(keys) && keys[j] >= 0x20 && keys[j] <= 0x3F {
				j++
			}

			j = min(j+1, len(keys))
			out = append(out, keys[i:j])
			i = j

			continue
		}

		out = append(out, keys[i:i+1])
		i++
	}

	return out
}

// dclRig replays the probe's DCL cases: a process on a driven terminal
// reading lines at the "$ " prompt as DCL does, with DCL's recall buffer.
type dclRig struct {
	env    *Environment
	line   *DrivenVirtualLine
	p      *Environment
	rec    *iodev.Device
	recall []string
}

func newDCLRig(t *testing.T) *dclRig {
	t.Helper()

	env, line, _, _ := drivenFixture(t)
	p, _ := drivenReader(t, env)

	rec, ok := env.Devices.Find("TTA0")
	if !ok {
		t.Fatal("no TTA0 record")
	}

	return &dclRig{env: env, line: line, p: p, rec: rec}
}

// read arms a read at the prompt, types keys one at a time, and returns
// the echo until that read ended. Keys typed after it wait in the
// type-ahead, and more reads take them, as DCL's next prompts would.
func (r *dclRig) read(t *testing.T, keys string) string {
	t.Helper()

	// arm makes the read, or makes it again: the line, once it is
	// finished.
	arm := func() (string, bool, bool) {
		text, ok, err := r.p.ReadCommandLineWith("$ ", 255, TerminalReadOptions{Recall: r.recall})
		if errors.Is(err, ErrWait) {
			r.p.enterWait(true)

			return "", false, false
		}

		if err != nil {
			t.Fatalf("the read: %v", err)
		}

		r.p.enterWait(false)

		return text, ok, true
	}

	// A line ended by Ctrl/Z after text leaves an end of file for the
	// next read (govax's), which DCL's prompt reads and passes over.
	if _, ok, done := arm(); done {
		if ok {
			t.Fatal("a read finished before a key was typed")
		}

		if _, _, done := arm(); done {
			t.Fatal("a read finished before a key was typed")
		}
	}

	r.line.TakeOutput()

	var echo []byte

	finished, typedAfter := false, false

	for _, k := range probeKeys(keys) {
		r.line.Feed(k)
		r.env.pollEvents()

		if finished {
			typedAfter = true

			continue
		}

		echo = append(echo, r.line.TakeOutput()...)

		if text, ok, done := arm(); done {
			r.remember(text, ok)
			finished = true
		}
	}

	// The keys typed ahead after the line: DCL's next reads take them.
	for n := 0; typedAfter && n < 4; n++ {
		text, ok, done := arm()
		if !done {
			break
		}

		r.remember(text, ok)
	}

	r.line.TakeOutput()

	return string(echo)
}

// remember is DCL keeping a command in its recall buffer: every line but
// an empty one and a RECALL command.
func (r *dclRig) remember(text string, ok bool) {
	if !ok || strings.TrimSpace(text) == "" || strings.HasPrefix(strings.ToUpper(text), "RECALL") {
		return
	}

	r.recall = append(r.recall, text)
}

// probeDCL are the DCL cases replayed, in the order they ran: each run of
// keys a line read at the "$ " prompt, and what its command changed (the
// terminal's characteristics, DCL's recall buffer) done after it. A case
// not here is DCL's (recall, RECALL, the re-prompt after an escape
// sequence, continuation prompts), a control key's that has its own
// test, or timing's (Ctrl/O, type-ahead during WAIT, a subprocess).
var probeDCL = []string{
	"A01", "A02", "A03", "A04", "A05", "A07", "A08", "A09", "A10",
	"A11", "A12", "A13", "A14", "A15", "A16", "A18", "A19", "A20",
	"A21", "A23", "B01", "B04", "C01", "C03", "C04", "C05",
}

// probeEffects are what a command typed in a DCL case does, by its text.
var probeEffects = map[string]func(r *dclRig){
	"SET TERMINAL/INSERT\r":         func(r *dclRig) { r.rec.DevDepend2 |= tt2Insert },
	"SET TERMINAL/OVERSTRIKE\r":     func(r *dclRig) { r.rec.DevDepend2 &^= tt2Insert },
	"SET TERMINAL/WIDTH=40\r":       func(r *dclRig) { r.rec.DevBufSize = 40 },
	"SET TERMINAL/WIDTH=80\r":       func(r *dclRig) { r.rec.DevBufSize = 80 },
	"SET TERMINAL/NOLINE_EDITING\r": func(r *dclRig) { r.rec.DevDepend2 &^= tt2Editing },
	"SET TERMINAL/LINE_EDITING\r":   func(r *dclRig) { r.rec.DevDepend2 |= tt2Editing },
	"RECALL/ERASE\r":                func(r *dclRig) { r.recall = nil },
}

// probeMatch reports whether VMS's echo of a line: what it sent after the keys, to the
// first line end, compared as far as govax's echo goes: VMS's then goes
// on with a line end (a terminator but Return writes none; VMS's next
// write starts on a new line, govax's after a line end).
func probeMatch(vms, govax string) bool {
	rest, ok := strings.CutPrefix(vms, govax)

	return ok && (strings.HasSuffix(govax, "\n") || rest == "" || rest[0] == '\n')
}

// TestProbe143_dcl replays the DCL cases (probeDCL).
func TestProbe143_dcl(t *testing.T) {
	cases := loadProbe(t)
	r := newDCLRig(t)

	for _, id := range probeDCL {
		sends, ok := cases[id]
		if !ok {
			t.Fatalf("no case %s in the log", id)
		}

		for _, s := range sends {
			if s.keys == "" {
				continue
			}

			echo := r.read(t, s.keys)

			if want := probeCanon(s.got); !probeMatch(want, probeCanon([]byte(echo))) {
				t.Errorf("%s %q:\n vms   %q\n govax %q", id, s.keys, want, probeCanon([]byte(echo)))
			}

			if effect := probeEffects[s.keys]; effect != nil {
				effect(r)
			}
		}
	}
}

// probeQIO are TTQIO's cases (testdata/tt143/ttqio.mar's CASES): the
// function code and modifiers, the terminator mask (TTQIO's short form:
// the control characters' bits), and what else the case does.
var probeQIO = []struct {
	id        string
	function  string
	modifiers []string
	timed     uint32 // p3, the time limit
	mask      uint32 // the terminator mask, 0 for the default set
	noPrompt  bool
	typedFor  bool // the keys are typed before the read (F_MARK, F_WAIT)
	typeAhead bool // the type-ahead count is read first (F_TAH)
	editOff   bool // line editing is off for the read (F_EDOFF)
	write     int  // a write during the read: 1, or 2 with BREAKTHRU
}{
	{id: "R01", function: "IO$_READPROMPT"},
	{id: "R02", function: "IO$_READPROMPT"},
	{id: "R03", function: "IO$_READPROMPT", modifiers: []string{"IO$M_NOECHO"}},
	{id: "R04", function: "IO$_READPROMPT", modifiers: []string{"IO$M_TRMNOECHO"}},
	{id: "R05", function: "IO$_READPROMPT", modifiers: []string{"IO$M_NOFILTR"}},
	{id: "R06", function: "IO$_READPROMPT", modifiers: []string{"IO$M_ESCAPE"}},
	{id: "R07", function: "IO$_READPROMPT", modifiers: []string{"IO$M_ESCAPE"}},
	{id: "R08", function: "IO$_READPROMPT", modifiers: []string{"IO$M_TIMED"}, timed: 5},
	{id: "R09", function: "IO$_TTYREADALL", mask: 1 << 13, noPrompt: true},
	{id: "R10", function: "IO$_READPROMPT", mask: 1<<13 | 1<<4},
	{id: "R11", function: "IO$_READPROMPT", mask: 1<<13 | 1<<4, editOff: true},
	{id: "R12", function: "IO$_READPROMPT", editOff: true},
	{id: "R13", function: "IO$_READPROMPT", modifiers: []string{"IO$M_PURGE"}, typedFor: true},
	{id: "R14", function: "IO$_READPROMPT", typedFor: true, typeAhead: true},
	{id: "R15", function: "IO$_READPROMPT", modifiers: []string{"IO$M_CVTLOW"}},
	{id: "R16", function: "IO$_READPROMPT"},
	{id: "R17", function: "IO$_READPROMPT"},
	{id: "R18", function: "IO$_READPROMPT", write: 1},
	{id: "R19", function: "IO$_READPROMPT", write: 2},
	{id: "R20", function: "IO$_READPROMPT", write: 1},
}

// probeLines are TTQIO's lines in the probe's last run ("#R", "#X",
// "#T"), each by its case's id, in order.
func probeLines(t *testing.T) map[string][]string {
	t.Helper()

	raw, err := os.ReadFile(probeLog)
	if err != nil {
		t.Fatal(err)
	}

	if i := bytes.LastIndex(raw, []byte("\n#### START ")); i >= 0 {
		raw = raw[i:]
	}

	lines := map[string][]string{}

	for _, l := range strings.Split(string(raw), "\n") {
		if i := strings.Index(l, "#"); i > 0 {
			l = l[i:]
		}

		if i := strings.IndexAny(l, "\r\x00"); i >= 0 {
			l = l[:i]
		}

		if len(l) > 7 && (strings.HasPrefix(l, "#R R") || strings.HasPrefix(l, "#X R") || strings.HasPrefix(l, "#T R")) {
			lines[l[3:6]] = append(lines[l[3:6]], l)
		}
	}

	return lines
}

// TestProbe143_qio replays TTQIO's reads (probeQIO): before each, the
// keys left over ("#X"); then the read, its IOSB and buffer ("#R"), and
// its echo; and a write made during it.
func TestProbe143_qio(t *testing.T) {
	cases := loadProbe(t)
	want := probeLines(t)

	env, line, a, ch := drivenFixture(t)

	now := uint64(1_000_000_000)
	env.Clock = func() uint64 { return now }

	rec, _ := env.Devices.Find("TTA0")
	iosb, wiosb, buf, xbuf := a.alloc(8), a.alloc(8), a.alloc(48), a.alloc(48)
	written := a.str("WRITTEN")

	qio := func(efn uint32, function uint32, iosb uint32, p ...uint32) {
		t.Helper()

		var args [6]uint32
		copy(args[:], p)

		putBytes(t, env, iosb, make([]byte, 8))
		wantR0(t, callQIO(t, env, qioArgs{efn: efn, channel: ch, function: function, iosb: iosb, p: args}), ssNormal)
	}

	hex := func(addr uint32, n int) string {
		var b strings.Builder

		for i := range n {
			fmt.Fprintf(&b, "%02X ", a.readByte(addr+uint32(i)))
		}

		return b.String()
	}

	feed := func(keys string) {
		for _, k := range probeKeys(keys) {
			line.Feed(k)
			env.pollEvents()
		}
	}

	for _, c := range probeQIO {
		sends := cases[c.id]

		// The keys left over, taken unechoed and unedited.
		var got []string

		for range 8 {
			qio(0, fnTTYReadAll|modTimed|modNoEcho, iosb, xbuf, 40, 0)

			st, n, info := readIOSB(a, iosb)
			_ = st

			size := int(info >> 16)
			if int(n)+size == 0 {
				break
			}

			got = append(got, fmt.Sprintf("#X %s N=%d T=%02X S=%d D=%s", c.id, n, info&0xFF, size, hex(xbuf, int(n)+size)))
		}

		var wantX, wantR, wantT []string

		for _, l := range want[c.id] {
			switch l[:2] {
			case "#X":
				wantX = append(wantX, l)
			case "#R":
				wantR = append(wantR, l)
			case "#T":
				wantT = append(wantT, l)
			}
		}

		if strings.Join(got, "|") != strings.Join(wantX, "|") {
			t.Errorf("%s, the keys left over:\n vms   %q\n govax %q", c.id, wantX, got)
		}

		if c.typedFor {
			feed(sends[1].keys)
			sends = sends[2:]
		}

		if c.typeAhead {
			qio(0, fnSenseMode|modTypeahead, iosb, buf, 8)

			got := fmt.Sprintf("#T %s N=%d C=%02X", c.id, a.readLong(buf)&0xFFFF, a.readByte(buf+2))
			if len(wantT) != 1 || got != wantT[0] {
				t.Errorf("%s, the type-ahead count:\n vms   %q\n govax %q", c.id, wantT, got)
			}
		}

		if c.editOff {
			rec.DevDepend2 &^= tt2Editing
		}

		function := vmsdef.Symbols[c.function]
		for _, m := range c.modifiers {
			function |= vmsdef.Symbols[m]
		}

		var mask, prompt, promptLen uint32
		if c.mask != 0 {
			mask = a.quad(int64(c.mask) << 32)
		}

		if !c.noPrompt {
			prompt, promptLen = a.str(c.id+"> "), uint32(len(c.id)+2)
		}

		qio(1, function, iosb, buf, 40, c.timed, mask, prompt, promptLen)
		line.TakeOutput()

		var vms []byte

		early := 0

		for i, s := range sends {
			vms = append(vms, s.got...)

			// R20's write comes before any key (in what came before the
			// case's keys); R18's and R19's after the first run of keys.
			if c.write != 0 && i == 0 && c.id == "R20" {
				early = probeWrite(t, env, qio, c.write, wiosb, written, a)
			}

			feed(s.keys)

			if c.write != 0 && i == 1 && c.id != "R20" {
				early = probeWrite(t, env, qio, c.write, wiosb, written, a)
			}
		}

		if c.timed != 0 {
			now += seconds(uint64(c.timed) + 1)
			env.pollEvents()
		}

		echo := line.TakeOutput()

		if c.editOff {
			rec.DevDepend2 |= tt2Editing
		}

		st, n, info := readIOSB(a, iosb)
		size := int(info >> 16)
		r := fmt.Sprintf("#R %s Q=00000001 ST=%04X N=%d T=%02X S=%d D=%s", c.id, st, n, info&0xFF, size, hex(buf, min(int(n)+size, 40)))

		if c.write != 0 {
			wst, _, _ := readIOSB(a, wiosb)
			r += fmt.Sprintf(" W=%04X E=%d", wst, early)
		}

		if len(wantR) != 1 || r != wantR[0] {
			t.Errorf("%s, the read:\n vms   %q\n govax %q", c.id, wantR, r)
		}

		// The echo, but where keys were typed before the read.
		if c.typedFor {
			continue
		}

		if i := bytes.Index(vms, []byte("#R ")); i >= 0 {
			vms = vms[:i]
		}

		// R20's write came after broadcast messages from OPCOM, each
		// followed by the prompt written again: its echo starts after the
		// last prompt. VMS ends the single-spaced WRITTEN with a carriage
		// return, the next line starting with a line feed; govax ends it
		// with a new line (A.7).
		if c.id == "R20" {
			p := []byte(c.id + "> ")
			if i := bytes.LastIndex(vms, p); i >= 0 {
				vms = vms[i+len(p):]
			}

			vms = bytes.Replace(vms, []byte("WRITTEN\r"), []byte("WRITTEN\r\n"), 1)
		}

		if w, g := strings.TrimRight(probeCanon(vms), "\n"), strings.TrimRight(probeCanon([]byte(echo)), "\n"); w != g {
			t.Errorf("%s, the echo:\n vms   %q\n govax %q", c.id, w, g)
		}
	}
}

// probeWrite makes TTQIO's write during a read, WRITTEN with single
// space carriage control (and BREAKTHRU for kind 2), and reports whether
// it completed at once (TTQIO's E: whether it was done 3 seconds later).
func probeWrite(t *testing.T, env *Environment, qio func(uint32, uint32, uint32, ...uint32), kind int, wiosb, text uint32, a *arena) int {
	t.Helper()

	function := fnWriteVBlk
	if kind == 2 {
		function |= vmsdef.Symbols["IO$M_BREAKTHRU"]
	}

	qio(2, function, wiosb, text, 7, 0, 0x20)
	env.pollEvents()

	if st, _, _ := readIOSB(a, wiosb); st != 0 {
		return 1
	}

	return 0
}

// TestProbe143_readAllCtrlY: during an IO$_TTYREADALL read Ctrl/Y is data,
// echoed as itself (the probe's first run, typed by hand during R09).
func TestProbe143_readAllCtrlY(t *testing.T) {
	env, line, a, ch := drivenFixture(t)
	iosb, buf := a.alloc(8), a.alloc(20)
	mask := a.quad(int64(1<<13) << 32)

	wantR0(t, callQIO(t, env, qioArgs{efn: 1, channel: ch, function: fnTTYReadAll, iosb: iosb,
		p: [6]uint32{buf, 20, 0, mask}}), ssNormal)

	line.Feed("\x19\x19\r")
	env.pollEvents()

	if st, n, _ := readIOSB(a, iosb); st != ssNormal || n != 2 || a.readString(buf, 2) != "\x19\x19" {
		t.Errorf("IOSB %d, %d, %q; want the two Ctrl/Y as data", st, n, a.readString(buf, 2))
	}

	if got := line.TakeOutput(); got != "\x19\x19\r\n" {
		t.Errorf("echoed %q, want the keys as they are", got)
	}
}
