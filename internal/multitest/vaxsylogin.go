package multitest

import (
	"io/fs"
	"strings"

	"github.com/tucats/govax/internal/bootdata"
)

// vaxSyloginRestore is the last command of govax's SYLOGIN.COM, which
// gives back the verification setting its first line saved.
const vaxSyloginRestore = "$ exit 1+0*f$verify(v)"

// VAXSylogin gives the system the login procedure of the VAX that govax's
// probes ran on: a SYLOGIN.COM that turns verification off without
// showing it and leaves it off. A batch job starts with verification on,
// and the job's first file starts as the login procedures leave it; on
// that VAX, the probes' job logs show no line of a login procedure and
// a first file unverified (testdata/bat98's BAT98J showed F$VERIFY() 0),
// so an oracle that compares a job's log calls this.
//
// With a system volume, SYS$MANAGER:SYLOGIN.COM gets a new version,
// govax's own with its last line a plain EXIT, so the system's other
// login commands still run. Without one, SYS$SYLOGIN is defined as a
// SYLOGIN.COM in DUA1's master directory (Options.Homes mounts DUA1)
// that does only that.
func (s *System) VAXSylogin() {
	s.t.Helper()

	if strings.TrimSpace(s.Dispatch(`WRITE SYS$OUTPUT F$TRNLNM("SYS$SYLOGIN")`)) != "" {
		text, err := fs.ReadFile(bootdata.FS, "sylogin.com")
		if err != nil {
			s.t.Fatal(err)
		}

		lines := strings.Split(strings.TrimRight(string(text), "\n"), "\n")

		last := len(lines) - 1
		if lines[last] != vaxSyloginRestore {
			s.t.Fatalf("SYLOGIN.COM ends %q, not %q", lines[last], vaxSyloginRestore)
		}

		lines[last] = "$ exit"

		s.WriteFile("SYS$MANAGER:SYLOGIN.COM", lines...)

		return
	}

	s.WriteFile("DUA1:[000000]SYLOGIN.COM", "$ ! SYLOGIN.COM - verification off, as the probes' VAX left it. 'F$VERIFY(0)'", "$ EXIT")

	if out := s.Dispatch("DEFINE/SYSTEM/EXECUTIVE_MODE/NOLOG SYS$SYLOGIN DUA1:[000000]SYLOGIN.COM"); out != "" {
		s.t.Fatalf("DEFINE SYS$SYLOGIN: %s", out)
	}
}
