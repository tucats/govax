package corevms

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoUncheckedHostAccess holds govax to Decision 8 of
// docs/planning/PHASE-97 - host file access.md: with vax.sysprv.host on,
// only a process holding SYSPRV may use a host file, so every place that
// opens, creates, or runs one on the host must either ask the gate
// (rms.Session.Locate and LocateOutput, Session.MayUseHost,
// Environment.HostAllowed or HostCommandAllowed) or be given a location
// that something which asked has already placed, or be one of the files
// govax reaches for itself (the plan's A.4: configuration, the command
// line, the directories the configuration names).
//
// It scans every package under internal, as rms's TestNoUncheckedAccess
// scans RMS, and fails on a function making one of hostOpenCalls that
// hostAccessReasons doesn't name, and on a name there that no longer
// makes one, so the list stays the truth. Build tools (package main, run
// by go generate, never by govax) aren't scanned.
func TestNoUncheckedHostAccess(t *testing.T) {
	found := map[string]bool{}

	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		rel := filepath.ToSlash(strings.TrimPrefix(path, ".."+string(filepath.Separator)))

		for _, fn := range hostOpeners(t, path) {
			key := rel + ":" + fn
			found[key] = true

			if _, ok := hostAccessReasons[key]; !ok {
				t.Errorf("%s reaches a host file unchecked: ask the gate first (rms.Session.MayUseHost, corevms.Environment.HostAllowed), or name it in hostAccessReasons with the reason", key)
			}
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for key := range hostAccessReasons {
		if !found[key] {
			t.Errorf("%s is in hostAccessReasons but makes none of the calls: remove it", key)
		}
	}
}

// hostOpenCalls are the calls that open, create, or run something on the
// host, by package and function name.
var hostOpenCalls = map[string]map[string]bool{
	"os":   {"Open": true, "OpenFile": true, "Create": true, "ReadFile": true, "WriteFile": true},
	"exec": {"Command": true, "CommandContext": true},
}

// hostOpeners are the functions in the Go file path ("Type.Method" for a
// method) that make one of hostOpenCalls; none for a package main.
func hostOpeners(t *testing.T, path string) []string {
	t.Helper()

	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}

	if file.Name.Name == "main" {
		return nil
	}

	var openers []string

	for _, decl := range file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}

		makesCall := false

		ast.Inspect(fd, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}

			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}

			if pkg, ok := sel.X.(*ast.Ident); ok && hostOpenCalls[pkg.Name][sel.Sel.Name] {
				makesCall = true
			}

			return true
		})

		if makesCall {
			openers = append(openers, funcName(fd))
		}
	}

	return openers
}

// funcName is a function's name, or a method's as Type.Method.
func funcName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return fd.Name.Name
	}

	typ := fd.Recv.List[0].Type
	if star, ok := typ.(*ast.StarExpr); ok {
		typ = star.X
	}

	if id, ok := typ.(*ast.Ident); ok {
		return id.Name + "." + fd.Name.Name
	}

	return fd.Name.Name
}

// hostAccessReasons are the functions allowed to open host files, each
// with why it may. "Placed" means its caller passes a location that
// rms.Session.Locate or LocateOutput gave, which asked the gate.
var hostAccessReasons = map[string]string{
	// Asking the gate itself.
	"machine/rom.go:Machine.SaveROM":              "asks mayCreateHostFile first",
	"machine/rom.go:Machine.SaveNVRAM":            "asks mayCreateHostFile first",
	"dclshell/spawnhost.go:Interpreter.spawnHost": "asks HostCommandAllowed first",
	"hfs/file.go:Context.Open":                    "asks the context's MayUse first (HostAllowed, for HFS$OPEN and EXE$OPEN); RMS opens only names Locate placed, having asked the gate",
	"hfs/file.go:CreateTemp":                      "beside a file Context.Open asked the gate for",

	// Placed by Locate or LocateOutput (subtask 3's audit).
	"dclshell/spawnhost.go:Interpreter.hostInput":  "SPAWN/HOST's /INPUT, placed by Locate",
	"dclshell/spawnhost.go:Interpreter.hostOutput": "SPAWN/HOST's /OUTPUT, placed by LocateOutput",
	"machine/imagesource.go:openHostImage":         "RUN's image, placed by Locate; a shareable image from the locator's configured directories",

	// govax's own files (the plan's A.4, and the review's answers 3 and 4).
	"dcl/define.go:LoadGrammarFile":              "the grammars, named by the command line",
	"dclcmd/hostprogram.go:HostCommand":          "the host editor (vax.editor.command, the review, 3) and SPAWN/HOST's program, each asked of the gate by its caller",
	"dclcmd/edit.go:writeScratch":                "the editor's scratch copy, vax.editor.scratch",
	"dclcmd/edit.go:readScratch":                 "the editor's scratch copy, vax.editor.scratch",
	"dclcmd/syslib.go:Context.readLibraryFile":   "vax.library's STARLET.MLB, IMAGELIB.OLB, STARLET.OLB",
	"dclcmd/sysstamp.go:stampCurrent":            "the system volume's refresh stamp beside its container, the configuration's, read at the start before anyone logs in",
	"dclcmd/sysstamp.go:SystemStamp.Finish":      "the system volume's refresh stamp beside its container, written as the session ends",
	"hostdiag/log.go:Log.Write":                  "the host log in the profile's root, written for the operator only (Phase 207)",
	"hostlock/open_other.go:openFile":            "a file opened to be locked, nothing read or written: a container, or a lock file beside the system's own files",
	"hostlock/holders.go:writeRecord":            "govax's record of a lock it holds, in the profile directory's holders (Phase 207)",
	"hostlock/holders.go:Holders":                "the records of who holds a lock, for the operator only (Phase 207); the locked file is opened for its identity alone",
	"hostlock/holders.go:readRecord":             "a record of who holds a lock, for the operator only (Phase 207)",
	"respath/respath.go:Resolver.search":         "--path directories; callers ask MayUseHost for the current directory (ReadConfigured)",
	"rms/pagefile.go:openHostPageFile":           "the page file, vax.sysgen.paging.file",
	"rms/attach_unix.go:openContainerFile":       "a container put in a drive (Phase 191): its attacher asks first, SYSMAN's CONTAINER ATTACH and MOUNT/CONTAINER OPER and the gate or containers.json; the command line's and configuration's are the host user's",
	"containerlist/containerlist.go:Load":        "the administrator's containers.json in the profile's root (Phase 191): read, never written, for the names an operator may attach",
	"vault/reel.go:FirstFile":                    "a reel in the vault's directory, the host user's configuration (Phase 204, Decision 2), read for its labels; the path made from a checked username and label",
	"rms/attach_other.go:openContainerFile":      "the same, where there is no O_NONBLOCK",
	"rms/initialize.go:createOwnerOnly":          "a new container's file, made owner-only before ods2 writes it: INITIALIZE/CONTAINER asks hostCommandPrivilege first; the system and default volumes are the configuration's, an exchange a probe run's",
	"tapehost/tapehost.go:readable":              "govax tape's reels and files (Phase 203), named on the host user's own command line; no VAX process reaches tapehost",
	"buildver/buildver.go:CurrentFrom":           "build tooling (Phase 195): the repository's cmd/govax/tools/buildver.txt, read by the generators go generate runs; govax calls only buildver's names",
	"buildver/buildver.go:generate":              "build tooling (Phase 195): a committed image beside its sources, written by a generator go generate runs; govax calls only buildver's names",
	"multitest/multitest.go:System.WriteFile":    "test support: a test's own file in its TempDir",
	"multitest/script.go:CompareCapture":         "test support: a test's expected capture in testdata",
	"multitest/script.go:System.startScriptWith": "test support: the live capture that GOVAX_LIVE_CAPTURE names, for the developer running the test",
	"termscript/include.go:HostIncluder":         "a script's INCLUDEs: host files the person running govax names, read before anything boots",
	"termscript/typefile.go:HostFile":            "a script's TYPE FILE: a host file the person running govax names, read before anything boots",
	"multitest/script.go:System.RunScriptFile":   "test support: a script in testdata, read as --script reads one",
	"multitest/probe.go:System.runProbe":         "test support: a probe file in testdata or a TempDir, read as govax probe reads one, and its fetched files looked for",
	"termscript/receive.go:Session.receiveOne":   "a probe's RECEIVE FILE: a fetched file written where the probe file says, as govax probe's operator asked",
	"termscript/record.go:ReadRecord":            "a probe's record, a ttprobe log or a capture, read by a Go test or a developer's tool, never by a VAX program",
	"termscript/reels.go:Probe.MakeReels":        "a probe's TAPEs: the run's own reels made beside its exchange, before anything boots, by govax probe or a test",
	"termscript/reels.go:copyReel":               "a probe's TAPEs: a fixture or a fetched reel copied, as govax probe's operator's probe file says",
	"termscript/reels.go:writeReel":              "a probe's TAPEs: a reel's copy written where the probe file says, by govax probe or a test",
	"termscript/reels.go:makeDisk":               "a probe's DISKs: the run's own disks made beside its exchange, before anything boots, by govax probe or a test",
	"corevms/modecensus.go:newModeCensus":        "a developer's census of mode reads (Phase 210): the file that GOVAX_MODE_CENSUS names, the host user's own, appended to while tests run; no VAX program names it",
	"jobqueue/file.go:Load":                      "the queue database, vax.queue.file",
	"jobqueue/file.go:LockManager":               "the queue manager's lock beside the queue database",
	"uaf/file.go:Load":                           "the authorization file, vax.authorization.file",
	"sshline/hostkey.go:LoadHostKey":             "the SSH host key, vax.multiuser.hostkey",
	"sshline/hostkey.go:makeHostKey":             "the SSH host key, vax.multiuser.hostkey",
	"webline/certificate.go:readCertificate":     "the web server's certificate and key, vax.web.certificate and vax.web.key, or govax's own in the root",
	"hostpty/hostpty.go:Start":                   "a host program's pseudo-terminal, for EDIT at an SSH terminal (Phase 147, Decision 10); the program asked of the gate by its caller",
	"hostpty/pty_darwin.go:Open":                 "a pseudo-terminal's master, /dev/ptmx",
	"hostpty/pty_linux.go:Open":                  "a pseudo-terminal's master, /dev/ptmx",
	"hostprint/names.go:Printer.Create":          "a printer's queue directory's file, vax.printer.*.queue: its name govax's own, never a user's text (Phase 161, Decision 6)",
	"hostprint/run.go:ShellRunner.Run":           "a printer's command, vax.printer.*.command, which only the operator configures (Phase 161, Decision 5)",

	// Test support, which nothing in a govax build imports.
	"testproc/testproc.go:Isolate":                 "tests only: runs the test binary again as a child process",
	"testproc/testproc.go:Shared":                  "tests only: a result shared by a go test run's processes",
	"multitest/milestone.go:System.SetUpMilestone": "tests only: the milestone's programs, from testdata/mu151/milestone",
	"anldisk/damage/damage.go:Open":                "tests and probe generators only: a scratch container a test made, to damage (Phase 163)",
	"browsertest/chrome.go:StartChrome":            "tests and tools/look only: Chrome, run with a scratch profile (Phase 182)",
	"browsertest/chrome.go:Chrome.devToolsPort":    "tests and tools/look only: the DevToolsActivePort file in Chrome's scratch profile",
	"browsertest/chrome.go:Chrome.output":          "tests and tools/look only: Chrome's output, in a scratch file of the harness's",
	"browsertest/safari.go:StartSafari":            "tests and tools/look only: macOS's safaridriver",
	"browsertest/safarilock_unix.go:lockSafari":    "tests and tools/look only: the lock file that keeps Safari's automation sessions one at a time",
}
