package rms

import (
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// The naming rules VMS commands share for an input file named without a
// type, and the pieces of a specification they look at.

// WithDefaultType gives an input file named without a file type the
// type typ, as VMS commands do (MACRO's .MAR, LINK's .OBJ). On the host, a file
// that exists under the name as given is used as it is, and the added
// extension is lowercase unless the name has an uppercase letter.
func (loc FileLocation) WithDefaultType(typ string) FileLocation {
	if loc.Host {
		if filepath.Ext(loc.Name) != "" {
			return loc
		}

		if _, err := os.Stat(loc.Name); err == nil {
			return loc
		}

		loc.Name += "." + MatchCase("", typ, filepath.Base(loc.Name))

		return loc
	}

	name, version := SplitVersion(loc.Name)
	if !strings.Contains(NameType(name), ".") {
		loc.Name = name + "." + typ + version
	}

	return loc
}

// MatchCase returns word in the case of model, letter by letter: each
// letter of word takes the case of model's letter at the same position,
// or of model's last letter past its end. With no model, word is
// lowercase if whole (the file name) has no uppercase letters, and
// uppercase otherwise.
func MatchCase(model, word, whole string) string {
	if model == "" {
		if strings.ToLower(whole) == whole {
			return strings.ToLower(word)
		}

		return strings.ToUpper(word)
	}

	m := []rune(model)
	out := []rune(word)

	for i := range out {
		ref := m[min(i, len(m)-1)]
		if unicode.IsUpper(ref) {
			out[i] = unicode.ToUpper(out[i])
		} else {
			out[i] = unicode.ToLower(out[i])
		}
	}

	return string(out)
}

// SplitVersion splits a VMS file specification's ";version" off,
// returning the rest and the version with its ";".
func SplitVersion(spec string) (rest, version string) {
	if i := strings.LastIndexByte(spec, ';'); i >= 0 {
		return spec[:i], spec[i:]
	}

	return spec, ""
}

// NameType is the name and type of a VMS file specification with no
// version: what follows its device and directory.
func NameType(spec string) string {
	if i := strings.LastIndexAny(spec, "]>:"); i >= 0 {
		return spec[i+1:]
	}

	return spec
}

// ImageLocation is loc, an image to run, with its default type .EXE. RMS
// applies a default name after translating the primary name, so a bare
// name that's a logical name is that name's file, with .EXE only if its
// translation has no type: DEFINE PROG BASE:[SUB]X.EXE, then RUN PROG
// (VMS 7.1, testdata/lnm91). A search list's first element stands for it
// (unconfirmed).
func (s *Session) ImageLocation(loc FileLocation) FileLocation {
	if !loc.Host && !strings.ContainsAny(loc.Name, ":[]<>.;") && s.definesName(strings.ToUpper(loc.Name)) {
		if fs, err := translateSpec(s.Logicals, loc.Name); err == nil && len(fs) > 0 {
			return FileLocation{Name: fs[0].Spec}.WithDefaultType("EXE")
		}
	}

	return loc.WithDefaultType("EXE")
}

// DefaultTypeLocation is loc, an input file, with the default type typ
// where its name has none, as RMS applies a default name: after the
// primary name is translated. A name whose translation has a type (TYPE
// N:, N a logical name for DUA1:[X]T.DAT) is left as it is; a logical
// name whose translation has none ("N:", or a bare name) is its
// translation, expanded with the type; any other name without one gets
// it (WithDefaultType, a host file's rules too).
func (s *Session) DefaultTypeLocation(loc FileLocation, typ string) FileLocation {
	if loc.Host {
		return loc.WithDefaultType(typ)
	}

	names, err := expandText(s.Logicals, s.Default, nameInputs{Primary: loc.Name, ThroughPermanent: true})
	if err == nil && len(names) > 0 && names[0].FNB&fnbExpType != 0 {
		return loc
	}

	logical := strings.HasSuffix(loc.Name, ":") ||
		(!strings.ContainsAny(loc.Name, ":[]<>.;") && s.definesName(strings.ToUpper(loc.Name)))
	if logical {
		full, err := expandText(s.Logicals, s.Default, nameInputs{Primary: loc.Name, Default: "." + typ, ThroughPermanent: true})
		if err == nil && len(full) > 0 {
			return FileLocation{Name: full[0].String()}
		}
	}

	return loc.WithDefaultType(typ)
}
