package dclcmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmsimage"
	"github.com/tucats/govax/internal/vmserrors"
)

// INSTALL (docs/planning/PHASE-94 - privileges.md, Decision 9): the known
// file list (corevms/knownfiles.go). ADD (CREATE) makes an image known,
// with privileges of its own if /PRIVILEGED names some; REMOVE (DELETE)
// forgets it; LIST shows the list, or one file's entry. ADD and REMOVE
// need CMKRNL; LIST needs nothing. VMS's INSTALL is an image, so its
// $STATUS has STS$M_INHIB_MSG set, success too (%X10000001), as VMS 7.1's
// run showed (testdata/priv94's INSTALL sections).

// InstallOptions are an INSTALL command's subcommand, file, and qualifiers.
type InstallOptions struct {
	// Subcommand is ADD, CREATE, REMOVE, DELETE, or LIST.
	Subcommand string

	// File is the image's file specification; LIST may have none.
	File string

	// Full is LIST's /FULL.
	Full bool

	// Privileges is /PRIVILEGED's list of privilege names.
	Privileges []string

	// Attributes are ADD's other qualifiers that were given, by name
	// (OPEN, HEADER_RESIDENT, SHARED, ...), each true unless negated.
	Attributes map[string]bool
}

// InstallAttributes are ADD's qualifiers other than /PRIVILEGED, which
// the grammar has and the known file list records; each has the column
// INSTALL LIST shows it in, the attribute's abbreviation. A column with no
// qualifier is what the entry is, not how it was installed: Prv, an entry
// with privileges, and Lnkbl, a shareable image. Open, Hdr, Shar, Prv, and
// Lnkbl's columns are VMS 7.1's (testdata/priv94, testdata/legacy72, and
// testdata/what159's round 3: "Open Hdr Shar          Lnkbl ", Lnkbl after
// the blanks of Prv and Prot), and so is Nopurg's, an image installed
// /NOPURGE, 15 columns after Lnkbl's (testdata/mnt193's A01, DISMNTSHR:
// "Open Hdr Shar     Prot Lnkbl                Nopurg"); the places of
// the three columns between them, and of Exe after it, are govax's
// (unconfirmed).
var InstallAttributes = []struct {
	Qualifier, Column string
}{
	{"OPEN", "Open"},
	{"HEADER_RESIDENT", "Hdr"},
	{"SHARED", "Shar"},
	{"", "Prv"},
	{"PROTECTED", "Prot"},
	{"", "Lnkbl"},
	{"WRITEABLE", "Wrt"},
	{"ACCOUNTING", "Acnt"},
	{"RESIDENT", "Resid"},
	{"PURGE", "Nopurg"}, // shown for /NOPURGE (installColumns)
	{"EXECUTE_ONLY", "Exe"},
}

// INSTALL's own messages. INSTALL's facility number and the values are
// govax's (unconfirmed: the probe's logs show the messages, not their
// values); FAIL is a warning and NOKFEFND an error, as the logs show them,
// but FAIL over IMGTRACED is an error (testdata/what159's V.6).
const installFacility uint32 = 0x10f

var (
	installFail     = installFacility<<16 | 0x8000 | 1<<3 // severity W, 0
	installNoKFE    = installFacility<<16 | 0x8000 | 2<<3 | 2
	installKFExists = installFacility<<16 | 0x8000 | 3<<3 | 2
	installTraced   = installFacility<<16 | 0x8000 | 4<<3 | 2
)

// installSuccess is what a successful INSTALL leaves in $STATUS:
// SS$_NORMAL with STS$M_INHIB_MSG set, an image's exit status.
const installSuccess = 0x10000001

// Install is the INSTALL command.
func (c *Context) Install(opts InstallOptions) error {
	if c.RTL == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	verb := strings.ToUpper(opts.Subcommand)

	switch verb {
	case "ADD", "CREATE":
		verb = "CREATE"
	case "REMOVE", "DELETE":
		verb = "DELETE"
	case "LIST":
	default:
		return vmserrors.NewSegment(vmserrors.CLI_IVKEYW, verb)
	}

	if verb != "LIST" {
		if st := c.RTL.CommandPrivilege("INSTALL"); st != 0 {
			return installCondition(st, ConditionLine(st)[1:])
		}
	}

	if verb == "LIST" && opts.File == "" {
		c.listKnownFiles(c.RTL.KnownFiles.Entries(), opts.Full)
		c.installed()

		return nil
	}

	kf, found, err := c.knownFileFor(opts.File)
	if err != nil {
		return installFailure(verb, opts.File, err)
	}

	switch verb {
	case "CREATE":
		if err := c.installAdd(kf, found, opts); err != nil {
			return err
		}

	case "DELETE":
		if !c.RTL.KnownFiles.Remove(kf.Name) {
			return installFailed(verb, kf, installNoKFE)
		}

	case "LIST":
		entry, ok := c.RTL.KnownFiles.Find(kf.Name)
		if !ok {
			return installFailed(verb, kf, installNoKFE)
		}

		c.listKnownFiles([]corevms.KnownFile{entry}, opts.Full)
	}

	c.installed()

	return nil
}

// installed sets INSTALL's successful $STATUS.
func (c *Context) installed() {
	if c.SetStatus != nil {
		c.SetStatus(installSuccess)
	}
}

// installAdd puts kf, the image found, on the known file list with opts'
// privileges and attributes. An image linked with traceback can't be
// privileged, execute-only, or resident (IMGTRACED; tracedImage).
func (c *Context) installAdd(kf corevms.KnownFile, found rms.FileLocation, opts InstallOptions) error {
	for _, item := range opts.Privileges {
		for _, name := range strings.Split(strings.Trim(item, "()"), ",") {
			name = strings.ToUpper(strings.TrimSpace(name))

			switch {
			case name == "":
			case name == "ALL":
				kf.Privileges |= corevms.AllPrivileges
			default:
				mask, ok := corevms.PrivilegeMask(name)
				if !ok {
					return vmserrors.NewSegment(vmserrors.CLI_IVKEYW, name)
				}

				kf.Privileges |= mask
			}
		}
	}

	// The attributes given, by name; /PURGE is the default, so only
	// /NOPURGE is recorded, as NOPURGE.
	kf.Attributes = map[string]bool{}
	for name, on := range opts.Attributes {
		switch {
		case name == "PURGE" && !on:
			kf.Attributes["NOPURGE"] = true
		case name == "PURGE":
		case on:
			kf.Attributes[name] = true
		}
	}

	if len(opts.Privileges) > 0 || kf.Attributes["EXECUTE_ONLY"] || kf.Attributes["RESIDENT"] {
		if c.tracedImage(found) {
			return installCondition(installFail|2,
				"INSTALL-E-FAIL, failed to CREATE entry for "+knownFileText(kf)+"\n"+installMessage(installTraced))
		}
	}

	if img := c.knownImage(found); img != nil {
		kf.Linkable = img.Type == vmsimage.TypeShareable
		kf.GlobalSections = sharedSections(img)
	}

	if !c.RTL.KnownFiles.Add(kf) {
		return installFailed("CREATE", kf, installKFExists)
	}

	return nil
}

// knownFileFor finds the file spec names (its type .EXE by default) on a
// mounted volume and returns an entry for it with no privileges or
// attributes, its key, version, and the names INSTALL shows, and the
// file found. INSTALL
// knows only volume files: a host file is RMS$_DEV (govax's choice).
func (c *Context) knownFileFor(spec string) (corevms.KnownFile, rms.FileLocation, error) {
	s := c.ContainerSession
	if s == nil {
		return corevms.KnownFile{}, rms.FileLocation{}, rmsStatusError(vmsdef.Symbols["RMS$_DEV"])
	}

	// Side: a host file is refused here whoever asks, so the question is
	// only which side the name is on.
	loc, err := s.Side(spec, false)
	if err != nil {
		return corevms.KnownFile{}, rms.FileLocation{}, err
	}

	if loc.Host {
		return corevms.KnownFile{}, rms.FileLocation{}, rmsStatusError(vmsdef.Symbols["RMS$_DEV"])
	}

	found, err := s.LocateImageFile(s.ImageLocation(loc))
	if err != nil {
		var notFound *rms.NotFoundError
		if errors.As(err, &notFound) {
			return corevms.KnownFile{}, rms.FileLocation{}, rmsStatusError(vmsdef.Symbols["RMS$_FNF"])
		}

		return corevms.KnownFile{}, rms.FileLocation{}, err
	}

	return c.knownFileParts(found.Physical), found, nil
}

// knownFileParts is an entry for the file whose physical specification is
// physical ("DUA1:[000000]PRIV94I.EXE;1"): its key, its version, and its
// volume (DISK$label, or the device), directory, name, and type. A rooted
// directory ("[A.][B]") is shown as one ("A.B").
func (c *Context) knownFileParts(physical string) corevms.KnownFile {
	kf := corevms.KnownFile{Name: corevms.KnownFileKey(physical)}

	spec := strings.TrimPrefix(strings.ToUpper(physical), "_")

	device, rest, _ := strings.Cut(spec, ":")
	kf.Volume = device

	if name, ok := c.volumeLogicalName(device); ok {
		kf.Volume = name
	}

	if open := strings.IndexAny(rest, "[<"); open >= 0 {
		if end := strings.LastIndexAny(rest, "]>"); end > open {
			kf.Directory = strings.ReplaceAll(strings.ReplaceAll(rest[open+1:end], ".][", "."), ".><", ".")
			rest = rest[end+1:]
		}
	}

	file, version, _ := strings.Cut(rest, ";")
	kf.File, kf.Type, _ = strings.Cut(file, ".")

	var v uint16

	_, _ = fmt.Sscanf(version, "%d", &v)
	kf.Version = v

	return kf
}

// listKnownFiles writes INSTALL LIST's report of entries, as VMS 7.1
// laid it out: a blank line and a heading for each volume, directory, and
// type ("DISK$PRIV94:<000000>.EXE"), and under it a line per file, the
// name and version in 17 columns after three blanks, then the attributes'
// columns up to the last one it has. /FULL adds the entry's counts and
// privileges and a blank line.
//
// The access count is the activations since INSTALL ADD. "Current /
// Maximum shared" is shown only for an open file, as 1 over 0 (govax has
// no shared images), what VMS showed for an open image just installed;
// VMS 7.1 left it out for an entry that wasn't open (WHAT /PRIVILEGED
// alone, testdata/what159's round 3). A shared entry has the count of
// its global sections (sharedSections).
func (c *Context) listKnownFiles(entries []corevms.KnownFile, full bool) {
	heading := ""

	for _, kf := range entries {
		h := kf.Volume + ":<" + kf.Directory + ">." + kf.Type
		if h != heading {
			fmt.Fprintf(c.Out, "\n%s\n", h)
			heading = h
		}

		fmt.Fprintf(c.Out, "   %-17s%s\n", fmt.Sprintf("%s;%d", kf.File, kf.Version), installColumns(kf))

		if !full {
			continue
		}

		fmt.Fprintf(c.Out, "        Entry access count         = %d\n", kf.Accesses)

		if kf.Attributes["OPEN"] {
			fmt.Fprintf(c.Out, "        Current / Maximum shared   = 1 / 0\n")
		}

		if kf.Attributes["SHARED"] {
			fmt.Fprintf(c.Out, "        Global section count       = %d\n", kf.GlobalSections)
		}

		if names := kf.PrivilegeNames(); len(names) > 0 {
			fmt.Fprintf(c.Out, "        Privileges = %s \n", strings.Join(names, " "))
		}

		fmt.Fprintln(c.Out)
	}
}

// installColumns is an entry's attribute columns: each column the entry
// has is its abbreviation and a blank, each it hasn't as many blanks,
// ending after the last it has ("Open Hdr      Prv ").
func installColumns(kf corevms.KnownFile) string {
	var b strings.Builder

	end := 0

	for _, a := range InstallAttributes {
		var has bool

		switch a.Column {
		case "Prv":
			has = kf.Privileges != 0
		case "Lnkbl":
			has = kf.Linkable
		case "Nopurg":
			has = kf.Attributes["NOPURGE"]
		default:
			has = kf.Attributes[a.Qualifier]
		}

		if has {
			b.WriteString(a.Column + " ")
			end = b.Len()
		} else {
			b.WriteString(strings.Repeat(" ", len(a.Column)+1))
		}
	}

	return b.String()[:end]
}

// installFailed is INSTALL's failure for kf's entry: %INSTALL-W-FAIL,
// naming the subcommand and the file as LIST's heading shows it, over
// status's message.
func installFailed(verb string, kf corevms.KnownFile, status uint32) error {
	return installFailedText(verb, knownFileText(kf), installMessage(status))
}

// knownFileText is kf's file as INSTALL's messages and LIST's heading
// show it: DISK$PRIV94:<000000>PRIV94I.EXE.
func knownFileText(kf corevms.KnownFile) string {
	return kf.Volume + ":<" + kf.Directory + ">" + kf.File + "." + kf.Type
}

// tracedImage reports whether the image found was linked with traceback:
// its first transfer address is SYS$IMGSTA, as LINK/TRACEBACK (the
// default) and /DEBUG make it, or it asks for the debugger. VMS 7.1's
// INSTALL refuses such an image privileges (testdata/what159's V.6);
// which of the header's fields VMS tests is unconfirmed. An image that
// can't be read or decoded is taken to be untraced: activation will
// report it.
func (c *Context) tracedImage(found rms.FileLocation) bool {
	img := c.knownImage(found)
	if img == nil {
		return false
	}

	return img.Transfers[0] == vmsdef.LibrarySymbols["SYS$IMGSTA"] || img.LinkFlags&vmsimage.IHDFlagLNKDEBUG != 0
}

// knownImage is the image header of found, the file INSTALL ADD names, or
// nil when it can't be read as an image.
func (c *Context) knownImage(found rms.FileLocation) *vmsimage.Image {
	data, _, err := c.ContainerSession.ReadImageFile(found)
	if err != nil {
		return nil
	}

	img, err := vmsimage.ReadImage(data)
	if err != nil {
		return nil
	}

	return img
}

// sharedSections counts the global sections INSTALL ADD/SHARED makes of
// img: each of its own shareable sections, position dependent or not
// (ISD$K_SHRFXD, ISD$K_SHRPIC), but not a section that maps another
// shareable image (ISD$V_GBL). VMS 7.1 counted 3 for PLIGRTL, which has
// three such sections, and 1 for VMSRTL, a vector image of one.
func sharedSections(img *vmsimage.Image) int {
	n := 0

	for _, d := range img.ISDs {
		if d.Flags&vmsimage.ISDFlagGBL != 0 {
			continue
		}

		if t := d.Type(); t == vmsimage.ISDTypeSHRFXD || t == vmsimage.ISDTypeSHRPIC {
			n++
		}
	}

	return n
}

// installFailure is INSTALL's failure for a file it couldn't find: FAIL
// naming the file as it was given, over err's message.
func installFailure(verb, spec string, err error) error {
	var se vmsStatusError
	if errors.As(err, &se) {
		return installFailedText(verb, strings.ToUpper(spec), ConditionLine(uint32(se)))
	}

	return installFailedText(verb, strings.ToUpper(spec), "-"+err.Error())
}

// installFailedText is %INSTALL-W-FAIL for file with line under it.
func installFailedText(verb, file, line string) error {
	return installCondition(installFail,
		"INSTALL-W-FAIL, failed to "+verb+" entry for "+file+"\n"+line)
}

// installMessage is the line of one of INSTALL's own errors.
func installMessage(status uint32) string {
	switch status {
	case installNoKFE:
		return "-INSTALL-E-NOKFEFND, Known File Entry not found"
	case installKFExists:
		return "-INSTALL-E-KFEXISTS, Known File Entry already exists"
	case installTraced:
		return "-INSTALL-E-IMGTRACED, /TRACEBACK image cannot be a privileged, execute_only, or resident image"
	}

	return ConditionLine(status)
}

// installCondition is a failure of INSTALL's with text as its message:
// shown, and its status with STS$M_INHIB_MSG set, as an image's exit
// status is.
func installCondition(status uint32, text string) error {
	return vmserrors.ConditionError{Status: status | 0x10000000, Text: text}
}

// vmsStatusError is a failure that is a VMS condition value (RMS$_FNF),
// whose message is the system message file's.
type vmsStatusError uint32

func (e vmsStatusError) Error() string { return ConditionLine(uint32(e))[1:] }

// rmsStatusError is the failure whose condition value is status.
func rmsStatusError(status uint32) error { return vmsStatusError(status) }
