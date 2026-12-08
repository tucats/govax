package dclshell

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tucats/govax/internal/corevms"
)

// runSystemImage is MCR image [text], and a foreign command (a symbol
// whose value is "$image"): it runs the image with text as what
// LIB$GET_FOREIGN returns (runForeign), but the image's name is parsed
// with the default file specification SYS$SYSTEM:.EXE
// (rms.SystemImageDefault), as VMS's DCL parses both. "MCR SYSGEN", or
// SG :== $SYSGEN then SG, runs SYS$SYSTEM:SYSGEN.EXE, not a SYSGEN.EXE in
// the default directory; a name with its own device and directory ("MCR
// DUA1:[TOM]FOO") keeps them, and SYS$SYSTEM fills in only what the name
// leaves out. When the file isn't there, DCL names the image as typed and
// the file it looked for in SYS$SYSTEM (VMS 7.3: testdata/mp/probe5,
// step 9):
//
//	%DCL-W-ACTIMAGE, error activating image P5INFO
//	-CLI-E-IMAGEFNF, image file not found SIMVAX$DUA0:[SYS0.SYSCOMMON.][SYSEXE]P5INFO.EXE;
//
// A host path, and any name when there is no SYS$SYSTEM (govax with no
// system volume), runs as RUN would run it, there being no system
// directory to look in (a govax choice). LIB$RUN_PROGRAM's image, whose
// only default is the type .EXE, goes to runForeign directly.
func (c *Interpreter) runSystemImage(image, text string) error {
	spec := strings.Trim(strings.TrimSpace(image), `"`)

	// MCR AUTHORIZE is govax's AUTHORIZE, in Go (authorize.go), which
	// runForeign recognizes by the bare name.
	if spec == "" || builtinUtility(spec, true) {
		return c.runForeign(spec, text)
	}

	env := c.currentEnvironment()
	if env == nil || env.Session == nil {
		return c.runForeign(spec, text)
	}

	s := env.Session
	if s.HostPath(spec) || !s.SystemDirectoryDefined() {
		return c.runForeign(spec, text)
	}

	loc, physical, err := s.FindSystemImage(spec)
	if err == nil {
		return c.runForeign(loc.Name, text)
	}

	// No such file: the activation fails as RUN's does, without running
	// anything, but the command is still one that runs an image, so a
	// procedure's next line isn't its data.
	if err := c.leaveControlY(false); err != nil {
		return err
	}

	c.imageRan = true

	fmt.Fprintf(c.Out, "%%DCL-W-ACTIMAGE, error activating image %s\n", strings.ToUpper(spec))
	fmt.Fprintf(c.Out, "-CLI-E-IMAGEFNF, image file not found %s\n", physical)

	status := cliStatusImageFNF | stsInhibitMsg
	c.SetCommandStatus(status, nil)

	return c.statusFailure(status)
}

// imageThere reports whether the image a command's table names
// (Entry.Image) can be found, by runSystemImage's rules: in SYS$SYSTEM,
// with SYS$SYSTEM:.EXE's defaults, or, for a host path, as a host file
// (its own name, or the name with .EXE when it has no type). With no
// SYS$SYSTEM (govax with no system volume) a name that isn't a host path
// finds nothing. govax's own utilities run in Go (MCR AUTHORIZE) are
// always there.
//
// The dispatcher asks only about a command that has a Go handler bound to
// it as well as an image: the image runs when it is there, the handler
// when it isn't (docs/planning/PHASE-154 - native TYPE.md, D.1).
func (c *Interpreter) imageThere(image string) bool {
	spec := strings.Trim(strings.TrimSpace(image), `"`)
	if spec == "" {
		return false
	}

	if builtinUtility(spec, true) {
		return true
	}

	env := c.currentEnvironment()
	if env == nil || env.Session == nil {
		return false
	}

	s := env.Session
	if s.HostPath(spec) {
		return hostImageThere(spec)
	}

	if !s.SystemDirectoryDefined() {
		return false
	}

	_, _, err := s.FindSystemImage(spec)

	return err == nil
}

// hostFile reports whether name, a command's file parameter, is a host
// file by RMS's rules for where a name refers to (rms.Session.Side): a
// host path, or a name when the default directory is on the host. A name
// that refers nowhere (a device not mounted) isn't one: the image says
// what is wrong with it.
func (c *Interpreter) hostFile(name string) bool {
	env := c.currentEnvironment()
	if env == nil || env.Session == nil {
		return false
	}

	loc, err := env.Session.Side(name, false)

	return err == nil && loc.Host
}

// hostImageThere reports whether the host file path is there, as it is
// or, when it has no type, with .EXE (or .exe, for a host whose file
// names have case) added.
func hostImageThere(path string) bool {
	candidates := []string{path}
	if filepath.Ext(path) == "" {
		candidates = append(candidates, path+".EXE", path+".exe")
	}

	for _, name := range candidates {
		if info, err := os.Stat(name); err == nil && !info.IsDir() {
			return true
		}
	}

	return false
}

// currentEnvironment is the process this DCL runs in: a subprocess's,
// or process 1's.
func (c *Interpreter) currentEnvironment() *corevms.Environment {
	if cli := c.subCLI; cli != nil {
		return cli.env
	}

	return c.RTL
}
