package edt

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// probeTerminal is a terminal for replaying a capture's session through
// Run: its reads give the steps' lines, echoed as VMS's terminal driver
// echoes them, and its output is kept step by step, each step's being
// what the capture shows after the line was typed: the echo, EDT's
// output, and the next prompt.
//
// It reads keys as a driven terminal does (KeyReader): a key read takes
// a step's line's first character, unechoed, and leaves the rest typed
// ahead, which the next line read echoes after its prompt and gets, as
// VMS's driver did (X01: DEFK took HELP's H, and ELP ran).
type probeTerminal struct {
	steps []probeStep
	next  int
	out   strings.Builder
	got   []string
	ahead *string
}

func (p *probeTerminal) KeyReads() bool { return true }

func (p *probeTerminal) ReadKey() Input {
	if p.ahead != nil {
		key, rest := (*p.ahead)[:1], (*p.ahead)[1:]

		p.ahead = nil
		if rest != "" {
			p.ahead = &rest
		}

		return Input{Kind: InputLine, Text: key}
	}

	p.got = append(p.got, p.out.String())
	p.out.Reset()

	if p.next == len(p.steps) {
		return Input{Kind: InputStopped}
	}

	st := p.steps[p.next]
	p.next++

	switch st.typed {
	case "<SPACE>":
		return Input{Kind: InputLine, Text: " "}
	case "":
		return Input{Kind: InputLine, Text: "\r"}
	case "<CTRL/Z>":
		return Input{Kind: InputLine, Text: "\x1a"}
	}

	if rest := st.typed[1:] + "\r"; true {
		p.ahead = &rest
	}

	return Input{Kind: InputLine, Text: st.typed[:1]}
}

func (p *probeTerminal) ReadLine(prompt string) Input {
	p.out.WriteString(prompt)

	if p.ahead != nil {
		// What a key read left typed ahead: the line's rest, its Return
		// at the end.
		text := strings.TrimSuffix(*p.ahead, "\r")
		p.ahead = nil
		p.out.WriteString(text + "\r\n")

		return Input{Kind: InputLine, Text: text}
	}

	p.got = append(p.got, p.out.String())
	p.out.Reset()

	if p.next == len(p.steps) {
		return Input{Kind: InputStopped}
	}

	st := p.steps[p.next]
	p.next++

	if st.typed == "<CTRL/Z>" {
		// The driver's reverse-video Exit, and its line's end.
		p.out.WriteString("\x1b7\x1b[7m Exit \x1b[m\x1b8\r\n")

		return Input{Kind: InputEnd}
	}

	if st.typed == "<SPACE>" {
		// A key read: EDT reads it without echo.
		return Input{Kind: InputLine, Text: " "}
	}

	p.out.WriteString(st.typed + "\r\n")

	return Input{Kind: InputLine, Text: st.typed}
}

// Write writes text as VMS's terminal driver does: a CR before each LF
// that doesn't follow one, in this write or at the end of the last.
func (p *probeTerminal) Write(text string) {
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' && !strings.HasSuffix(p.out.String(), "\r") {
			p.out.WriteByte('\r')
		}

		p.out.WriteByte(text[i])
	}
}

func (p *probeTerminal) Interactive() bool         { return true }
func (p *probeTerminal) Size() (width, height int) { return 80, 24 }

// dclPrompt is what DCL writes after EDT ends: its prompt, a NUL (the
// terminal's fill) and "$ ".
const dclPrompt = "\x00$ "

// probeSessionKnown is the steps whose output is known to differ from
// VMS's, by case, from a statement on: why, and the statement from
// which the rest of the case is left out (0 for the one step alone).
var probeSessionKnown = map[string][]struct {
	stmt, from int
	why        string
}{
	"Y06": {{573, 573, "HELP's diagram and pages are EDTHELP.HLB's text, govax's own words (Phase 166's Decision 11)"}},
	"Z06": {
		{219, 0, "HELP's keypad diagram is EDTHELP.HLB's, its control keys' list in govax's own words (Phase 166's Decision 11)"},
		{221, 0, "leaving HELP's screen"},
		{225, 0, "HELP's keypad diagram"},
		{227, 0, "leaving HELP's screen"},
		{231, 0, "HELP's keypad diagram"},
		{233, 0, "HELP's page for a key"},
		{235, 0, "leaving HELP's screen"},
	},
}

// probeSessionJoined is, by case, the statement from which the rest of
// the case's output is compared as one, not step by step: where the probe
// typed its lines ahead of EDT, so that the capture's steps split VMS's
// output elsewhere than the replay's do. In X01 DEFK's key read took
// HELP's H, ELP was left typed ahead, and each line after was typed while
// EDT still worked on the one before.
var probeSessionJoined = map[string]int{
	"X01": 967,
}

// probeSessionUnset is, by case, the line number VMS left unset on a
// PASTE's last, partial line at [EOB] (memory it hadn't written:
// DEVIATIONS.md), and the number govax gives that line in its place, as
// TYPE shows each. The rest of the case is compared as it is.
var probeSessionUnset = map[string][2]string{
	"Y04": {"1159131213.58095 ", "    8       "},
	"Z04": {"    0.00002 ", "    9       "},
}

// TestProbeSessions replays each case of the probe's captures through
// Run, step by step, and compares every byte EDT writes with VMS's: line
// mode and hardcopy change mode, their frames, prompts, and messages.
func TestProbeSessions(t *testing.T) {
	t.Parallel()

	for _, capture := range []string{"edt168.capture", "edt168b.capture", "edt168c.capture", "edt168d.capture"} {
		cases := readProbe(t, capture)

		names := make([]string, 0, len(cases))
		for name := range cases {
			names = append(names, name)
		}

		slices.Sort(names)

		for _, name := range names {
			t.Run(strings.TrimSuffix(capture, ".capture")+"/"+name, func(t *testing.T) {
				t.Parallel()
				replaySession(t, name, cases[name])
			})
		}
	}
}

// replaySession runs one case's EDT session, from its EDIT/EDT on.
func replaySession(t *testing.T, name string, steps []probeStep) {
	t.Helper()

	opts := Options{Now: func() time.Time { return probeNow }}

	start := -1

	for i, st := range steps {
		if strings.Contains(st.typed, "DEVICE_TYPE=LA36") {
			opts.Terminal = hardcopyKind
		}

		if strings.HasPrefix(st.typed, "EDIT/EDT ") {
			start = i

			break
		}
	}

	if start < 0 {
		t.Skip("no EDIT/EDT")
	}

	file := strings.TrimPrefix(steps[start].typed, "EDIT/EDT ")
	lines, ok := probeFiles[file]

	if !ok {
		t.Fatalf("no file %s", file)
	}

	opts.Input = file
	opts.Files = &fakeFiles{in: &InputFile{Name: "DKA0:[PROBE]" + file, Lines: lines}}

	term := &probeTerminal{steps: steps[start+1:]}
	Run(term, opts)
	term.got = append(term.got, term.out.String())

	// The session must have ended where VMS's did: at a QUIT or EXIT, the
	// output after it DCL's prompt.
	if last := steps[start+len(term.got)-1]; !strings.HasSuffix(last.out, dclPrompt) {
		t.Errorf("%s: EDT ended after %d %q, where VMS's went on", name, last.stmt, last.typed)
	}

	skipFrom := 0
	joinFrom := probeSessionJoined[name]

	var joinedGot, joinedWant strings.Builder

	defer func() {
		if joinedGot.String() != joinedWant.String() {
			t.Errorf("%s from %d, joined:\n got %q\nwant %q", name, joinFrom, joinedGot.String(), joinedWant.String())
		}
	}()

	for k, got := range term.got {
		if k >= len(steps)-start {
			break
		}

		st := steps[start+k]

		if skipFrom > 0 && st.stmt >= skipFrom {
			break
		}

		want := st.out
		if u, ok := probeSessionUnset[name]; ok {
			want = strings.ReplaceAll(want, u[0], u[1])
		}

		if k == 0 {
			want = strings.TrimPrefix(want, st.typed+"\r\n")
		}

		if k == len(term.got)-1 {
			want = strings.TrimSuffix(want, dclPrompt)
		}

		known := ""

		for _, kn := range probeSessionKnown[name] {
			if kn.stmt == st.stmt {
				known, skipFrom = kn.why, kn.from
			}
		}

		switch {
		case joinFrom > 0 && st.stmt >= joinFrom && known == "":
			joinedGot.WriteString(got)
			joinedWant.WriteString(want)
		case known != "":
			t.Logf("%s %d %q: known: %s", name, st.stmt, st.typed, known)
		case got != want:
			t.Errorf("%s %d %q:\n got %q\nwant %q", name, st.stmt, st.typed, got, want)
		}
	}
}
