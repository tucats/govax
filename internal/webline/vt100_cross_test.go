package webline

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/vtscreen"
)

// The cross-check (docs/planning/PHASE-181 - web emulator core.md,
// subtask 8): the web terminal's JavaScript core and govax's vtscreen are
// two models of the same VT100, written from the same guide, so the same
// bytes must leave them in the same state. TestVT100CrossCheck feeds the
// same streams to both, step by step, and compares after each step the
// picture (the screen, the cursor, the modes that show), the state (what
// doesn't show: the pending wrap, the character sets, DECSC's cursor,
// every mode, the tab stops, the LEDs, the bells), and the replies.
//
// The streams are every terminal capture and ttprobe log in testdata (a
// step at each event line or case piece, SET SIZE resizing), the corpus
// in testdata/vt181 written for the sequences sessions seldom send, and
// seeded random streams. A difference is a bug in one of the two models:
// it is settled from the guide, and fixed where it lies.

// A crossStream is one stream of the cross-check: where it came from, the
// screen's size, and its steps.
type crossStream struct {
	Name    string      `json:"-"`
	Columns int         `json:"columns"`
	Rows    int         `json:"rows"`
	Steps   []crossStep `json:"steps"`
	Notes   []string    `json:"-"` // what each step is, for a failure's message
}

// A crossStep is output from the host, or a new window size.
type crossStep struct {
	Bytes  []byte `json:"bytes,omitempty"` // base64 in the JSON, as node reads it
	Resize []int  `json:"resize,omitempty"`
}

// crossResult is one line of crosscheck.js's output: the stream's and
// step's numbers, and the core's picture, state, and replies after it.
type crossResult struct {
	Stream  int    `json:"s"`
	Step    int    `json:"i"`
	Picture string `json:"p"`
	State   string `json:"t"`
	Replies string `json:"r"`
}

// setSize matches a capture's SET SIZE event: "# 20 SET SIZE 132 24" (the
// script's line number is left out in testdata/vt181's streams).
var setSize = regexp.MustCompile(`^# (?:\d+ )?SET SIZE (\d+) (\d+)\s*$`)

// captureStream reads a capture (or a stream of testdata/vt181, in the
// same form) as a stream of 80 by 24: each run of output lines between
// event lines is a step, and a SET SIZE event is a resize.
func captureStream(t *testing.T, path string) crossStream {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	cs := crossStream{Name: path, Columns: 80, Rows: 24}

	var pending []string

	flush := func(note string) {
		if len(pending) == 0 {
			return
		}

		out, err := termscript.DecodeCapture(strings.Join(pending, "\n") + "\n")
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}

		pending = nil
		cs.Steps = append(cs.Steps, crossStep{Bytes: out})
		cs.Notes = append(cs.Notes, "output before "+note)
	}

	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	for n, line := range lines {
		if !strings.HasPrefix(line, "#") {
			pending = append(pending, line)

			continue
		}

		note := fmt.Sprintf("line %d, %q", n+1, line)
		flush(note)

		if m := setSize.FindStringSubmatch(line); m != nil {
			c, _ := strconv.Atoi(m[1])
			r, _ := strconv.Atoi(m[2])
			cs.Steps = append(cs.Steps, crossStep{Resize: []int{c, r}})
			cs.Notes = append(cs.Notes, note)
		}
	}

	flush("the end")

	return cs
}

// logStream reads a ttprobe log as a stream of 80 by 24: each case's
// lead, and each piece's output, a step.
func logStream(t *testing.T, path string) crossStream {
	t.Helper()

	rec, err := termscript.ReadRecord(path)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}

	cs := crossStream{Name: path, Columns: 80, Rows: 24}

	add := func(b []byte, note string) {
		if len(b) > 0 {
			cs.Steps = append(cs.Steps, crossStep{Bytes: b})
			cs.Notes = append(cs.Notes, note)
		}
	}

	for _, c := range rec.Cases {
		add(c.Lead, "case "+c.ID+"'s lead")

		for i, p := range c.Pieces {
			note := fmt.Sprintf("case %s, piece %d (keys %q)", c.ID, i+1, p.Keys)
			add(append(append([]byte{}, p.Output...), p.Late...), note)
		}
	}

	return cs
}

// randomPieces are what random streams are made of, as random.test.js's
// are: bytes that begin or continue sequences, and whole sequences.
var randomPieces = []string{
	"\x1b", "\x1b[", "\x1b[?", "\x1b#", "\x1b(", "\x1b)", ";", "?", "0", "1", "2", "3",
	"5", "6", "7", "8", "9", "99", "132", "A", "B", "C", "D", "H", "J", "K", "M", "Y",
	"c", "f", "g", "h", "l", "m", "n", "q", "r", "x", "y", "Z", "=", ">", "<", "E", "F",
	"G", "I", "\r", "\n", "\b", "\t", "\x0e", "\x0f", "\x18", "\x1a", "\x07", "\x05",
	"\x9b", "\x84", "\x85", "\x88", "\x8d", "\x90", "\xe9", " ", "~", "_", "text",
	"\x1b[?2l", "\x1b[?3h", "\x1b[?3l", "\x1b[?6h", "\x1b[?7l", "\x1b[2;4r", "\x1b#6",
	"\x1b#3", "\x1b#8", "\x1b7", "\x1b8", "\x1bc", "\x1b(0", "\x1b[6n", "\x1b[c", "\x1b[x",
	"\x1bZ", "\x1b[5n", "\x1b[1;3q", "\x1b[3g", "\x1bH", "\x1b[20h", "\x1b[1;4;5;7m",
}

// randomStream is a seeded random stream: a few steps of random pieces
// (now and then any byte), and now and then a resize between them.
func randomStream(seed uint64) crossStream {
	rng := rand.New(rand.NewPCG(seed, 181))
	sizes := [][2]int{{20, 6}, {80, 24}, {3, 2}, {132, 5}, {41, 7}}
	size := sizes[seed%uint64(len(sizes))]
	cs := crossStream{Name: fmt.Sprintf("random stream %d", seed), Columns: size[0], Rows: size[1]}

	for step := range 1 + rng.IntN(6) {
		if step > 0 && rng.IntN(5) == 0 {
			r := []int{2 + rng.IntN(40), 2 + rng.IntN(10)}
			cs.Steps = append(cs.Steps, crossStep{Resize: r})
			cs.Notes = append(cs.Notes, fmt.Sprintf("resize to %dx%d", r[0], r[1]))
		}

		var b []byte

		for range 1 + rng.IntN(60) {
			if rng.IntN(100) < 85 {
				b = append(b, randomPieces[rng.IntN(len(randomPieces))]...)
			} else {
				b = append(b, byte(rng.IntN(256)))
			}
		}

		cs.Steps = append(cs.Steps, crossStep{Bytes: b})
		cs.Notes = append(cs.Notes, fmt.Sprintf("output %q", b))
	}

	return cs
}

// crossStreams gathers every stream the cross-check runs.
func crossStreams(t *testing.T) []crossStream {
	t.Helper()

	root := filepath.Join("..", "..", "testdata")

	var streams []crossStream

	for _, pattern := range []string{"*/*.capture", "*/*/*.capture", "*/*/*/*.capture", "vt181/*.stream"} {
		paths, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatal(err)
		}

		for _, path := range paths {
			streams = append(streams, captureStream(t, path))
		}
	}

	for _, pattern := range []string{"*/*.raw", "*/*/*.raw", "*/*/*/*.raw"} {
		paths, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatal(err)
		}

		for _, path := range paths {
			streams = append(streams, logStream(t, path))
		}
	}

	for seed := range uint64(2000) {
		streams = append(streams, randomStream(seed))
	}

	return streams
}

// TestVT100CrossCheck runs every stream through the core (crosscheck.js)
// and vtscreen, and compares the two after each step.
func TestVT100CrossCheck(t *testing.T) {
	t.Parallel()

	node := findNode(t)
	streams := crossStreams(t)

	steps := 0
	for _, cs := range streams {
		steps += len(cs.Steps)
	}

	captures := 0
	for _, cs := range streams {
		if strings.HasSuffix(cs.Name, ".capture") {
			captures++
		}
	}

	if captures < 30 {
		t.Fatalf("only %d captures found in testdata", captures)
	}

	dir := t.TempDir()
	in := filepath.Join(dir, "streams.json")
	outPath := filepath.Join(dir, "results.jsonl")

	data, err := json.Marshal(map[string]any{"streams": streams})
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(in, data, 0o600); err != nil {
		t.Fatal(err)
	}

	if out, err := exec.Command(node, filepath.Join("jstest", "crosscheck.js"), "streams", in, outPath).CombinedOutput(); err != nil {
		t.Fatalf("crosscheck.js failed (%v):\n%s", err, out)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	screens := make([]*vtscreen.Screen, len(streams))
	broken := make([]bool, len(streams))
	differ := 0
	results := 0

	scan := bufio.NewScanner(f)
	scan.Buffer(make([]byte, 1<<20), 1<<24)

	for scan.Scan() {
		var r crossResult
		if err := json.Unmarshal(scan.Bytes(), &r); err != nil {
			t.Fatalf("result %d: %v", results+1, err)
		}

		results++

		cs := streams[r.Stream]
		if screens[r.Stream] == nil {
			screens[r.Stream] = vtscreen.New(cs.Columns, cs.Rows)
		}

		s := screens[r.Stream]

		step := cs.Steps[r.Step]
		if step.Resize != nil {
			s.Resize(step.Resize[0], step.Resize[1])
		} else {
			_, _ = s.Write(step.Bytes)
		}

		replies := hex.EncodeToString(s.TakeReplies())

		if broken[r.Stream] {
			continue
		}

		if diff := crossDiff(s.Picture()+"\n"+s.State()+"\nreplies "+replies,
			r.Picture+"\n"+r.State+"\nreplies "+r.Replies); diff != "" {
			broken[r.Stream] = true
			differ++

			if differ <= 10 {
				t.Errorf("%s, step %d (%s): vtscreen and the core differ:\n%s",
					cs.Name, r.Step+1, cs.Notes[r.Step], diff)
			}
		}
	}

	if err := scan.Err(); err != nil {
		t.Fatal(err)
	}

	if results != steps {
		t.Errorf("%d results from crosscheck.js, want one for each of %d steps", results, steps)
	}

	if differ > 10 {
		t.Errorf("... and %d more streams differ", differ-10)
	}

	t.Logf("%d streams (%d captures), %d steps compared", len(streams), captures, steps)
}

// crossDiff compares two texts line by line and describes the lines that
// differ ("" when none do), vtscreen's first.
func crossDiff(vt, core string) string {
	a := strings.Split(vt, "\n")
	b := strings.Split(core, "\n")

	var sb strings.Builder

	for i := range max(len(a), len(b)) {
		var la, lb string
		if i < len(a) {
			la = a[i]
		}

		if i < len(b) {
			lb = b[i]
		}

		if la != lb {
			fmt.Fprintf(&sb, "  vtscreen: %q\n  core:     %q\n", la, lb)
		}
	}

	return sb.String()
}

// TestVT100CrossCheckKeys compares the core's key encoder with
// vtscreen's: the same names, and every key's code in every combination
// of DECANM, DECCKM, DECKPAM, and LNM.
func TestVT100CrossCheckKeys(t *testing.T) {
	t.Parallel()

	node := findNode(t)
	outPath := filepath.Join(t.TempDir(), "keys.json")

	if out, err := exec.Command(node, filepath.Join("jstest", "crosscheck.js"), "keys", outPath).CombinedOutput(); err != nil {
		t.Fatalf("crosscheck.js failed (%v):\n%s", err, out)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}

	var got struct {
		Names []string          `json:"names"`
		Codes map[string]string `json:"codes"`
	}

	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}

	names := vtscreen.KeyNames()
	if !slices.Equal(got.Names, names) {
		t.Fatalf("key names differ:\n  vtscreen: %v\n  core:     %v", names, got.Names)
	}

	for _, name := range names {
		for bits := range 16 {
			m := vtscreen.Modes{
				ANSI:              bits&8 != 0,
				CursorKeys:        bits&4 != 0,
				KeypadApplication: bits&2 != 0,
				NewLine:           bits&1 != 0,
				Autowrap:          true,
				AutoRepeat:        true,
			}
			label := fmt.Sprintf("%s/%d%d%d%d", name, bits>>3&1, bits>>2&1, bits>>1&1, bits&1)

			want := "BREAK"
			if code, err := vtscreen.KeyCode(name, m); err == nil {
				want = hex.EncodeToString(code)
			}

			if got.Codes[label] != want {
				t.Errorf("%s: core %q, vtscreen %q", label, got.Codes[label], want)
			}
		}
	}
}
