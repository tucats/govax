package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestInstallTracedImage: INSTALL ADD refuses an image linked with
// traceback (LINK's default) privileges, /EXECUTE_ONLY, or /RESIDENT, as
// VMS 7.1 did (docs/planning/PHASE-159 - WHAT utility.md, V.6), and takes
// it with /OPEN alone; the same image linked /NOTRACEBACK may be
// privileged.
func TestInstallTracedImage(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[I159]", "SET DEFAULT SYS$SYSDEVICE:[I159]")
	s.WriteText("[I159]I159.MAR",
		"	.TITLE	I159",
		"	.ENTRY	START, ^M<>",
		"	MOVL	#1, R0",
		"	RET",
		"	.END	START")
	s.Quietly("MACRO/NOLIST I159", "LINK/NOMAP I159", "LINK/NOMAP/NOTRACEBACK/EXECUTABLE=I159N I159")

	refused := "%INSTALL-E-FAIL, failed to CREATE entry for DISK$GOVAXSYS:<I159>I159.EXE\n" +
		"-INSTALL-E-IMGTRACED, /TRACEBACK image cannot be a privileged, execute_only, or resident image\n"

	for _, qualifiers := range []string{"/PRIVILEGED=WORLD", "/EXECUTE_ONLY", "/RESIDENT"} {
		if got := s.Run("INSTALL ADD I159" + qualifiers); got != refused {
			t.Errorf("INSTALL ADD I159%s:\n%s", qualifiers, got)
		}
	}

	if got := s.Run("INSTALL LIST I159"); !strings.Contains(got, "NOKFEFND") {
		t.Errorf("a refused image on the list:\n%s", got)
	}

	for _, line := range []string{"INSTALL ADD I159/OPEN", "INSTALL ADD I159N/PRIVILEGED=WORLD"} {
		if got := s.Run(line); got != "" {
			t.Errorf("%s:\n%s", line, got)
		}
	}
}

// TestStartupInstallsSharedImages: STARTUP.COM installs the shareable
// images govax supplies in SYS$SHARE, so that an image installed with
// privileges may use them (docs/planning/PHASE-159 - WHAT utility.md,
// V.9).
func TestStartupInstallsSharedImages(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	for _, name := range []string{"FTNRTL", "PLIGRTL", "DCLSHR", "JSONRTL"} {
		got := s.Run("INSTALL LIST SYS$SHARE:" + name)
		if !strings.Contains(got, "   "+name+";") || !strings.Contains(got, "Open Hdr Shar") {
			t.Errorf("INSTALL LIST SYS$SHARE:%s:\n%s", name, got)
		}
	}
}
