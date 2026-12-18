package corevms

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestNoUncheckedDeviceAccess: every check of a device's profile goes
// through deviceAccess or observeDevice, which raise its alarm
// (devalarm.go; docs/planning/PHASE-192 - device security.md, Decision
// 9), as rms's TestNoUncheckedAccess holds RMS to its checked layer. A
// function that both reaches a device's profile (a deviceObject, or a
// device's Security field) and checks a profile itself (security.Check,
// mayAny, uicAccess, ...) must be named in checkedDevices with the
// reason; checkDevice, which decides for the alarm, is called only by
// the two.
func TestNoUncheckedDeviceAccess(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}

	sort.Strings(files)

	found := map[string]bool{}

	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}

		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}

		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}

			key := name + ":" + fd.Name.Name
			touches, checks, decides := deviceProfileUse(fd)

			if decides && fd.Name.Name != "deviceAccess" && fd.Name.Name != "observeDevice" {
				t.Errorf("%s calls checkDevice: only deviceAccess and observeDevice may", key)
			}

			if !touches || !checks {
				continue
			}

			found[key] = true

			if _, ok := checkedDevices[key]; !ok {
				t.Errorf("%s checks a device's profile itself: ask deviceAccess, or name it in checkedDevices with the reason", key)
			}
		}
	}

	for key := range checkedDevices {
		if !found[key] {
			t.Errorf("%s is in checkedDevices but checks no device: remove it", key)
		}
	}
}

// checkedDevices are the functions that reach a device's profile and
// check a profile themselves, each with the reason it needs no alarm.
var checkedDevices = map[string]string{}

// profileChecks are the calls that check a profile.
var profileChecks = map[string]bool{
	"Check": true, "CheckQueue": true, "Evaluate": true, "mayAny": true,
	"uicAccess": true, "uicDecision": true,
}

// deviceProfileUse reports whether fd reaches a device's profile (names
// deviceObject, or selects a Security field), checks a profile, and
// calls checkDevice.
func deviceProfileUse(fd *ast.FuncDecl) (touches, checks, decides bool) {
	ast.Inspect(fd, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Ident:
			if x.Name == "deviceObject" {
				touches = true
			}
		case *ast.SelectorExpr:
			if x.Sel.Name == "Security" {
				touches = true
			}
		case *ast.CallExpr:
			var callee string

			switch f := x.Fun.(type) {
			case *ast.Ident:
				callee = f.Name
			case *ast.SelectorExpr:
				callee = f.Sel.Name
			}

			checks = checks || profileChecks[callee]
			decides = decides || callee == "checkDevice"
		}

		return true
	})

	return touches, checks, decides
}
