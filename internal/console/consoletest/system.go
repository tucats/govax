package consoletest

import (
	"bytes"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/respath"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/sysvol"
	"github.com/tucats/govax/internal/vmserrors"
)

// System is a console as govax starts one on a system volume of its own:
// the volume made and filled in (internal/sysvol), mounted on DUA0, and
// STARTUP.COM run, so that DCL commands run as at the $ prompt, with
// SYS$SYSTEM, SYS$SHARE, and the rest. A test gives it commands with Run.
type System struct {
	t       testing.TB
	Console *console.Console
	out     *bytes.Buffer
	d       *console.Dispatcher
}

// SystemType is the disk type of a System's volume: the smallest that
// holds the system volume's files, so that it is quick to make.
const SystemType = "RD51"

// NewSystem returns a System whose DCL grammar is console.dcl edited by
// edit (nil for none): a test may add a verb, or give one an image. The
// volume is a container in a temporary directory, gone after the test.
func NewSystem(t testing.TB, edit func(grammar string) string) *System {
	t.Helper()

	// The grammar govax carries, as cmd/govax reads it when the system
	// volume has none of its own.
	text, err := fs.ReadFile(bootdata.FS, "console.dcl")
	if err != nil {
		t.Fatal(err)
	}

	grammar := string(text)
	if edit != nil {
		grammar = edit(grammar)
	}

	g, err := dcl.ParseGrammar(grammar)
	if err != nil {
		t.Fatalf("console.dcl, edited: %v", err)
	}

	var out bytes.Buffer

	c := console.New(&out)
	if err := c.Init(64 * 1024); err != nil {
		t.Fatalf("Init: %v", err)
	}

	t.Cleanup(func() { _ = c.Mounts.DismountAll() })

	r := c.Commands().MountSystemVolume(dclcmd.SystemVolume{
		File: filepath.Join(t.TempDir(), "govax-system.dsk"),
		Type: SystemType,
	})
	if !r.Mounted {
		t.Fatalf("system volume not mounted: %+v\n%s", r, out.String())
	}

	c.Paths = respath.New(nil, bootdata.FS)
	d := console.NewDispatcher(c, g)
	InstallDebugger(t, c, d)

	if err := c.RunStartup(d.Dispatch); err != nil {
		t.Fatalf("RunStartup: %v\n%s", err, out.String())
	}

	t.Cleanup(c.EndSession)

	return &System{t: t, Console: c, out: &out, d: d}
}

// Run gives DCL one command line and returns what it wrote: its output,
// and its message, if it failed with one not yet shown.
func (s *System) Run(line string) string {
	s.t.Helper()

	s.out.Reset()

	// The message has the fields of the process's message mask, as at
	// the prompt (SET MESSAGE).
	if err := s.d.Dispatch(line); err != nil && !vmserrors.MessageInhibited(err) {
		s.out.WriteString(s.Console.FailureText(err))
	}

	return s.out.String()
}

// Quietly runs each line, failing the test if one writes anything.
func (s *System) Quietly(lines ...string) {
	s.t.Helper()

	for _, line := range lines {
		if got := s.Run(line); got != "" {
			s.t.Fatalf("%s:\n%s", line, got)
		}
	}
}

// WriteText writes a text file, spec, on the system volume (DUA0), its
// records the lines given, as EDIT or CREATE would write them.
func (s *System) WriteText(spec string, lines ...string) {
	s.t.Helper()

	s.WriteFile(spec, sysvol.Canonical([]byte(strings.Join(lines, "\n")+"\n"), sysvol.Text), sysvol.Text)
}

// WriteFile writes a file, spec, on the system volume (DUA0): text
// records, or an image's blocks, by f.
func (s *System) WriteFile(spec string, contents []byte, f sysvol.Format) {
	s.t.Helper()

	kind := rms.TextRecords
	if f == sysvol.Binary {
		kind = rms.ImageBlocks
	}

	if _, err := s.Console.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA0:" + spec}, kind, sysvol.Records(contents, f)); err != nil {
		s.t.Fatalf("%s: %v", spec, err)
	}
}
