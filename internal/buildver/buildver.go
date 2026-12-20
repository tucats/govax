// Package buildver names govax's tools with govax's version, in the
// objects and images they make, and lets the generators that build the
// committed images ("go generate") record the version too.
//
// govax's version ("1.3-1777", MAJOR.MINOR-BUILD) lives in
// cmd/govax/tools/buildver.txt. The govax program learns it when it is
// built (cmd/govax/build.sh passes it to Go's linker), and gives it to
// dclcmd, whose MACRO, FORTRAN, PL/I, SET COMMAND, and LINK commands name
// themselves with it, as VMS's tools name theirs ("VAX MACRO V5.4-3",
// a linker identification "05-13"). A generator is a program of its own,
// so it reads the file (Current).
//
// The committed images are stamped only when they change (Generate,
// Stamp): a generator rebuilds an image with the version the committed
// image already records, and keeps that image if nothing differs. So an
// image names the govax build that last built it, and raising the build
// number changes no image (docs/planning/PHASE-195 - build versions.md).
package buildver

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/tucats/govax/internal/vmsimage"
)

// File is where govax's version is kept, from the module's root.
const File = "cmd/govax/tools/buildver.txt"

// LinkerIDLength is the most characters an image header's linker
// identification (IHI$T_LINKID, a counted string) holds.
const LinkerIDLength = 15

// prefix is the name govax's tools carry before their own.
const prefix = "GOVAX"

// versionForm is what a version must look like: MAJOR.MINOR-BUILD, each
// a decimal number.
var versionForm = regexp.MustCompile(`^[0-9]+\.[0-9]+-[0-9]+$`)

// LinkerID is how an image header names the linker that made it, for
// govax's version (version may be "", for no version). The field holds
// only 15 characters, so the forms are tried in turn, the version kept
// before the name: "GOVAX V1.3-1777", "GOVAX 1.3-10000", "V1.3-10000",
// "1.3-10000", and then the version cut to fit. With no version it is
// "GOVAX".
func LinkerID(version string) string {
	if version == "" {
		return prefix
	}

	for _, id := range []string{
		prefix + " V" + version,
		prefix + " " + version,
		"V" + version,
		version,
	} {
		if len(id) <= LinkerIDLength {
			return id
		}
	}

	return version[:LinkerIDLength]
}

// VersionOfLinkerID is the version a linker identification LinkerID made
// holds, or "" if it holds none ("GOVAX"). It undoes each of LinkerID's
// forms: a leading "GOVAX " and then a leading "V" come off, and what is
// left is a version only if it starts with a digit.
func VersionOfLinkerID(id string) string {
	v := strings.TrimPrefix(id, prefix)
	v = strings.TrimPrefix(v, " ")
	v = strings.TrimPrefix(v, "V")

	if v == "" || v[0] < '0' || v[0] > '9' {
		return ""
	}

	return v
}

// Tool is how an object's language processor header (and a listing's
// heading) names one of govax's tools: Tool("MACRO", "1.3-1777") is
// "GOVAX MACRO V1.3-1777", where VMS's MACRO says "VAX MACRO V5.4-3".
// With no version it is "GOVAX MACRO". No field limits its length.
func Tool(name, version string) string {
	if version == "" {
		return prefix + " " + name
	}

	return prefix + " " + name + " V" + version
}

// FromImage is the version an image's header names its linker with, or
// "" if it names none, or the data isn't an image.
func FromImage(image []byte) string {
	img, err := vmsimage.ReadImage(image)
	if err != nil {
		return ""
	}

	return VersionOfLinkerID(img.LinkerID)
}

// Current reads govax's version from buildver.txt, found from the
// working directory: in it, or in the nearest directory above it that
// holds File. go generate runs a generator in its package's directory,
// so a generator finds the module's root above it.
func Current() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}

	return CurrentFrom(dir)
}

// CurrentFrom is Current, looking up from dir rather than the working
// directory.
func CurrentFrom(dir string) (string, error) {
	for {
		name := filepath.Join(dir, filepath.FromSlash(File))

		data, err := os.ReadFile(name)
		if err == nil {
			return parse(name, data)
		}

		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no %s in or above the working directory", File)
		}

		dir = parent
	}
}

// parse checks the contents of buildver.txt, which name holds, and
// returns the version in it.
func parse(name string, data []byte) (string, error) {
	v := strings.TrimSpace(string(data))
	if !versionForm.MatchString(v) {
		return "", fmt.Errorf("%s: %q isn't a version (MAJOR.MINOR-BUILD)", name, v)
	}

	return v, nil
}

// A Builder builds an image, naming govax's tools with version.
type Builder func(version string) ([]byte, error)

// Stamp decides what image to commit, given the committed one (nil if
// there is none) and a way to build it. If the committed image names a
// version, and building with that version gives the committed image
// byte for byte, nothing has changed and the committed image is
// returned. Otherwise the image is built with current's version.
// changed reports whether the result differs from the committed image.
func Stamp(committed []byte, build Builder, current func() (string, error)) (image []byte, changed bool, err error) {
	if v := FromImage(committed); v != "" {
		again, err := build(v)
		if err != nil {
			return nil, false, err
		}

		if bytes.Equal(again, committed) {
			return committed, false, nil
		}
	}

	v, err := current()
	if err != nil {
		return nil, false, err
	}

	image, err = build(v)
	if err != nil {
		return nil, false, err
	}

	return image, !bytes.Equal(image, committed), nil
}

// RestampVariable names the environment variable that, set to anything
// but "", has Generate stamp every image with buildver.txt's version,
// changed or not: "GOVAX_RESTAMP=1 go generate ./...". (An image can't
// be restamped by deleting it: its package embeds the file, so neither
// the package nor its generator builds without it.)
const RestampVariable = "GOVAX_RESTAMP"

// Generate is a generator's work for one image: it reads the committed
// image in file (which may not exist yet), stamps it by Stamp's rule
// with buildver.txt's version (or with that version whatever the rule
// says, if RestampVariable is set), and writes the file if the image
// changed. It reports whether it wrote the file.
func Generate(file string, build Builder) (bool, error) {
	return generate(file, build, Current, os.Getenv(RestampVariable) != "")
}

// generate is Generate, given where the current version comes from and
// whether every image is to be stamped with it.
func generate(file string, build Builder, current func() (string, error), restamp bool) (bool, error) {
	committed, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, err
	}

	stamped := committed
	if restamp {
		// With no committed image to compare, Stamp builds with the
		// current version; changed is still measured against the file.
		stamped = nil
	}

	image, _, err := Stamp(stamped, build, current)
	if err != nil || bytes.Equal(image, committed) {
		return false, err
	}

	return true, os.WriteFile(file, image, 0o644)
}

// Committed is what a committed-image test builds to compare with the
// committed image: the image built with the version the committed image
// names, so the test checks that the sources make the image, whichever
// build of govax made it.
func Committed(committed []byte, build Builder) ([]byte, error) {
	return build(FromImage(committed))
}
