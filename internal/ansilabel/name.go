package ansilabel

import (
	"errors"
	"strconv"
	"strings"
)

// Versions and generations.
//
// A file's version isn't written on the tape as such: HDR1 has a
// generation number (1 to 9999) and a generation version number (0 to
// 99), which VMS maps to and from the version (the File Applications
// guide, 1.3.1.6.1):
//
//	version = (generation - 1) * 100 + generation version + 1
//
// so version 1 is generation 1, version 0; version 2 is generation 1,
// version 1; version 101 is generation 2, version 0. The guide's words
// for the other way ("if there is a remainder after the version number
// is divided by 100, the remainder becomes the generation version
// number") don't invert its formula; Generation inverts it exactly
// (unconfirmed for versions past 1: VMS's tapes so far have only 1).

// MaxVersion is the largest version VMS gives a file.
const MaxVersion = 32767

// Version is the version a HDR1's generation numbers stand for. A
// version past 32,767 becomes its remainder divided by 32,768, as the
// guide says; a generation of 0 (a blank field) counts as 1.
func Version(generation, genVersion int) int {
	if generation < 1 {
		generation = 1
	}

	v := (generation-1)*100 + genVersion + 1
	if v > MaxVersion {
		v %= MaxVersion + 1
	}

	return v
}

// Generation is the generation number and generation version number
// HDR1 holds for version v (1 for a v under 1).
func Generation(v int) (generation, genVersion int) {
	if v < 1 {
		v = 1
	}

	return (v-1)/100 + 1, (v - 1) % 100
}

// Names.
//
// HDR1's file identifier holds the first 17 characters of a file's name
// and HDR4 the rest, up to 62 more. A name is either a VMS file name,
// NAME.TYPE (its version kept apart, in the generation numbers), or an
// ANSI name: up to 17 of ANSI's "a" characters, which may include spaces
// and quotation marks, written in a file specification between
// quotation marks with each quotation mark inside doubled
// ("AB2&D""FGHI*K4""#-M";2 is the name AB2&D"FGHI*K4"#-M, version 2).

// MaxNameSize is the longest name a tape keeps: 17 characters in HDR1
// and 62 in HDR4.
const MaxNameSize = FileIDSize + NameRestSize

// FileIDSize is the size of HDR1's file identifier.
const FileIDSize = 17

// SplitName divides a name into HDR1's file identifier (its first 17
// characters) and HDR4's rest. A name longer than MaxNameSize loses its
// end.
func SplitName(name string) (fileID, rest string) {
	if len(name) > MaxNameSize {
		name = name[:MaxNameSize]
	}

	if len(name) <= FileIDSize {
		return name, ""
	}

	return name[:FileIDSize], name[FileIDSize:]
}

// JoinName is the name HDR1's file identifier and HDR4's rest make,
// without its trailing spaces (which pad a short name and can't be part
// of one: the guide, 1.3.1.6.1).
func JoinName(fileID, rest string) string {
	if rest != "" && len(fileID) < FileIDSize {
		fileID += strings.Repeat(" ", FileIDSize-len(fileID))
	}

	return strings.TrimRight(fileID+rest, " ")
}

// vmsNameChar reports whether c may be in a VMS file name or type: A to
// Z, 0 to 9, and & - _ $ (the guide, 1.3.1.6.1), and, when wild, the
// wildcards * and %.
func vmsNameChar(c byte, wild bool) bool {
	switch {
	case c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	case c == '&', c == '-', c == '_', c == '$':
		return true
	case c == '*', c == '%':
		return wild
	}

	return false
}

// maxPartSize is the most characters a VMS file name or type has (the
// type's period not counted).
const maxPartSize = 39

// IsVMSName reports whether name is a VMS file name in upper case, a
// name and an optional type ("NAME.TYPE", "NAME.", "NAME"), each of up
// to 39 characters, without wildcards.
func IsVMSName(name string) bool {
	return vmsName(name, false)
}

// vmsName is IsVMSName, wildcards allowed when wild.
func vmsName(name string, wild bool) bool {
	base, typ, _ := strings.Cut(name, ".")
	if base == "" && typ == "" || len(base) > maxPartSize || len(typ) > maxPartSize {
		return false
	}

	for _, part := range []string{base, typ} {
		for i := 0; i < len(part); i++ {
			if !vmsNameChar(part[i], wild) {
				return false
			}
		}
	}

	return true
}

// ansiChar reports whether c is one of ANSI's "a" characters, the
// characters a label holds: upper-case letters, digits, the space, and
// the punctuation !"%&'()*+,-./:;<=>?_ (the guide and the DCL
// Dictionary's INITIALIZE/LABEL; VMS's own names use $ and _ too).
func ansiChar(c byte) bool {
	switch {
	case c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	}

	return strings.IndexByte(` !"%&'()*+,-./:;<=>?_$`, c) >= 0
}

// FileSpec is a tape file's specification as a program gives it, parsed:
// the name the labels hold and its version.
type FileSpec struct {
	// Name is the name in upper case, as HDR1 and HDR4 hold it: a VMS
	// name without a trailing period ("ABC" for "ABC."), or an ANSI name
	// as it is between its quotation marks, quotation marks undoubled.
	Name string

	// Version is the version, 0 for none given; WildVersion is set for
	// ";*", and HasVersion for any version given (";0" too). A negative
	// version (";-1") is a VMS relative version, which names no file on
	// a tape.
	Version     int
	WildVersion bool
	HasVersion  bool

	// ANSI says the name was quoted and isn't a VMS name.
	ANSI bool

	// Wild says the name has a wildcard (* or %) in it, or the version
	// is one.
	Wild bool
}

// ErrBadName is a file specification that isn't one a tape takes.
var ErrBadName = errors.New("ansilabel: not a tape file specification")

// ParseFileSpec reads a tape file's specification: a VMS name,
// NAME.TYPE;VERSION (or NAME.TYPE.VERSION), wildcards allowed, or an
// ANSI name between quotation marks, "NAME";VERSION, up to 17 characters
// with each quotation mark inside doubled. Lower case becomes upper case.
// A quoted name that is a VMS name is taken as one (the guide's last
// example: "DWDEVOP.DAT" is DWDEVOP.DAT). The version is digits, or *;
// it may be left out, or empty.
func ParseFileSpec(spec string) (FileSpec, error) {
	spec = strings.ToUpper(spec)

	var (
		fs      FileSpec
		version string
		quoted  bool
	)

	if strings.HasPrefix(spec, `"`) {
		name, after, ok := unquote(spec)
		if !ok {
			return FileSpec{}, ErrBadName
		}

		fs.Name, quoted = name, true

		switch {
		case after == "", after == ".", after == ".;":
		case strings.HasPrefix(after, ";"):
			version = after[1:]
		case strings.HasPrefix(after, ".;"):
			version = after[2:]
		default:
			return FileSpec{}, ErrBadName
		}
	} else {
		fs.Name, version = splitVersion(spec)
	}

	if err := fs.setVersion(version); err != nil {
		return FileSpec{}, err
	}

	switch {
	case vmsName(fs.Name, !quoted):
		fs.Name = strings.TrimSuffix(fs.Name, ".")
		fs.Wild = fs.Wild || strings.ContainsAny(fs.Name, "*%")
	case !quoted:
		return FileSpec{}, ErrBadName
	default:
		// An ANSI name is at most 17 characters. One of spaces only is
		// taken, and is the empty name (the guide's "##########").
		if len(fs.Name) > FileIDSize {
			return FileSpec{}, ErrBadName
		}

		for i := 0; i < len(fs.Name); i++ {
			if !ansiChar(fs.Name[i]) {
				return FileSpec{}, ErrBadName
			}
		}

		fs.Name = strings.TrimRight(fs.Name, " ")
		fs.ANSI = true
	}

	return fs, nil
}

// unquote reads the quoted name that begins spec: its text, quotation
// marks undoubled, and what follows the closing quotation mark.
func unquote(spec string) (name, after string, ok bool) {
	var b strings.Builder

	for i := 1; i < len(spec); i++ {
		c := spec[i]
		if c != '"' {
			b.WriteByte(c)
			continue
		}

		if i+1 < len(spec) && spec[i+1] == '"' {
			b.WriteByte('"')
			i++

			continue
		}

		return b.String(), spec[i+1:], true
	}

	return "", "", false
}

// splitVersion divides a VMS specification into its name and its
// version's text: after a semicolon, or after a second period.
func splitVersion(spec string) (name, version string) {
	if name, version, found := strings.Cut(spec, ";"); found {
		return name, version
	}

	if first := strings.IndexByte(spec, '.'); first >= 0 {
		if second := strings.IndexByte(spec[first+1:], '.'); second >= 0 {
			cut := first + 1 + second
			return spec[:cut], spec[cut+1:]
		}
	}

	return spec, ""
}

// setVersion sets fs's version from its text: "" for none, "*" for any,
// or a number from -32,767 to 32,767.
func (fs *FileSpec) setVersion(text string) error {
	switch text {
	case "":
		return nil
	case "*":
		fs.WildVersion, fs.Wild, fs.HasVersion = true, true, true
		return nil
	}

	digits := strings.TrimPrefix(text, "-")

	v, err := strconv.Atoi(digits)
	if err != nil || v > MaxVersion || strings.ContainsAny(digits, "+-") {
		return ErrBadName
	}

	if digits != text {
		v = -v
	}

	fs.Version, fs.HasVersion = v, true

	return nil
}

// QuoteName is name between quotation marks, each quotation mark in it
// doubled, as an ANSI name is written in a file specification.
func QuoteName(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// SpecOf is the file specification of the file name with version v, as
// the tape's ACP gives it to a program: ShownName's, then ";V".
func SpecOf(name string, v int) string {
	return ShownName(name) + ";" + strconv.Itoa(v)
}

// ShownName is a tape file's name as a file specification shows it: a
// VMS name with a type as it is, NAME.TYPE; one without a period
// quoted, with an empty type after it, "NAME". (VMS 7.1's DIRECTORY
// showed A_LONG_FILE_NAME_, a name written to a tape mounted /NOHDR3,
// as "A_LONG_FILE_NAME_".;1, testdata/rms200's B02); any other name
// quoted, "NAME" (unconfirmed: the guide's examples show both "NAME";V
// and "NAME".;).
func ShownName(name string) string {
	switch {
	case IsVMSName(name) && strings.Contains(name, "."):
		return name
	case !strings.Contains(name, "."):
		return QuoteName(name) + "."
	}

	return QuoteName(name)
}
