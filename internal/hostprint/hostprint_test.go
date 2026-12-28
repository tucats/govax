package hostprint

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/hostowner"
)

// settingsOf is a Settings over a map, as a test's configuration.
func settingsOf(m map[string]string) Settings {
	return func(key string) string { return m[key] }
}

// TestKeys: the default keys and each unit's, 27 in all.
func TestKeys(t *testing.T) {
	t.Parallel()

	keys := Keys()
	if len(keys) != (Units+1)*3 {
		t.Fatalf("%d keys, want %d", len(keys), (Units+1)*3)
	}

	for _, want := range []string{"vax.printer.default.queue", "vax.printer.default.command",
		"vax.printer.default.banner", "vax.printer.lpa0.command", "vax.printer.lpa7.banner"} {
		if !slices.Contains(keys, want) {
			t.Errorf("no key %s", want)
		}
	}
}

// TestUnit: a printer's device name, in its forms; anything else isn't
// one.
func TestUnit(t *testing.T) {
	t.Parallel()

	for name, want := range map[string]int{"LPA0": 0, "lpa3": 3, "_LPA7:": 7, "LPA5:": 5} {
		if got, ok := Unit(name); !ok || got != want {
			t.Errorf("Unit(%q) = %d, %v; want %d", name, got, ok, want)
		}
	}

	for _, name := range []string{"LPA8", "LPA", "LPB0", "DUA0", "LPA10", ""} {
		if _, ok := Unit(name); ok {
			t.Errorf("Unit(%q) is a printer", name)
		}
	}
}

// TestResolve: each setting is the unit's own key, else the default key,
// else the platform's default; blanks are not set.
func TestResolve(t *testing.T) {
	t.Parallel()

	get := settingsOf(map[string]string{
		"vax.printer.default.command": "lpr -P office %FILE%",
		"vax.printer.default.banner":  "Our VAX",
		"vax.printer.default.queue":   "/var/spool/govax",
		"vax.printer.lpa1.command":    "lpr -P lab %FILE%",
		"vax.printer.lpa1.queue":      "   ",
		"vax.printer.lpa2.banner":     "Lab printer",
	})

	cases := []struct {
		device, command, banner, dir string
	}{
		{"LPA0", "lpr -P office %FILE%", "Our VAX", "/var/spool/govax"},
		{"LPA1:", "lpr -P lab %FILE%", "Our VAX", "/var/spool/govax"},
		{"_LPA2:", "lpr -P office %FILE%", "Lab printer", "/var/spool/govax"},
	}

	for _, c := range cases {
		p, err := resolve(c.device, get, Place{}, "linux")
		if err != nil {
			t.Fatal(err)
		}

		if p.Command != c.command || p.Banner != c.banner || p.Directory != c.dir {
			t.Errorf("%s: %+v, want command %q, banner %q, directory %q", c.device, p, c.command, c.banner, c.dir)
		}
	}

	if _, err := resolve("DUA0", get, Place{}, "linux"); err == nil {
		t.Error("DUA0 resolved as a printer")
	}
}

// TestResolveDefaults: with no keys and no profile, the platform's
// command, no banner, and govax-lpaN-queue in the temporary directory.
func TestResolveDefaults(t *testing.T) {
	t.Parallel()

	for goos, command := range map[string]string{
		"darwin":  "lp %FILE%",
		"linux":   "lp %FILE%",
		"windows": `Get-Content -Path "%FILE%" | Out-Printer`,
	} {
		p, err := resolve("LPA3", nil, Place{}, goos)
		if err != nil {
			t.Fatal(err)
		}

		dir := filepath.Join(os.TempDir(), "govax-lpa3-queue")
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}

		if p.Device != "LPA3" || p.Command != command || p.Banner != "" || p.Directory != dir || p.GOOS != goos {
			t.Errorf("%s: %+v, want command %q in %s", goos, p, command, dir)
		}
	}
}

// TestResolveDirectory: with no root, a relative queue directory is from
// the working directory, and a leading ~/ is the home directory.
func TestResolveDirectory(t *testing.T) {
	t.Parallel()

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}

	for dir, want := range map[string]string{
		"spool/lpa0":    filepath.Join(wd, "spool", "lpa0"),
		"~/govax/spool": filepath.Join(home, "govax", "spool"),
	} {
		p, err := resolve("LPA0", settingsOf(map[string]string{"vax.printer.lpa0.queue": dir}), Place{}, "linux")
		if err != nil {
			t.Fatal(err)
		}

		if p.Directory != want {
			t.Errorf("%q: %s, want %s", dir, p.Directory, want)
		}
	}
}

// TestResolvePlace: a profile's default queue directory carries its
// name, and a relative directory is from its root.
func TestResolvePlace(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "test_root")
	place := Place{Root: root, Profile: "test"}

	p, err := resolve("LPA2", nil, place, "linux")
	if err != nil {
		t.Fatal(err)
	}

	want, _ := filepath.Abs(filepath.Join(os.TempDir(), "govax-test-lpa2-queue"))
	if p.Directory != want {
		t.Errorf("default: %s, want %s", p.Directory, want)
	}

	p, err = resolve("LPA0", settingsOf(map[string]string{"vax.printer.lpa0.queue": "spool/lpa0"}), place, "linux")
	if err != nil {
		t.Fatal(err)
	}

	if want := filepath.Join(root, "spool", "lpa0"); p.Directory != want {
		t.Errorf("relative: %s, want %s", p.Directory, want)
	}
}

// TestConfigured: a unit's own keys make it exist; the default keys
// don't.
func TestConfigured(t *testing.T) {
	t.Parallel()

	get := settingsOf(map[string]string{
		"vax.printer.default.command": "lp %FILE%",
		"vax.printer.lpa2.banner":     "Lab",
		"vax.printer.lpa4.queue":      "  ",
	})

	for unit := range Units {
		if got, want := Configured(unit, get), unit == 2; got != want {
			t.Errorf("unit %d: configured %v, want %v", unit, got, want)
		}
	}
}

// TestHostFileName: the queue's name, a hyphen, the file's name and type,
// with "$" and anything else a host might take amiss made "_".
func TestHostFileName(t *testing.T) {
	t.Parallel()

	cases := []struct {
		prefix, name, typ string
		n                 int
		want              string
	}{
		{"SYS$PRINT", "MYJOB", ".LOG", 1, "SYS_PRINT-MYJOB.LOG"},
		{"SYS$PRINT", "MYJOB", "LOG", 1, "SYS_PRINT-MYJOB.LOG"},
		{"SYS$PRINT", "MYJOB", ".LOG", 2, "SYS_PRINT-MYJOB_2.LOG"},
		{"LPA0", "NOTES", ".TXT", 1, "LPA0-NOTES.TXT"},
		{"PRT_A", "A$B-C", ".", 1, "PRT_A-A_B-C"},
		{"PRT_A", "README", "", 3, "PRT_A-README_3"},
		{"Q", "x y'z\"$`", ".T;1", 1, "Q-x_y_z___.T_1"},
	}

	for _, c := range cases {
		if got := hostFileName(c.prefix, c.name, c.typ, c.n); got != c.want {
			t.Errorf("%q %q %q #%d: %q, want %q", c.prefix, c.name, c.typ, c.n, got, c.want)
		}
	}
}

// TestCreate: the queue directory made, readable only by its owner; each
// file new, and a name already there numbered _2, _3.
func TestCreate(t *testing.T) {
	t.Parallel()

	p := Printer{Device: "LPA0", Directory: filepath.Join(t.TempDir(), "spool", "lpa0")}

	var paths []string

	for range 3 {
		f, path, err := p.Create("SYS$PRINT", "MYJOB", ".LOG")
		if err != nil {
			t.Fatal(err)
		}

		if _, err := f.WriteString("text\n"); err != nil {
			t.Fatal(err)
		}

		f.Close()

		paths = append(paths, filepath.Base(path))
	}

	if want := []string{"SYS_PRINT-MYJOB.LOG", "SYS_PRINT-MYJOB_2.LOG", "SYS_PRINT-MYJOB_3.LOG"}; !slices.Equal(paths, want) {
		t.Errorf("files %q, want %q", paths, want)
	}

	if runtime.GOOS == "windows" {
		return
	}

	info, err := os.Stat(p.Directory)
	if err != nil {
		t.Fatal(err)
	}

	if mode := info.Mode().Perm(); mode != 0o700 {
		t.Errorf("directory mode %o, want 700", mode)
	}

	info, err = os.Stat(filepath.Join(p.Directory, paths[0]))
	if err != nil {
		t.Fatal(err)
	}

	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("file mode %o, want 600", mode)
	}
}

// TestCommandFor: %FILE% in any case, quoted for the shell where it
// stands, or appended when the command lacks it.
func TestCommandFor(t *testing.T) {
	t.Parallel()

	const (
		plain = "/tmp/govax-lpa0-queue/SYS_PRINT-MYJOB.LOG"
		odd   = `/tmp/it's "a" $dir/` + "`x`" + `\SYS_PRINT-MYJOB.LOG`
		win   = `C:\Users\Me\AppData\Local\Temp\govax-lpa0-queue\SYS_PRINT-MYJOB.LOG`
		winOd = `C:\Pat's $q\SYS_PRINT-MYJOB.LOG`
	)

	cases := []struct {
		goos, command, path, want string
	}{
		{"linux", "lp %FILE%", plain, "lp '" + plain + "'"},
		{"darwin", "lp -d office %file% && echo done", plain, "lp -d office '" + plain + "' && echo done"},
		{"linux", "lpr", plain, "lpr '" + plain + "'"},
		{"linux", "cp %FILE% %FILE%.bak", plain, "cp '" + plain + "' '" + plain + "'.bak"},
		{"linux", "lp %FILE%", odd, `lp '/tmp/it'\''s "a" $dir/` + "`x`" + `\SYS_PRINT-MYJOB.LOG'`},
		{"linux", `lp "%FILE%"`, odd, `lp "/tmp/it's \"a\" \$dir/` + "\\`x\\`" + `\\SYS_PRINT-MYJOB.LOG"`},
		{"linux", `lp '%FILE%'`, odd, `lp '/tmp/it'\''s "a" $dir/` + "`x`" + `\SYS_PRINT-MYJOB.LOG'`},
		// An escaped quote isn't a quote: %FILE% after it is bare.
		{"linux", `echo \" %FILE%`, plain, `echo \" '` + plain + `'`},
		{"windows", `Get-Content -Path "%FILE%" | Out-Printer`, win, `Get-Content -Path "` + win + `" | Out-Printer`},
		{"windows", `Get-Content -Path "%FILE%" | Out-Printer`, winOd, "Get-Content -Path \"C:\\Pat's `$q\\SYS_PRINT-MYJOB.LOG\" | Out-Printer"},
		{"windows", `Start-Process -Verb Print %FILE%`, winOd, `Start-Process -Verb Print 'C:\Pat''s $q\SYS_PRINT-MYJOB.LOG'`},
		{"windows", `Out-Printer`, win, `Out-Printer '` + win + `'`},
	}

	for _, c := range cases {
		p := Printer{Command: c.command, GOOS: c.goos}
		if got := p.CommandFor(c.path); got != c.want {
			t.Errorf("%s %q:\n got %s\nwant %s", c.goos, c.command, got, c.want)
		}
	}
}

// TestRecorder: each command recorded, and ended as told, then with
// success; Print deletes the file only after a success.
func TestRecorder(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	p := Printer{Device: "LPA0", Directory: dir, Command: "lp %FILE%", GOOS: "linux"}
	r := &Recorder{Results: []Result{{Started: true, Status: 1, ErrorLine: "lp: no default destination"}}}

	var paths []string

	for range 2 {
		f, path, err := p.Create("SYS$PRINT", "MYJOB", ".LOG")
		if err != nil {
			t.Fatal(err)
		}

		f.Close()

		paths = append(paths, path)
	}

	failed := p.Print(context.Background(), r, paths[0])
	printed := p.Print(context.Background(), r, paths[1])

	if failed.Succeeded() || failed.Removed || failed.ErrorLine != "lp: no default destination" {
		t.Errorf("the first: %+v", failed)
	}

	if !printed.Succeeded() || !printed.Removed {
		t.Errorf("the second: %+v", printed)
	}

	if _, err := os.Stat(paths[0]); err != nil {
		t.Errorf("the failed file is gone: %v", err)
	}

	if _, err := os.Stat(paths[1]); err == nil {
		t.Error("the printed file is still there")
	}

	runs := r.Commands()
	if len(runs) != 2 || runs[0].Command != "lp '"+paths[0]+"'" || runs[1].Dir != dir || runs[1].GOOS != "linux" {
		t.Errorf("runs %+v", runs)
	}
}

// oddDirectory is a test directory whose name has a space, both quotes,
// a "$", and a backquote: a shell would take each amiss if the path
// weren't quoted.
func oddDirectory(t *testing.T) string {
	t.Helper()

	name := `it's "a" $HOME ` + "`x`"
	if runtime.GOOS == "windows" {
		name = `it's $HOME` // Windows file names can hold neither " nor `
	}

	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	return dir
}

// copyCommand is a command that copies the file into dir, as a test's
// "printer" (Decision 15): cp, or on Windows Copy-Item. quote says how
// the command writes %FILE%: bare, in double quotes, or in single quotes.
func copyCommand(dir, quote string) string {
	target := strings.ReplaceAll(dir, "'", `'\''`)
	if runtime.GOOS == "windows" {
		target = strings.ReplaceAll(dir, "'", "''")

		return "Copy-Item -Path " + quote + "%FILE%" + quote + " -Destination '" + target + "'"
	}

	return "cp " + quote + "%FILE%" + quote + " '" + target + "'"
}

// TestShellRunner runs real commands on the host's shell: each form of
// %FILE% reaches the file in an oddly named queue directory, and the file
// is deleted after; a failure keeps the file, with its status and first
// error line.
func TestShellRunner(t *testing.T) {
	t.Parallel()

	queue := oddDirectory(t)
	out := t.TempDir()

	for i, quote := range []string{"", `"`, "'"} {
		p := Printer{Device: "LPA0", Directory: queue, Command: copyCommand(out, quote), GOOS: runtime.GOOS}

		f, path, err := p.Create("SYS$PRINT", "JOB", ".LOG")
		if err != nil {
			t.Fatal(err)
		}

		if _, err := f.WriteString("printed\n"); err != nil {
			t.Fatal(err)
		}

		f.Close()

		res := p.Print(context.Background(), ShellRunner{}, path)
		if !res.Succeeded() || !res.Removed {
			t.Fatalf("quote %q: %+v, command %s", quote, res, p.CommandFor(path))
		}

		data, err := os.ReadFile(filepath.Join(out, filepath.Base(path)))
		if err != nil || string(data) != "printed\n" {
			t.Errorf("quote %q (%d): copied %q, %v", quote, i, data, err)
		}
	}

	command := "echo 'lp: no such printer' >&2; exit 3"
	if runtime.GOOS == "windows" {
		command = "[Console]::Error.WriteLine('lp: no such printer'); exit 3"
	}

	p := Printer{Device: "LPA0", Directory: queue, Command: command + " #%FILE%", GOOS: runtime.GOOS}

	f, path, err := p.Create("SYS$PRINT", "FAIL", ".LOG")
	if err != nil {
		t.Fatal(err)
	}

	f.Close()

	res := p.Print(context.Background(), ShellRunner{}, path)
	if res.Succeeded() || !res.Started || res.Status != 3 || res.ErrorLine != "lp: no such printer" || res.Removed {
		t.Errorf("a failing command: %+v", res)
	}

	if _, err := os.Stat(path); err != nil {
		t.Errorf("the failed file is gone: %v", err)
	}
}

// TestShellRunnerCanceled: a command still running when its context is
// canceled is killed, with what it started, and reported canceled.
func TestShellRunnerCanceled(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell only")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	res := ShellRunner{}.Run(ctx, runtime.GOOS, t.TempDir(), "sleep 30; echo late")

	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("took %v", elapsed)
	}

	if res.Succeeded() || !res.Canceled || res.Status != 128+9 {
		t.Errorf("canceled: %+v", res)
	}
}

// TestQueueOwner: a queue directory that belongs to another host account
// holds no print file (docs/SECURITY.md, finding S6-6). A printer's
// default directory has a known name in the host's temporary directory,
// which any account may make first. The test's own directory is its own,
// and another's when the question is asked as the next user id. A link
// to a directory is judged by the directory.
func TestQueueOwner(t *testing.T) {
	t.Parallel()

	user, known := hostowner.User()
	if !known {
		t.Skip("this host has no user ids")
	}

	dir := filepath.Join(t.TempDir(), "queue")
	p := Printer{Device: "LPA0", Directory: dir}

	f, path, err := p.Create("LPA0", "REPORT", "LIS")
	if err != nil {
		t.Fatalf("a queue directory of the test's own: %v", err)
	}

	_ = f.Close()

	if err := queueOwnedBy(dir, user); err != nil {
		t.Errorf("as its owner: %v", err)
	}

	if err := queueOwnedBy(dir, user+1); !errors.Is(err, ErrQueueOwner) {
		t.Errorf("as another account: %v, want ErrQueueOwner", err)
	}

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}

	if err := queueOwnedBy(link, user); err != nil {
		t.Errorf("a link to the test's own directory: %v", err)
	}

	if err := queueOwnedBy(link, user+1); !errors.Is(err, ErrQueueOwner) {
		t.Errorf("a link, as another account: %v, want ErrQueueOwner", err)
	}

	if _, err := os.Stat(path); err != nil {
		t.Errorf("the print file: %v", err)
	}
}
