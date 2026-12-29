package multitest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/uaf"
)

// The Phase 151 oracle (docs/planning/PHASE-151 - multiuser close-out.md,
// step 6f): the mu151 probe's script typed at a multiuser govax's console
// as the probe's driver typed it at VMS 7.1's, and what govax sends the
// terminal compared with what VMS sent, one SEND at a time, as the Phase
// 150 oracle does (opr150oracle_test.go's opening comment).
//
// The replay's system is set up as the VAX was (testdata/mu151/README.md,
// "Running it"): SYSTEM's home is a directory [SYSMGR], on a volume of
// its own; the probe's files are on a volume labeled MU151, mounted
// /SYSTEM, which MU151.COM is run from. On the VAX that volume was DUA1,
// which the V cases dismount and mount again by its label. govax mounts a
// container only by its host path, so the replay's MU151 is a RAM disk,
// MDA1, which MOUNT finds again by its label: the V cases' keys name
// MDA1, and its name in the output is masked to DUA1.
//
// The VAX's run stopped in four cases (the phase doc's "The probe's
// run"): P04, T04, T05, and T06. The replay types only the SENDs VMS's
// log has for each, as the driver did, and leaves the terminal as the
// stop left it: at width 40 after T04, wrapping the rest of the log's
// lines there.

// mu151Probe is the mu151 probe's directory, from this package's.
var mu151Probe = filepath.Join("..", "..", "testdata", "mu151")

// mu151Pre are mu151's masks before oracleMasks. From T04 to O09 the
// terminal was 40 columns wide, and both systems wrapped a longer line
// onto the next row (DIRECTORY/FULL laid its lines out for the width on
// VMS: V03#3): mu151Unwrap joins the rows, so that the rest of the masks
// see whole lines. The modes VMS set and govax doesn't (DEVIATIONS.md,
// Phase 151) go first, as they take no columns: the debugger's keypad
// (ESC = at its start, ESC > at its end) and line drawing set (ESC ) 0);
// and SET TERMINAL's keypad and 80 columns (ESC >, CSI ? 3 l), which
// govax sends too since Phase 178, masked on both. The blank row that
// follows the debugger's modes, before its first prompt, is compared:
// govax writes it too.
var mu151Pre = []oracleMask{
	{re: regexp.MustCompile(`\x1b\)0\x1b=`)},
	{re: regexp.MustCompile(`\x1b>|\x1b\[\?3l`)},
	{fn: mu151Unwrap},
}

// mu151Unwrap joins each row of 40 characters (a bell not counted) to
// the row after it, unless that row is empty or starts with DCL's prompt:
// a line of 40 characters that ended there.
func mu151Unwrap(piece string) string {
	rows := strings.Split(piece, "\n")

	var b strings.Builder

	for i, row := range rows {
		b.WriteString(row)

		if i == len(rows)-1 {
			break
		}

		next := rows[i+1]
		if len(strings.ReplaceAll(row, "\a", "")) == 40 && next != "" && !strings.HasPrefix(next, "$ ") {
			continue
		}

		b.WriteString("\n")
	}

	return b.String()
}

// mu151Masks are mu151's own masks, after oracleMasks.
var mu151Masks = []oracleMask{
	// DECdtss's events, which the VAX's OPCOM sent its console now and
	// then; govax has no DECdtss.
	{re: regexp.MustCompile(`(?s)\n\a%{11}  OPCOM  [^\n]*%{11}\nMessage from user SYSTEM on GOVAX\nEvent: [^\n]*DTSS,.*?streamUid[^\n]*\n\n`), with: ""},
	// The volume the V cases mount: the replay's MDA1, the VAX's DUA1,
	// each named with its node's name in SHOW DEVICE's column of 24 (the
	// VAX's SIMVAX, made GOVAX, a character shorter, by oracleMasks).
	{re: regexp.MustCompile(`MDA1`), with: "DUA1"},
	{re: regexp.MustCompile(`GOVAX\$DUA1: {12,13}`), with: "DUA1:                   "},
	{re: regexp.MustCompile(`GOVAX\$DUA1:`), with: "DUA1:"},
	{re: regexp.MustCompile(`(MU151 +)\d+ `), with: "MU151 nnnnnn "},
	// SYS$LOGIN: the VAX's SYS$SYSROOT:[SYSMGR], the replay's
	// DUA1:[SYSMGR].
	{re: regexp.MustCompile(`SYS\$SYSROOT:\[SYSMGR\]`), with: "DUA1:[SYSMGR]"},
	// Process ids, and priorities, which govax boosts as the Internals
	// book says, and the probe recorded (T10).
	{re: regexp.MustCompile(`(PID|OWNER)=[0-9A-F]{8}`), with: "$1=pppppppp"},
	{re: regexp.MustCompile(`PRI(B?)=\d+`), with: "PRI${1}=p"},
	// The debugger's banner.
	{re: regexp.MustCompile(`OpenVMS VAX DEBUG Version V7\.1-000`), with: "GOVAX DEBUG"},
	// T07's TYPE: how many lines go out before Ctrl/O stops them is the
	// timing's.
	{re: regexp.MustCompile(`(?s)^TYPE LONG151\.TXT\n.*$`), with: "TYPE LONG151.TXT\n..."},
	{re: regexp.MustCompile(`(?s)^.*?(\x1b7\x1b\[7m Output off)`), with: "...$1"},
}

// mu151Timing are the pieces that are VMS's or not as the replay's
// timing falls, and why; they aren't compared.
var mu151Timing = map[string]string{
	"T07#2": "the replay types TYPE's Ctrl/O when the machine is idle; DCL now waits while the terminal's queue drains, so the key may come during the output, as on VMS (Output off), or, as it mostly does, at the prompt after, where it does nothing",
}

// mu151Differences are the pieces govax sends otherwise than VMS 7.1
// did, by case and SEND, and why: the run's, and govax's
// (DEVIATIONS.md's Phase 151 entry).
var mu151Differences = map[string]string{
	// The run's.
	"S00#3": "the simh console's permanent characteristics are an LA36's, 132 columns; govax's console's are its driven VT100's (opr150's T04#1)",
	"O09#1": "as S00#3",
	"O09#2": "as S00#3: VMS's console, an LA36 once /PERMANENT made its current set the permanent one, got no escape sequences from SET TERMINAL; govax's, a VT100, gets 132 columns' (CSI ? 3 h)",
	"O09#3": "as S00#3: SET TERMINAL/PERMANENT/WIDTH=100 made the width 100 on both",
	"O09#4": "as O09#3, the current set now the permanent one on both",
	"Z99#3": "as S00#3",
	"P07#2": "the job had gone by the time SYNCHRONIZE looked (NOSUCHENT); govax keeps a job's end for the next SYNCHRONIZE (opr150's O08#4)",
	"P07#6": "as P07#2",
	"O05#4": "as P07#2",

	// govax's.
	"T04#3": "a value, then an undefined symbol and an unterminated string: VMS named the symbol (UNDSYM \\AFTER\\), govax the syntax (EXPSYN); VMS's order of the checks is unconfirmed",
	"V03#3": "VMS's DIRECTORY/FULL lays its lines out for a terminal narrower than 80 columns (Size and Owner on rows of their own, File attributes' items one to a row); govax's is 80 columns' (and the file ids are the volumes')",
	"O02#2": "DCL's limit of 255 characters on a token, TKNOVF on V7.1, is one later VMS versions raised; govax keeps the higher one, so the REPLY goes out",
}

// TestMu151Oracle replays the mu151 probe (this file's opening comment).
func TestMu151Oracle(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	log := filepath.Join(mu151Probe, "vax", "mu151.raw")
	want := oracleLog(t, log)

	stopped := map[string]bool{"P04": true, "T04": true, "T05": true, "T06": true}

	s, op := mu151Console(t)
	r := newOracleReplay(s, op)
	r.busyKeys = true

	var ids []string

	for _, c := range oracleScript(t, filepath.Join(mu151Probe, "mu151.script")) {
		// The V cases' volume is the replay's MDA1.
		if strings.HasPrefix(c.id, "V") {
			for i := range c.steps {
				c.steps[i].text = strings.ReplaceAll(c.steps[i].text, "DUA1:", "MDA1:")
			}
		}

		// T07's TYPE is govax's own code, which writes all its lines
		// before a key is looked at: the Ctrl/O keys come at the prompt
		// after it, where they do nothing (TestOutput_ctrlO holds Ctrl/O
		// during output). The WAITs for "$ " go: the driver's met the
		// prompt the VAX wrote before the Ctrl/O keys, and the replay's
		// would see nothing new.
		if c.id == "T07" {
			c.steps = slices.DeleteFunc(c.steps, func(s oracleStep) bool { return s.op == "WAIT" && s.text == "$ " })
		}

		ids = append(ids, c.id)

		if !stopped[c.id] {
			r.add(c)

			continue
		}

		r.addSome(c, len(want[c.id]))

		// P04 stopped at the verification VMS asked for again, which
		// timed out (%RMS-F-TMO); govax's read has no time limit, and
		// Ctrl/Z ends it.
		if c.id == "P04" {
			r.addKeys("\x1a")
		}
	}

	start := time.Now()

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	t.Logf("the replay took %s", time.Since(start))

	// MU151_LOG, set, names a file for govax's bytes, to look at.
	if out := os.Getenv("MU151_LOG"); out != "" {
		_ = os.WriteFile(out, []byte(op.RawOutput()), 0o600)
	}

	got := r.pieces()

	oracleCompareWith(t, oracleRules{
		pre: mu151Pre, masks: mu151Masks, differences: mu151Differences, timing: mu151Timing, stopped: stopped,
	}, ids, want, got)

	mu151CompareFill(t, ids, want, got)
}

// mu151Fill finds a prompt of DCL's or the debugger's with what is
// written before it: carriage returns and line feeds, then NULs.
var mu151Fill = regexp.MustCompile(`[\r\n]*\x00+(\$ |DBG> )`)

// mu151CompareFill compares the fill before each prompt, which the
// oracle's masks take out with every other NUL and carriage return
// (docs/planning/PHASE-211 - deviations round.md, subtask 9). For each
// piece, of the cases that the replay ran whole and compares, the
// prompts of DCL and of the debugger are taken in order, each with the
// NULs before it and the carriage control before those: VMS 7.1 wrote
// "\r\0$ " for DCL's prompt and three NULs before one written again for
// a recalled line (T05), and for the debugger's eight NULs, after CR LF
// for a session's first and a carriage return otherwise (D01 to D03).
// The debugger's first prompt follows the modes that VMS's debugger
// set, which are taken out first.
func mu151CompareFill(t *testing.T, ids []string, want, got map[string][]string) {
	t.Helper()

	modes := strings.NewReplacer("\x1b)0\x1b=", "", "\x1b>", "", "\x1b[?3l", "")

	fills := func(piece string) []string {
		found := mu151Fill.FindAllString(modes.Replace(piece), -1)
		for i, f := range found {
			// A prompt after a line feed has whatever ended the line
			// before it; only its own carriage control is compared, from
			// the last line feed but one.
			if k := strings.LastIndex(strings.TrimRight(f[:strings.IndexByte(f, 0)], "\r"), "\n"); k > 0 {
				f = f[strings.LastIndex(f[:k], "\n")+1:]
			}

			found[i] = fmt.Sprintf("%q", f)
		}

		return found
	}

	compared := 0

	for _, id := range ids {
		w, g := want[id], got[id]

		for i := range min(len(w), len(g)) {
			key := fmt.Sprintf("%s#%d", id, i+1)
			if _, differs := mu151Differences[key]; differs {
				continue
			}

			// T07's pieces are the timing's, both of them: how much of
			// TYPE's output a piece holds, and with it the prompt.
			if _, timed := mu151Timing[key]; timed || id == "T07" {
				continue
			}

			wf, gf := fills(w[i]), fills(g[i])
			compared += len(wf)

			if !slices.Equal(wf, gf) {
				t.Errorf("%s: the fill before the prompts:\n vms   %v\n govax %v", key, wf, gf)
			}
		}
	}

	if compared < 100 {
		t.Errorf("only %d prompts' fill compared; the log has many more", compared)
	}
}

// mu151Console boots a multiuser system set up as the VAX was for the
// probe, logs SYSTEM in at the console, and runs MU151.COM there.
func mu151Console(t *testing.T) (*multitest.System, *multitest.Line) {
	t.Helper()

	// 63 units make the interactive limit VMS 7.1's 64. Homes mounts
	// DUA1, for SYSTEM's home.
	s := multitest.New(t, multitest.Options{System: true, Homes: true, Limit: 63, Budget: 10 * time.Minute})
	s.VAXSylogin()

	s.Dispatch("CREATE/DIRECTORY DUA1:[SYSMGR]")

	if err := s.C.RTL.System.UpdateAuthorization(func(f *uaf.File) error {
		if r, ok := f.Find("SYSTEM"); ok {
			r.Device, r.Directory = "DUA1:", "[SYSMGR]"
		}

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	queues := filepath.Join(t.TempDir(), "qman.json")
	s.C.QueueFile = queues
	s.C.RTL.System.SetQueueFile(queues)

	for _, cmd := range []string{
		"START/QUEUE/MANAGER", "INITIALIZE/QUEUE/BATCH/START SYS$BATCH",
		"DEFINE/DEVICE MDA1 /MAXBLOCK=20000", "MOUNT/SYSTEM MDA1: MU151",
	} {
		if out := s.Dispatch(cmd); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", cmd, out)
		}
	}

	for _, name := range []string{
		"MU151.COM", "TTIDLE.MAR", "CALLME.MAR", "LSPIN.MAR", "DBG151.COM",
		"TERM151.COM", "MU151R.COM", "MU151PW.COM", "MU151PD.COM",
	} {
		data, err := os.ReadFile(filepath.Join(mu151Probe, strings.ToLower(name)))
		if err != nil {
			t.Fatal(err)
		}

		s.WriteFile("MDA1:[000000]"+name, strings.Split(strings.TrimRight(string(data), "\n"), "\n")...)
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type("@MDA1:[000000]MU151")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if got := op.Transcript(); !strings.Contains(got, "LONGMSG is 600 characters") {
		t.Fatalf("MU151.COM:\n%s", got)
	}

	return s, op
}
