package buildver_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/asm"
	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/lbr"
	"github.com/tucats/govax/internal/link"
)

func TestLinkerID(t *testing.T) {
	t.Parallel()

	for _, c := range []struct{ version, want string }{
		{"", "GOVAX"},
		{"1.3-1777", "GOVAX V1.3-1777"},         // 15: all of it
		{"1.3-10000", "GOVAX 1.3-10000"},        // the V goes first
		{"1.10-10000", "V1.10-10000"},           // then GOVAX
		{"10.10-10000000", "V10.10-10000000"},   // 15 with the V
		{"10.10-100000000", "10.10-100000000"},  // 15 without it
		{"100.100-10000000", "100.100-1000000"}, // cut to fit
		{"1.0-1", "GOVAX V1.0-1"},
	} {
		got := buildver.LinkerID(c.version)
		if got != c.want {
			t.Errorf("LinkerID(%q) = %q, want %q", c.version, got, c.want)
		}

		if len(got) > buildver.LinkerIDLength {
			t.Errorf("LinkerID(%q) = %q, longer than %d", c.version, got, buildver.LinkerIDLength)
		}

		// Each form reads back as its version, unless it had to be cut.
		if len(c.version) <= buildver.LinkerIDLength {
			if back := buildver.VersionOfLinkerID(got); back != c.version {
				t.Errorf("VersionOfLinkerID(%q) = %q, want %q", got, back, c.version)
			}
		}
	}
}

func TestVersionOfLinkerID(t *testing.T) {
	t.Parallel()

	for id, want := range map[string]string{
		"GOVAX":           "",
		"":                "",
		"GOVAX V1.3-1777": "1.3-1777",
		"GOVAX 1.3-10000": "1.3-10000",
		"V1.3-10000":      "1.3-10000",
		"1.3-10000":       "1.3-10000",
		"GOVAX MACRO":     "",
	} {
		if got := buildver.VersionOfLinkerID(id); got != want {
			t.Errorf("VersionOfLinkerID(%q) = %q, want %q", id, got, want)
		}
	}
}

func TestTool(t *testing.T) {
	t.Parallel()

	if got := buildver.Tool("MACRO", "1.3-1777"); got != "GOVAX MACRO V1.3-1777" {
		t.Errorf("Tool = %q", got)
	}

	if got := buildver.Tool("PL/I", ""); got != "GOVAX PL/I" {
		t.Errorf("Tool with no version = %q", got)
	}
}

// image links a one-routine program, naming the linker with version's
// form, as a generator's build would.
func image(t *testing.T, version string) []byte {
	t.Helper()

	a := asm.New(false)
	a.SetDialect(asm.DialectMACRO)

	if _, err := a.Assemble("\t.TITLE\tSTAMP\n\t.ENTRY\tSTART,0\n\tRET\n\t.END\tSTART\n"); err != nil {
		t.Fatal(err)
	}

	m, err := a.Object(asm.ObjectOptions{Created: time.Date(2026, time.December, 19, 0, 0, 0, 0, time.UTC), Language: buildver.Tool("MACRO", version)})
	if err != nil {
		t.Fatal(err)
	}

	img, err := link.Link([]link.Input{{File: "STAMP.OBJ", Module: m}}, link.Options{
		ImageName: "STAMP",
		Time:      time.Date(2026, time.December, 19, 0, 0, 0, 0, time.UTC),
		LinkerID:  buildver.LinkerID(version),
	})
	if err != nil {
		t.Fatal(err)
	}

	return img.Bytes
}

// builder builds image's program, counting its builds and the versions
// it was given.
type builder struct {
	t        *testing.T
	versions []string
	fail     error
}

func (b *builder) build(version string) ([]byte, error) {
	b.versions = append(b.versions, version)
	if b.fail != nil {
		return nil, b.fail
	}

	return image(b.t, version), nil
}

func current(v string) func() (string, error) {
	return func() (string, error) { return v, nil }
}

func TestFromImage(t *testing.T) {
	t.Parallel()

	for _, v := range []string{"", "1.3-1777", "1.3-10000", "1.10-10000"} {
		if got := buildver.FromImage(image(t, v)); got != v {
			t.Errorf("FromImage(image of %q) = %q", v, got)
		}
	}

	if got := buildver.FromImage(nil); got != "" {
		t.Errorf("FromImage(nil) = %q", got)
	}

	if got := buildver.FromImage([]byte("not an image")); got != "" {
		t.Errorf("FromImage(text) = %q", got)
	}
}

func TestStamp(t *testing.T) {
	t.Parallel()

	stamped := image(t, "1.3-1700")

	// The sources haven't changed: the committed image stays, with its
	// version, after one build.
	b := &builder{t: t}

	got, changed, err := buildver.Stamp(stamped, b.build, current("1.3-1777"))
	if err != nil || changed || string(got) != string(stamped) {
		t.Errorf("unchanged: changed %v, err %v", changed, err)
	}

	if strings.Join(b.versions, ",") != "1.3-1700" {
		t.Errorf("unchanged: built with %q", b.versions)
	}

	// Something changed (here, the committed image isn't what the build
	// makes): it is built again with the current version.
	altered := append([]byte(nil), stamped...)
	altered[len(altered)-1] ^= 0xFF
	b = &builder{t: t}

	got, changed, err = buildver.Stamp(altered, b.build, current("1.3-1777"))
	if err != nil || !changed || buildver.FromImage(got) != "1.3-1777" {
		t.Errorf("changed: changed %v, version %q, err %v", changed, buildver.FromImage(got), err)
	}

	if strings.Join(b.versions, ",") != "1.3-1700,1.3-1777" {
		t.Errorf("changed: built with %q", b.versions)
	}

	// A committed image with no version, and no committed image, are
	// built with the current version, once.
	for name, committed := range map[string][]byte{"unversioned": image(t, ""), "none": nil} {
		b = &builder{t: t}

		got, changed, err = buildver.Stamp(committed, b.build, current("1.3-1777"))
		if err != nil || !changed || buildver.FromImage(got) != "1.3-1777" {
			t.Errorf("%s: changed %v, version %q, err %v", name, changed, buildver.FromImage(got), err)
		}

		if strings.Join(b.versions, ",") != "1.3-1777" {
			t.Errorf("%s: built with %q", name, b.versions)
		}
	}

	// A failed build, or no version to read, is an error.
	b = &builder{t: t, fail: errors.New("no sources")}
	if _, _, err := buildver.Stamp(stamped, b.build, current("1.3-1777")); err == nil {
		t.Error("a failed build: no error")
	}

	b = &builder{t: t}
	if _, _, err := buildver.Stamp(nil, b.build, func() (string, error) { return "", errors.New("no file") }); err == nil {
		t.Error("no version: no error")
	}
}

func TestCommitted(t *testing.T) {
	t.Parallel()

	b := &builder{t: t}
	committed := image(t, "1.3-1700")

	got, err := buildver.Committed(committed, b.build)
	if err != nil || string(got) != string(committed) {
		t.Errorf("Committed: %v", err)
	}
}

// writeVersion makes a module root in a temporary directory, with
// buildver.txt holding text, and returns the root.
func writeVersion(t *testing.T, text string) string {
	t.Helper()

	root := t.TempDir()
	name := filepath.Join(root, filepath.FromSlash(buildver.File))

	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}

	return root
}

func TestCurrentFrom(t *testing.T) {
	t.Parallel()

	root := writeVersion(t, "1.3-1777\n")

	// From the root and from a package directory below it, as go
	// generate runs a generator.
	below := filepath.Join(root, "internal", "ftnrtl")
	if err := os.MkdirAll(below, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, dir := range []string{root, below} {
		if v, err := buildver.CurrentFrom(dir); err != nil || v != "1.3-1777" {
			t.Errorf("CurrentFrom(%s) = %q, %v", dir, v, err)
		}
	}

	// A file that doesn't hold a version.
	for _, text := range []string{"", "1.3", "v1.3-1777", "1.3-17x"} {
		if v, err := buildver.CurrentFrom(writeVersion(t, text)); err == nil {
			t.Errorf("buildver.txt %q: %q, no error", text, v)
		}
	}

	// No file at all.
	if v, err := buildver.CurrentFrom(t.TempDir()); err == nil {
		t.Errorf("no buildver.txt: %q, no error", v)
	}
}

// TestCurrent reads the repository's own buildver.txt from this
// package's directory, as a generator does.
func TestCurrent(t *testing.T) {
	t.Parallel()

	v, err := buildver.Current()
	if err != nil || !buildver.VersionForm.MatchString(v) {
		t.Errorf("Current() = %q, %v", v, err)
	}
}

func TestGenerate(t *testing.T) {
	t.Parallel()

	// Generate reads buildver.txt from the working directory, which is
	// this package's, so the version it stamps is the repository's.
	want, err := buildver.Current()
	if err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(t.TempDir(), "stamp.exe")
	b := &builder{t: t}

	// No image yet: written, with the current version.
	if wrote, err := buildver.Generate(file, b.build); err != nil || !wrote {
		t.Fatalf("first: wrote %v, %v", wrote, err)
	}

	data, err := os.ReadFile(file)
	if err != nil || buildver.FromImage(data) != want {
		t.Fatalf("first: version %q, %v", buildver.FromImage(data), err)
	}

	// Again: nothing changed, nothing written.
	if wrote, err := buildver.Generate(file, b.build); err != nil || wrote {
		t.Errorf("second: wrote %v, %v", wrote, err)
	}
}

// TestRestamp: with every image to be stamped, an unchanged image is
// built again with the current version, and the file is written only if
// that differs.
func TestRestamp(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "stamp.exe")
	if err := os.WriteFile(file, image(t, "1.3-1700"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Without restamping, nothing changed: the file stays.
	b := &builder{t: t}
	if wrote, err := buildver.GenerateWith(file, b.build, current("1.3-1777"), false); err != nil || wrote {
		t.Errorf("no restamp: wrote %v, %v", wrote, err)
	}

	// Restamped: built once, with the current version, and written.
	b = &builder{t: t}
	if wrote, err := buildver.GenerateWith(file, b.build, current("1.3-1777"), true); err != nil || !wrote {
		t.Errorf("restamp: wrote %v, %v", wrote, err)
	}

	if strings.Join(b.versions, ",") != "1.3-1777" {
		t.Errorf("restamp: built with %q", b.versions)
	}

	data, _ := os.ReadFile(file)
	if v := buildver.FromImage(data); v != "1.3-1777" {
		t.Errorf("restamp: the file names %q", v)
	}

	// Restamped again with the same version: the same bytes, not written.
	if wrote, err := buildver.GenerateWith(file, b.build, current("1.3-1777"), true); err != nil || wrote {
		t.Errorf("restamp again: wrote %v, %v", wrote, err)
	}
}

func TestLibrarian(t *testing.T) {
	t.Parallel()

	for _, c := range []struct{ version, want string }{
		{"", "GOVAX Librarian"},
		{"1.3-1779", "GOVAX Librarian V1.3-1779"},                               // 25
		{"1.3-10000000", "GOVAX Librarian V1.3-10000000"},                       // 29
		{"1.3-10000000000", "GOVAX Librarian 1.3-10000000000"},                  // 31 without the V
		{"10.30-1000000000", "Librarian V10.30-1000000000"},                     // then without GOVAX
		{"100.300-100000000000000", "100.300-100000000000000"},                  // 23: "Librarian 100..." is 33
		{"1000.3000-1000000000000000000000", "1000.3000-100000000000000000000"}, // cut to 31
	} {
		got := buildver.Librarian(c.version)
		if got != c.want {
			t.Errorf("Librarian(%q) = %q, want %q", c.version, got, c.want)
		}

		if len(got) > buildver.LibrarianLength {
			t.Errorf("Librarian(%q) = %q, longer than %d", c.version, got, buildver.LibrarianLength)
		}

		if len(c.version) <= buildver.LibrarianLength {
			if back := buildver.VersionOfLibrarian(got); back != c.version {
				t.Errorf("VersionOfLibrarian(%q) = %q, want %q", got, back, c.version)
			}
		}
	}

	// Another librarian's name holds no govax version.
	for _, name := range []string{"VAX-11 Librarian V04-00", "Librarian T09-20", "GOVAX Librarian"} {
		if v := buildver.VersionOfLibrarian(name); v != "" {
			t.Errorf("VersionOfLibrarian(%q) = %q", name, v)
		}
	}
}

// library makes a one-module text library whose librarian is named with
// version, as a generator's build would.
func library(t *testing.T, version string) []byte {
	t.Helper()

	b, err := lbr.Create(lbr.TypeText)
	if err != nil {
		t.Fatal(err)
	}

	b.Librarian = buildver.Librarian(version)

	if err := b.Insert(lbr.TextModule("STAMP", [][]byte{[]byte("a line")})); err != nil {
		t.Fatal(err)
	}

	return b.Bytes()
}

func TestFromLibraryAndOf(t *testing.T) {
	t.Parallel()

	for _, v := range []string{"", "1.3-1779"} {
		lib := library(t, v)
		if got := buildver.FromLibrary(lib); got != v {
			t.Errorf("FromLibrary(library of %q) = %q", v, got)
		}

		if got := buildver.Of(lib); got != v {
			t.Errorf("Of(library of %q) = %q", v, got)
		}

		if got := buildver.Of(image(t, v)); got != v {
			t.Errorf("Of(image of %q) = %q", v, got)
		}
	}

	// An image isn't a library.
	if got := buildver.FromLibrary(image(t, "1.3-1779")); got != "" {
		t.Errorf("FromLibrary(an image) = %q", got)
	}
}

// TestStampLibrary: Stamp's rule for a library, its version read from
// the librarian's name.
func TestStampLibrary(t *testing.T) {
	t.Parallel()

	var versions []string

	build := func(version string) ([]byte, error) {
		versions = append(versions, version)

		return library(t, version), nil
	}

	committed := library(t, "1.3-1700")

	got, changed, err := buildver.Stamp(committed, build, current("1.3-1779"))
	if err != nil || changed || string(got) != string(committed) || strings.Join(versions, ",") != "1.3-1700" {
		t.Errorf("unchanged: changed %v, built with %q, %v", changed, versions, err)
	}

	versions = nil

	got, changed, err = buildver.Stamp(library(t, ""), build, current("1.3-1779"))
	if err != nil || !changed || buildver.FromLibrary(got) != "1.3-1779" || strings.Join(versions, ",") != "1.3-1779" {
		t.Errorf("unversioned: changed %v, built with %q, %v", changed, versions, err)
	}
}
