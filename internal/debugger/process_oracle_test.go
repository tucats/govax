package debugger_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/testproc"
)

// The session oracle replayed in a process debugger
// (docs/planning/PHASE-149 - debugger in any process.md, subtask 8): each
// probe session of TestDebuggerSessionOracle, run in a multiuser session's
// own debugger instead of process 1's, the image RUN/DEBUG in the
// session's process, the commands typed at the session's terminal as a
// user types them. The commands whose output differs from VMS's log must
// be those TestDebuggerSessionOracle expects, or fewer, less any listed in
// processDifferences.
//
// The session is SYSTEM's, which may read the host's files: the probes'
// images and sources are host files, as in the console's oracle.

// processDifferences are the commands, by session log and position among
// the script's commands, that differ from VMS's log in a process's
// debugger and not in process 1's, and why.
var processDifferences = map[string]map[int]string{
	"errors.dlg": {7: "govax's own hint after a DCL verb typed at DBG> (%DEBUG-I-CONSOLECOMMAND), which " +
		"the console's oracle gives none of, its debugger having no DCL grammar beside it"},
}

// processOracleShards is how many child processes the sessions are spread
// across: each boots a multiuser system per session, so a child takes a
// handful.
const processOracleShards = 8

// TestProcessDebuggerSessionOracle replays every probe session in a
// process debugger.
func TestProcessDebuggerSessionOracle(t *testing.T) {
	testproc.Parallel(t)

	cases := sessionCases()

	for shard := range processOracleShards {
		t.Run(fmt.Sprintf("shard%d", shard), func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			for i := shard; i < len(cases); i += processOracleShards {
				sc := cases[i]

				t.Run(sc.log, func(t *testing.T) {
					checkProcessSession(t, sc)
				})
			}
		})
	}
}

// checkProcessSession replays one session in a process debugger and
// checks its differences from VMS's log.
func checkProcessSession(t *testing.T, sc sessionCase) {
	t.Helper()

	started := time.Now()

	expected := map[int]string{}
	for n, reason := range expectedDifferences[sc.log] {
		expected[n] = reason
	}

	for n, reason := range processDifferences[sc.log] {
		expected[n] = reason
	}

	script := readScriptIn(t, sc.dir, sc.script)

	for _, d := range diffSession(t, sc, script, processOutputs(t, sc, script)) {
		if _, ok := expected[d.n]; !ok {
			t.Errorf("#%d %s differs from the VMS log in a process debugger:\n got:\n%s\nwant:\n%s",
				d.n, d.command, d.got, d.want)
		}
	}

	if elapsed := time.Since(started); elapsed > 20*time.Second {
		t.Logf("%s took %v", sc.log, elapsed)
	}
}

// processOutputs runs a session's script in a multiuser session's
// debugger and returns what it printed for each command, as govaxOutput
// returns it in the console's oracle.
func processOutputs(t *testing.T, sc sessionCase, script []string) [][]string {
	t.Helper()

	// With paging on, as VMS has it, a process's P0 is only as long as
	// what was made in it, so a jump past the image is VMS's ACCVIO;
	// with it off, a new process's P0 is its whole table, demand-zero.
	// The sessions run the probes' images from the host, so the host is
	// open to them (docs/planning/PHASE-186 - host lockdown.md).
	s := multitest.New(t, multitest.Options{Settings: map[string]string{
		"vax.sysgen.paging.enable": "true",
		"vax.multiuser.host":       "true",
	}})

	// The console's oracle runs with the user-mode step trace off; it's a
	// machine setting, so it is the session's too.
	s.C.CPU.SetDebug(s.C.CPU.Debug() &^ registers.DebugUserStep)

	l, err := s.Login("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	if sc.part != "" {
		l.Type("DEFINE TRACE73_PART " + sc.part)
	}

	image := consoletest.RepoPath(t, filepath.FromSlash(sc.image))
	source := consoletest.RepoPath(t, filepath.FromSlash(sc.source))

	// VMS's logs are files, their lines unbroken: the terminal is made
	// wide enough that it doesn't wrap them.
	l.Type("SET TERMINAL/WIDTH=511", `RUN/DEBUG "`+image+`"`, `SET SOURCE "`+source+`"`)
	l.Type(script...)

	if !endsSession(script) {
		l.Type("EXIT")
	}

	l.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, l.Transcript())
	}

	outputs, err := splitTranscript(l.Transcript(), script)
	if err != nil {
		t.Fatalf("%v\n%s", err, l.Transcript())
	}

	return outputs
}

// endsSession reports whether a script ends its debugger session itself.
func endsSession(script []string) bool {
	for _, command := range script {
		if word := strings.ToUpper(strings.Fields(command)[0]); word == "EXIT" || word == "QUIT" {
			return true
		}
	}

	return false
}

// splitTranscript cuts a session's transcript into each command's output:
// the text after the command's echo at the DBG> prompt, up to the next
// prompt, its lines as govaxOutput gives them.
func splitTranscript(transcript string, script []string) ([][]string, error) {
	text := strings.ReplaceAll(transcript, "\r", "")
	pos := 0
	outputs := make([][]string, len(script))

	for i, command := range script {
		echo := "DBG> " + command + "\n"

		at := strings.Index(text[pos:], echo)
		if at < 0 {
			return nil, fmt.Errorf("no echo of #%d %q", i, command)
		}

		start := pos + at + len(echo)

		end := len(text)
		for _, prompt := range []string{"DBG> ", "\n$ "} {
			if next := strings.Index(text[start:], prompt); next >= 0 && start+next < end {
				end = start + next
			}
		}

		// A command that ended the session is followed by DCL's prompt.
		if strings.HasPrefix(text[start:], "$ ") {
			end = start
		}

		for _, line := range strings.Split(strings.TrimSuffix(text[start:end], "\n"), "\n") {
			if line = strings.TrimRight(line, " "); line != "" && !isProgramOutput(line) {
				outputs[i] = append(outputs[i], line)
			}
		}

		pos = end
	}

	return outputs, nil
}
