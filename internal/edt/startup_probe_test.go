package edt

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// This file replays testdata/edt171's startup-file and macro cases
// (docs/planning/PHASE-171 - EDT startup macros journal help.md, subtasks
// 2 and 3) through Run,
// every session of each case, and compares every byte EDT writes with
// VMS's. The files are the ones the probe's scripts make with CREATE, and
// the DCL commands between the sessions (COPY, RENAME, DEFINE, DEASSIGN)
// change them as they did on VMS.

// startupCases are the cases replayed, by capture.
var startupCases = map[string][]string{
	"edt171.capture": {
		"C01", "C02", "C03", "C04", "C05", "C06", "C07", "C08", "C09", "C10",
		"C11", "C12", "C13", "M01", "M02", "M03", "M04", "M05", "M06",
	},
	"edt171d.capture": {"C15", "C16", "M09"},
}

// M07 and M10 (a macro from keypad mode's COMMAND and nokeypad's EXT) are
// typed with keypad keys and SEND, which this replay doesn't type: the
// oracle, multitest's TestEDT171Oracle, holds them. M11's macro that calls
// itself faulted VMS's EDT; govax's stops it (TestMacroDepth).

// startupKnown is, by case, the statement from which the rest of the case
// isn't compared, and why.
var startupKnown = map[string]struct {
	from int
	why  string
}{}

// startupScreen are the steps whose output is the screen's, by statement:
// the screen is drawn by Phase 169's code, whose bytes differ from VMS's
// (rows by cursor moves, not CR LF) and are held by their pictures, by
// multitest's TestEDT169Oracle. Here such a step must enter or leave the
// screen, and the steps around it are compared.
var startupScreen = map[int]string{
	519: "\x1b[;22r",
	522: "\x1b[;24r",
}

// TestStartupProbe replays the startup-file and macro cases of edt171's captures.
func TestStartupProbe(t *testing.T) {
	t.Parallel()

	files := probeScriptFiles(t, "edt171.script")
	for name, lines := range probeScriptFiles(t, "edt171d.script") {
		files[name] = lines
	}

	for capture, names := range startupCases {
		cases := readProbeIn(t, "edt171", capture)

		for _, name := range names {
			t.Run(name, func(t *testing.T) {
				t.Parallel()

				dir := &probeDir{files: map[string][]string{}, logicals: map[string]string{}}
				for n, l := range files {
					dir.files[n] = l
				}

				// EDTINI.EDT is C02's copy of A.EDT; edt171d's run had it.
				if !strings.HasPrefix(name, "C0") || name > "C02" {
					dir.files["EDTINI.EDT"] = files["A.EDT"]
				}

				replayStartupCase(t, name, cases[name], dir)
			})
		}
	}
}

// replayStartupCase runs each EDIT/EDT session of a case, and the DCL
// commands between them on dir.
func replayStartupCase(t *testing.T, name string, steps []probeStep, dir *probeDir) {
	t.Helper()

	known := startupKnown[name]

	for i := 0; i < len(steps); i++ {
		st := steps[i]
		if known.from > 0 && st.stmt >= known.from {
			t.Logf("%s from %d: known: %s", name, known.from, known.why)

			return
		}

		if !strings.HasPrefix(st.typed, "EDIT/EDT") {
			dir.dcl(st.typed)

			continue
		}

		// The session's steps run to the one after which DCL prompts.
		end := i
		for end < len(steps) && !strings.HasSuffix(steps[end].out, dclPrompt) {
			end++
		}

		if end == len(steps) {
			t.Fatalf("%s %d: the session never ends", name, st.stmt)
		}

		opts := startupOptions(st.typed)
		opts.Files = &probeDirFiles{dir: dir}

		term := &probeTerminal{steps: steps[i+1 : end+1]}
		Run(term, opts)
		term.got = append(term.got, term.out.String())

		if len(term.got) != end-i+1 {
			t.Errorf("%s %d: EDT ended after %d steps, VMS's after %d", name, st.stmt, len(term.got), end-i+1)
		}

		for k, got := range term.got {
			if i+k > end {
				break
			}

			step := steps[i+k]
			if known.from > 0 && step.stmt >= known.from {
				break
			}

			want := step.out
			if k == 0 {
				want = strings.TrimPrefix(want, step.typed+"\r\n")
			}

			// DCL's prompt, and the CR LF VMS's begins with after EDT's
			// leaving sequence (DEVIATIONS.md, Phase 166's "DCL's prompt
			// after EDT"), aren't EDT's.
			if i+k == end {
				want = strings.TrimSuffix(want, dclPrompt)
				if strings.HasSuffix(want, "\x1b>\r\n") {
					want = strings.TrimSuffix(want, "\r\n")
				}

				// After EDT's own last line, DCL's prompt begins with a CR.
				if strings.HasSuffix(want, "\n\r") {
					want = strings.TrimSuffix(want, "\r")
				}
			}

			if mark, ok := startupScreen[step.stmt]; ok {
				if !strings.Contains(got, mark) {
					t.Errorf("%s %d %q: %q doesn't have %q", name, step.stmt, step.typed, got, mark)
				}

				continue
			}

			if got != want {
				t.Errorf("%s %d %q:\n got %q\nwant %q", name, step.stmt, step.typed, got, want)
			}
		}

		i = end
	}
}

// startupOptions are the Options an EDIT/EDT command line gives: its
// input and its /COMMAND or /NOCOMMAND.
func startupOptions(line string) Options {
	opts := Options{Now: func() time.Time { return probeNow }}

	cmd, input, _ := strings.Cut(line, " ")
	opts.Input = input

	for _, q := range strings.Split(cmd, "/")[2:] {
		name, value, _ := strings.Cut(q, "=")

		switch name {
		case "COMMAND":
			opts.Command.Given, opts.Command.Spec = true, value
		case "NOCOMMAND":
			opts.Command.Negated = true
		}
	}

	return opts
}

// probeScriptFiles are the files a script makes with CREATE, by their
// names as typed, in capitals: each line typed after the CREATE to the
// Ctrl/Z.
func probeScriptFiles(t *testing.T, script string) map[string][]string {
	t.Helper()

	f, err := os.Open(filepath.Join("..", "..", "testdata", "edt171", script))
	if err != nil {
		t.Fatal(err)
	}

	defer f.Close()

	files := map[string][]string{}

	var (
		name  string
		lines []string
	)

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()

		switch {
		case strings.HasPrefix(line, `TYPE "CREATE `):
			name, lines = strings.ToUpper(strings.TrimSuffix(strings.TrimPrefix(line, `TYPE "CREATE `), `"`)), []string{}

		case name != "" && strings.HasPrefix(line, `TYPE "`):
			lines = append(lines, strings.ReplaceAll(line[len(`TYPE "`):len(line)-1], `""`, `"`))

		case name != "" && line == "KEY CTRL/Z":
			files[name] = lines
			name = ""
		}
	}

	return files
}

// probeDir is the probe's directory, SYS$SYSDEVICE:[EDT171], and the
// process's logical names, as the cases' DCL commands leave them. Files
// are by name in capitals, a subdirectory's with "[.SUB]" before it.
type probeDir struct {
	files    map[string][]string
	logicals map[string]string
}

// dcl does what a DCL command between sessions does to the files and
// logical names; any other command does nothing here.
func (d *probeDir) dcl(line string) {
	words := strings.Fields(strings.ToUpper(line))
	if len(words) < 2 {
		return
	}

	switch words[0] {
	case "COPY":
		d.files[d.name(words[2])] = d.files[d.name(words[1])]
	case "RENAME":
		d.files[d.name(words[2])] = d.files[d.name(words[1])]
		delete(d.files, d.name(words[1]))
	case "DEFINE":
		if words[1] != "KEY" && words[1] != "MACRO" {
			d.logicals[words[1]] = words[2]
		}
	case "DEASSIGN":
		delete(d.logicals, words[1])
	}
}

// name is a file's name in the directory: the probe's device and
// directory taken off, a subdirectory's left as [.SUB], no version.
func (d *probeDir) name(spec string) string {
	spec = strings.ToUpper(spec)
	spec = strings.TrimPrefix(spec, "SYS$SYSDEVICE:[EDT171]")
	spec = strings.Replace(spec, "SYS$SYSDEVICE:[EDT171.", "[.", 1)
	spec, _, _ = strings.Cut(spec, ";")

	return spec
}

// probeDirFiles is the FileSystem of a replayed session: the input and
// the startup files from probeDir, by RMS's rules as far as the cases go.
type probeDirFiles struct {
	dir *probeDir
}

func (f *probeDirFiles) Open(spec string) (*InputFile, error) {
	name := f.dir.name(spec)

	lines, ok := f.dir.files[name]
	if !ok {
		return &InputFile{Name: "SYS$SYSDEVICE:[EDT171]" + name, Missing: true}, nil
	}

	return &InputFile{Name: "SYS$SYSDEVICE:[EDT171]" + name + ";1", Lines: lines}, nil
}

func (f *probeDirFiles) Write(WriteRequest) (string, error) {
	return "", &CreateError{Name: "?", Text: "%RMS-E-PRV, the replay writes no files"}
}

func (f *probeDirFiles) Include(spec, _ string) ([]string, error) {
	lines, ok := f.dir.files[f.dir.name(spec)]
	if !ok {
		return nil, &IncludeError{Missing: true, Name: spec, Text: "%RMS-E-FNF, file not found"}
	}

	return slices.Clone(lines), nil
}

// Command finds a startup file: a logical name translated, the name's
// directory SYS$LIBRARY's for EDTSYS's default (none unless the case
// defined it), and its type .EDT if it gives none.
func (f *probeDirFiles) Command(spec, def string) ([]string, error) {
	name := strings.ToUpper(spec)
	if to, ok := f.dir.logicals[name]; ok {
		name = to
	}

	placed := strings.ContainsAny(name, "[:")
	name = f.dir.name(name)

	if !placed && def == systemDefault {
		lib, ok := f.dir.logicals["SYS$LIBRARY"]
		if !ok {
			return nil, &IncludeError{Missing: true, Name: spec, Text: "%RMS-E-FNF, file not found"}
		}

		name = f.dir.name(lib) + name
	}

	file := name
	if at := strings.LastIndexByte(name, ']'); at >= 0 {
		file = name[at+1:]
	}

	if !strings.Contains(file, ".") {
		name += ".EDT"
	}

	lines, ok := f.dir.files[name]
	if !ok {
		return nil, &IncludeError{Missing: true, Name: spec, Text: "%RMS-E-FNF, file not found"}
	}

	return slices.Clone(lines), nil
}
