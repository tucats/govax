package vault

import (
	"errors"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/ansilabel"
	"github.com/tucats/govax/internal/tapeimage"
)

// TestLeaf holds the package to its imports: of govax's packages, only
// the leaves that read a reel.
func TestLeaf(t *testing.T) {
	t.Parallel()

	allowed := map[string]bool{
		"github.com/tucats/govax/internal/ansilabel": true,
		"github.com/tucats/govax/internal/tapeimage": true,
	}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}

	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}

		f, err := parser.ParseFile(token.NewFileSet(), e.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}

		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if strings.HasPrefix(p, "github.com/tucats/govax/") && !allowed[p] {
				t.Errorf("%s imports %s", e.Name(), p)
			}
		}
	}
}

func TestNames(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		label string
		kind  Kind
		want  bool
	}{
		{"VBG035", Reel, true},
		{"ABN_", Reel, true},
		{"A$-_9", Reel, true},
		{"TOOLONG", Reel, false},
		{"TOOLONG", Disk, true},
		{"TWELVECHARSX", Disk, true},
		{"THIRTEENCHARS", Disk, false},
		{"", Reel, false},
		{"lower", Reel, false},
		{"A/B", Reel, false},
		{"..", Reel, false},
		{"A B", Reel, false},
		{"A:B", Reel, false},
		{"A*", Reel, false},
	} {
		if got := ValidLabel(c.label, c.kind); got != c.want {
			t.Errorf("ValidLabel(%q, %v) = %v, want %v", c.label, c.kind, got, c.want)
		}
	}

	for _, c := range []struct {
		user string
		want bool
	}{
		{"SYSTEM", true},
		{"SYS_ADMIN", true},
		{"TWELVECHARSX", true},
		{"THIRTEENCHARS", false},
		{"", false},
		{"..", false},
		{"A/B", false},
	} {
		if got := ValidUser(c.user); got != c.want {
			t.Errorf("ValidUser(%q) = %v, want %v", c.user, got, c.want)
		}
	}
}

// TestPathStaysInside: a name the vault serves gives a path inside the
// vault's directory, in the user's subdirectory; any other is refused.
func TestPathStaysInside(t *testing.T) {
	t.Parallel()

	v := New(t.TempDir())

	p, err := v.Path("system", "vbg035", Reel)
	if err != nil {
		t.Fatal(err)
	}

	if want := filepath.Join(v.Root(), "SYSTEM", "VBG035.TAP"); p != want {
		t.Errorf("Path = %q, want %q", p, want)
	}

	var nameErr *NameError

	if _, err := v.Path("SYSTEM", "../X", Reel); !errors.As(err, &nameErr) || nameErr.What != "label" {
		t.Errorf("a label with a slash: %v", err)
	}

	if _, err := v.Path("..", "X", Reel); !errors.As(err, &nameErr) || nameErr.What != "username" {
		t.Errorf("a username of dots: %v", err)
	}
}

// FuzzPath: whatever the names, a path Path gives is the user's
// subdirectory and a file of the kind's type in it.
func FuzzPath(f *testing.F) {
	for _, s := range []string{"VBG035", "../..", "A/B", "SYSTEM", "", "\x00", "ABN_"} {
		f.Add(s, s)
	}

	root := f.TempDir()
	v := New(root)

	f.Fuzz(func(t *testing.T, user, label string) {
		for _, k := range []Kind{Reel, Disk} {
			p, err := v.Path(user, label, k)
			if err != nil {
				continue
			}

			rel, err := filepath.Rel(root, p)
			if err != nil {
				t.Fatalf("%q isn't under %q: %v", p, root, err)
			}

			parts := strings.Split(rel, string(filepath.Separator))
			if len(parts) != 2 || parts[0] != strings.ToUpper(user) || parts[1] != strings.ToUpper(label)+k.Suffix() {
				t.Fatalf("Path(%q, %q, %v) = %q", user, label, k, p)
			}
		}
	})
}

func TestFindListDelete(t *testing.T) {
	t.Parallel()

	v := New(filepath.Join(t.TempDir(), "vault"))

	if entries, err := v.List("SYSTEM"); err != nil || len(entries) != 0 {
		t.Fatalf("an empty vault lists %v, %v", entries, err)
	}

	dir, err := v.Prepare("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("the user's directory: %v, %v", info, err)
	}

	for _, name := range []string{"W52F01.TAP", "W52F02.TAP", "WORK.DSK", "notes.txt", "lower.tap", "TOOLONG.TAP"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	path, found, err := v.Find("SYSTEM", "W52F01", Reel)
	if err != nil || !found || filepath.Base(path) != "W52F01.TAP" {
		t.Errorf("Find = %q, %v, %v", path, found, err)
	}

	if _, found, _ := v.Find("SYSTEM", "W52F03", Reel); found {
		t.Error("found a reel that isn't there")
	}

	if _, found, _ := v.Find("SMITH", "W52F01", Reel); found {
		t.Error("found another user's reel")
	}

	entries, err := v.List("system")
	if err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, e := range entries {
		got = append(got, e.Label+e.Kind.Suffix())
	}

	if want := "W52F01.TAP W52F02.TAP WORK.DSK"; strings.Join(got, " ") != want {
		t.Errorf("List = %v, want %s", got, want)
	}

	if err := v.Room("SYSTEM", 3); !errors.Is(err, ErrNoRoom) {
		t.Errorf("Room at the limit = %v", err)
	}

	if err := v.Room("SYSTEM", 4); err != nil {
		t.Errorf("Room under the limit = %v", err)
	}

	if err := v.Room("SYSTEM", 0); err != nil {
		t.Errorf("Room with no limit = %v", err)
	}

	if err := v.Delete("SYSTEM", "W52F02", Reel); err != nil {
		t.Fatal(err)
	}

	if _, found, _ := v.Find("SYSTEM", "W52F02", Reel); found {
		t.Error("a deleted reel is still found")
	}

	users, err := v.Users()
	if err != nil || strings.Join(users, " ") != "SYSTEM" {
		t.Errorf("Users = %v, %v", users, err)
	}
}

// writeReel writes a reel at path: records, each a label or data, with
// "*" for a tape mark.
func writeReel(t *testing.T, path string, records ...any) {
	t.Helper()

	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}

	defer f.Close()

	tape, _, err := tapeimage.Open(f, tapeimage.Options{})
	if err != nil {
		t.Fatal(err)
	}

	for _, r := range records {
		var st tapeimage.Status

		switch r := r.(type) {
		case string:
			st, err = tape.WriteTapeMark()
		case ansilabel.Label:
			st, err = tape.WriteRecord(r.Format(), false)
		case []byte:
			st, err = tape.WriteRecord(r, false)
		}

		if err != nil || st != tapeimage.StatusOK {
			t.Fatalf("writing %v: %v, %v", r, st, err)
		}
	}
}

func TestFirstFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	vol := &ansilabel.Volume1{ID: "DY1202", Version: ansilabel.StandardVersion}
	hdr := &ansilabel.Header1{Kind: ansilabel.KindHeader, FileID: "DY1202.BCK", FileSet: "DY1202", Section: 1, Sequence: 1, Generation: 1}

	saved := filepath.Join(dir, "saved.tap")
	writeReel(t, saved, vol, hdr, "*", make([]byte, 512), "*")

	info, err := FirstFile(saved)
	if err != nil {
		t.Fatal(err)
	}

	if want := (ReelInfo{Labeled: true, Volume: "DY1202", FirstFile: "DY1202.BCK", FileSet: "DY1202"}); info != want {
		t.Errorf("a reel with a save set: %+v, want %+v", info, want)
	}

	// INITIALIZE's reel: VOL1, an empty file's labels.
	empty := filepath.Join(dir, "empty.tap")
	writeReel(t, empty, vol, "*", "*")

	if info, err := FirstFile(empty); err != nil || info != (ReelInfo{Labeled: true, Volume: "DY1202"}) {
		t.Errorf("an initialized reel: %+v, %v", info, err)
	}

	long := filepath.Join(dir, "long.tap")
	h1 := &ansilabel.Header1{Kind: ansilabel.KindHeader, FileID: "ALONGSAVESETNAMEX", FileSet: "LONG01", Section: 1, Sequence: 1, Generation: 1}
	writeReel(t, long, &ansilabel.Volume1{ID: "LONG01", Version: ansilabel.StandardVersion}, h1,
		&ansilabel.Header4{Kind: ansilabel.KindHeader, NameRest: "PART.BCK"}, "*")

	if info, err := FirstFile(long); err != nil || info.FirstFile != "ALONGSAVESETNAMEXPART.BCK" {
		t.Errorf("a long name: %+v, %v", info, err)
	}

	blank := filepath.Join(dir, "blank.tap")
	if err := os.WriteFile(blank, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if info, err := FirstFile(blank); err != nil || info.Labeled {
		t.Errorf("a blank reel: %+v, %v", info, err)
	}

	data := filepath.Join(dir, "data.tap")
	writeReel(t, data, []byte("not a label"), "*")

	if info, err := FirstFile(data); err != nil || info.Labeled {
		t.Errorf("an unlabeled reel: %+v, %v", info, err)
	}

	if _, err := FirstFile(filepath.Join(dir, "missing.tap")); err == nil {
		t.Error("a missing reel read")
	}
}
