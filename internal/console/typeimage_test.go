package console

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/bootdata"
	"github.com/tucats/govax/internal/dclshr"
	"github.com/tucats/govax/internal/respath"
	"github.com/tucats/govax/internal/vmserrors"
)

// TypeImageEnv names the environment variable that runs the TYPE
// oracles with TYPE.EXE (docs/planning/PHASE-154 - native TYPE.md,
// subtask 8): set, InstallTypeImage gives the console a SYS$SYSTEM that
// holds it.
const TypeImageEnv = "GOVAX_TYPE_IMAGE"

// InstallTypeImage gives a console with no system volume a SYS$SYSTEM
// that holds TYPE.EXE, so that DCL runs TYPE.EXE for TYPE, as on a
// system volume: a volume of its own on DUA7 (so the probe's volumes
// stay as they were), [SYSEXE]TYPE.EXE copied to it from the committed
// image, and SYS$SYSTEM a system logical name for the directory. DCLSHR
// comes from the copy built into govax. Only when TypeImageEnv is set.
func InstallTypeImage(t testing.TB, dispatch func(string) string) {
	t.Helper()

	if os.Getenv(TypeImageEnv) == "" {
		return
	}

	installTypeImage(t, dispatch)
}

// installTypeImage is InstallTypeImage whatever TypeImageEnv says, for
// a test of what only TYPE.EXE does.
func installTypeImage(t testing.TB, dispatch func(string) string) {
	t.Helper()

	dir := t.TempDir()
	image := filepath.Join(dir, "type.exe")

	if err := os.WriteFile(image, dclshr.TypeImage(), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, line := range []string{
		`INITIALIZE/CONTAINER "` + filepath.Join(dir, "sys.dsk") + `" /DEVICE=RD51 TYPESYS`,
		`MOUNT/WRITE DUA7 /CONTAINER="` + filepath.Join(dir, "sys.dsk") + `"`,
		"CREATE/DIRECTORY DUA7:[SYSEXE]",
		`COPY/BINARY "` + image + `"/HOST DUA7:[SYSEXE]TYPE.EXE/QUIET`,
		// Every user may run it, as on the system volume.
		"SET SECURITY/PROTECTION=(S:RWE,O:RWE,G:RE,W:RE) DUA7:[000000]SYSEXE.DIR",
		"SET SECURITY/PROTECTION=(S:RWE,O:RWE,G:RE,W:RE) DUA7:[SYSEXE]TYPE.EXE",
		"DEFINE/SYSTEM/EXECUTIVE_MODE SYS$SYSTEM DUA7:[SYSEXE]",
	} {
		if out := dispatch(line); strings.Contains(out, "-E-") || strings.Contains(out, "-F-") {
			t.Fatalf("%s: %s", line, out)
		}
	}
}

// installStartedTypeImage is InstallTypeImage for an oracle's console
// that hasn't started a system: TYPE.EXE needs one, as any image does
// (memory to run in, VMINIT), so with TypeImageEnv set STARTUP.COM runs
// first, from govax's own files. The node's name is STARTUP.COM's after;
// an oracle that needs its probe's sets it again.
func installStartedTypeImage(t *testing.T, d *Dispatcher, c *Console, buf *bytes.Buffer) {
	t.Helper()

	if os.Getenv(TypeImageEnv) == "" {
		return
	}

	c.Paths = respath.New(nil, bootdata.FS)
	installPlainDebugger(c)

	if err := c.RunHostProcedure("startup.com", d.Dispatch); err != nil {
		t.Fatalf("STARTUP.COM: %v", err)
	}

	InstallTypeImage(t, func(line string) string {
		buf.Reset()

		if err := d.Dispatch(line); err != nil && !vmserrors.MessageInhibited(err) {
			return "%" + err.Error()
		}

		return buf.String()
	})
}
