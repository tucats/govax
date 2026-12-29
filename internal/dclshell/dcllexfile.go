package dclshell

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// The lexical functions on files and devices (docs/planning/PHASE-50 - DCL command
// procedures.md, subtask 14; the User's Manual, 15.4): F$PARSE, F$SEARCH,
// F$GETDVI, F$DEVICE, and F$FILE_ATTRIBUTES (Phase 51). F$PARSE and F$SEARCH apply RMS's rules (rms.Session's
// Parse and Search) to a file on a mounted volume, and govax's
// host-or-volume rule (rms.Session.Locate) decides which side a name
// means.

// parseFields are F$PARSE's field keywords: which part of the parsed
// specification each returns.
var parseFields = map[string]func(p rms.ParsedName) string{
	"NODE":      func(p rms.ParsedName) string { return p.Node },
	"DEVICE":    func(p rms.ParsedName) string { return p.Device },
	"DIRECTORY": func(p rms.ParsedName) string { return p.Directory },
	"NAME":      func(p rms.ParsedName) string { return p.Name },
	"TYPE":      func(p rms.ParsedName) string { return p.Type },
	"VERSION":   func(p rms.ParsedName) string { return p.Version },
}

// parseTypes are F$PARSE's parse-type keywords: SYNTAX_ONLY (don't check
// that the device and directory are there) and NO_CONCEAL (show the
// device a concealed logical name stands for).
type parseType struct{ syntaxOnly, noConceal bool }

var parseTypes = map[string]parseType{
	"SYNTAX_ONLY": {syntaxOnly: true},
	"NO_CONCEAL":  {noConceal: true},
}

// lexParse is F$PARSE(filespec [,default-spec] [,related-spec] [,field]
// [,parse-type]): filespec with the fields it leaves out filled in, from
// default-spec, then related-spec's name and type, then the default
// device and directory (15.4.2), the whole of it or the one field asked
// for. The whole is "" when the device isn't mounted or the directory
// isn't there (unless SYNTAX_ONLY), and either is for a specification RMS can't parse
// (unconfirmed against VMS: that a syntax error is "", not a message).
func lexParse(e *dclExpression, args []lexicalArg) (dclValue, error) {
	field := func(p rms.ParsedName) string { return p.String() }

	if args[3].present {
		f, _, err := lexicalKeyword(parseFields, args[3])
		if err != nil {
			return dclValue{}, err
		}

		field = f
	}

	var how parseType

	if args[4].present {
		t, _, err := lexicalKeyword(parseTypes, args[4])
		if err != nil {
			return dclValue{}, err
		}

		how = t
	}

	p, found, err := e.console.ContainerSession.Parse(args[0].str(), args[1].str(), args[2].str(), how.syntaxOnly, how.noConceal)

	// One field is the field, whether or not the directory is there (VMS
	// 7.1: testdata/lnm91's BASE:[NOSUCH]A.DAT).
	if err != nil || (!found && !args[3].present) {
		return dclString(""), nil
	}

	return dclString(field(p)), nil
}

// searchStream is one F$SEARCH stream's place: the specification being
// searched for, every file it names, and the next one to return.
type searchStream struct {
	spec  string
	files []string
	next  int

	// tape says spec is on a labeled tape, lookups the tape's count of
	// lookups by name when the search began: a change ends the search
	// (rms.Session.TapeLookups).
	tape    bool
	lookups int
}

// lexSearch is F$SEARCH(filespec [,stream-id]): the next file filespec
// names, "" when there are no more (15.4.2). Each stream (0 when no
// stream-id is given) keeps its place between calls while filespec stays
// the same; a different one starts a new search. After the "" that ends
// a search the stream starts again. A name with no wildcards is found on
// every call, as VMS 7.3 found it (testdata/dcl50's round 5). On a
// mounted volume the
// files are RMS's, written "DUA0:[WORK]LOGIN.COM;3"; on the host they
// are host paths, matched without regard to case.
func lexSearch(e *dclExpression, args []lexicalArg) (dclValue, error) {
	c := e.console
	spec, id := args[0].str(), args[1].int()

	if c.searchStreams == nil {
		c.searchStreams = map[int32]*searchStream{}
	}

	if wildcard := strings.ContainsAny(spec, "*%") || strings.Contains(spec, "..."); !wildcard {
		files, err := c.searchFiles(spec)
		if err != nil || len(files) == 0 {
			return dclString(""), err
		}

		return dclString(files[0]), nil
	}

	stream := c.searchStreams[id]
	if stream == nil || stream.spec != spec {
		files, err := c.searchFiles(spec)
		if err != nil {
			return dclValue{}, err
		}

		stream = &searchStream{spec: spec, files: files}
		stream.lookups, stream.tape = c.ContainerSession.TapeLookups(spec)
		c.searchStreams[id] = stream
	}

	ended := false
	if stream.tape {
		n, _ := c.ContainerSession.TapeLookups(spec)
		ended = n != stream.lookups
	}

	if ended || stream.next >= len(stream.files) {
		delete(c.searchStreams, id)

		return dclString(""), nil
	}

	stream.next++

	return dclString(stream.files[stream.next-1]), nil
}

// searchFiles returns every file spec names, on the host or on a mounted
// volume, as F$SEARCH returns them one by one. A name whose side can't be
// decided (an unmounted device) names no files.
func (c *Interpreter) searchFiles(spec string) ([]string, error) {
	loc, err := c.ContainerSession.Locate(spec, false)
	if err != nil {
		return nil, nil //nolint:nilerr // F$SEARCH finds nothing there
	}

	if loc.Host {
		return c.hostSearch(loc.Name), nil
	}

	files, err := c.ContainerSession.Search(spec)
	if err != nil {
		return nil, dclcmd.FileFailure(err, spec)
	}

	return files, nil
}

// hostSearch returns the host files name names, as HFS$SEARCH finds them
// (hfs.Context.Search: "*" any characters, "%" and "?" one, without regard
// to case where the host's file system has none, sorted), less any
// directory: a host directory isn't a file a procedure reads. Nothing
// found, or a directory not there, is no files.
func (c *Interpreter) hostSearch(name string) []string {
	s := c.ContainerSession

	found, err := s.HostContext().Search(name)
	if err != nil {
		return nil
	}

	files := found[:0]

	for _, f := range found {
		if a, err := s.HostStat(f); err == nil && !a.Directory {
			files = append(files, f)
		}
	}

	return files
}

// deviceStream is one F$DEVICE stream's place: the selection it was
// started with, the devices found, and the next one to return.
type deviceStream struct {
	selection string
	devices   []string
	next      int
}

// lexDevice is F$DEVICE([search_devnam] [,devclass] [,devtype]
// [,stream-id]): the next device whose name matches search_devnam (with
// wildcards; every device when it is left out), of the class and type
// named, or "" after the last (the DCL Dictionary). devclass is a class
// name, $DCDEF's without DC$_ ("DISK", "TERM", "MAILBOX"), and devtype a
// type name, $DTDEF's without DT$_ ("RD54"); a name with no such code is
// CLI_IVKEYW, and a type without a class CLI_ARGREQ (VMS 7.1,
// testdata/dcl211's X04). Each stream (0 without a stream-id)
// keeps its place between calls while the selection stays the same; a
// different selection starts again, and after the "" the next call
// starts again too, as F$SEARCH's streams do. The names are
// corevms.Environment.DeviceScan's, "_GOVAX$DUA0:", as VMS 7.1 writes
// them, and search_devnam is compared with the whole of one. The order
// is by name; VMS's is its I/O database's, "no particular order" in the
// Dictionary.
func lexDevice(e *dclExpression, args []lexicalArg) (dclValue, error) {
	c := e.console

	env, err := c.lexicalEnvironment()
	if err != nil {
		return dclValue{}, err
	}

	pattern := args[0].str()

	class, byClass, err := deviceCode("DC$_", args[1])
	if err != nil {
		return dclValue{}, err
	}

	devType, byType, err := deviceCode("DT$_", args[2])
	if err != nil {
		return dclValue{}, err
	}

	if byType && !byClass {
		return dclValue{}, vmserrors.New(vmserrors.CLI_ARGREQ)
	}

	selection := fmt.Sprintf("%s\x00%d\x00%v\x00%d\x00%v", strings.ToUpper(pattern), class, byClass, devType, byType)
	id := args[3].int()

	if c.deviceStreams == nil {
		c.deviceStreams = map[int32]*deviceStream{}
	}

	stream := c.deviceStreams[id]
	if stream == nil || stream.selection != selection {
		stream = &deviceStream{selection: selection, devices: env.DeviceScan(pattern, class, devType, byClass, byType)}
		c.deviceStreams[id] = stream
	}

	if stream.next >= len(stream.devices) {
		delete(c.deviceStreams, id)

		return dclString(""), nil
	}

	stream.next++

	return dclString(stream.devices[stream.next-1]), nil
}

// deviceCode is F$DEVICE's device class or type argument as its code:
// the value of prefix and the name ("DC$_DISK"), and whether one was
// given (an argument left out, or "", selects any). A name with no code
// is CLI_IVKEYW.
func deviceCode(prefix string, arg lexicalArg) (code uint32, given bool, err error) {
	name := strings.ToUpper(strings.TrimSpace(arg.str()))
	if name == "" {
		return 0, false, nil
	}

	code, ok := vmsdef.Symbols[prefix+name]
	if !ok {
		return 0, false, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, name)
	}

	return code, true, nil
}

// fileItem returns one of F$FILE_ATTRIBUTES's items for a file.
type fileItem func(c *Interpreter, a rms.FileAttributes) dclValue

// fileFlag, fileInt, and fileTime make the common kinds of item: a truth
// ("TRUE" or "FALSE"), an integer, and a date and time, written as
// $ASCTIM writes it ("12-OCT-2026 14:03:10.25"; a time never set is the
// base time, "17-NOV-1858 00:00:00.00").
func fileFlag(f func(a rms.FileAttributes) bool) fileItem {
	return func(_ *Interpreter, a rms.FileAttributes) dclValue { return dclTrueFalse(f(a)) }
}

func fileInt[T uint8 | uint16 | uint32 | int](f func(a rms.FileAttributes) T) fileItem {
	return func(_ *Interpreter, a rms.FileAttributes) dclValue { return dclInteger(int32(f(a))) }
}

func fileTime(f func(a rms.FileAttributes) uint64) fileItem {
	return func(_ *Interpreter, a rms.FileAttributes) dclValue {
		text, _ := corevms.FormatTime(f(a), false)

		return dclString(text)
	}
}

// fileFormats and fileOrganizations are RFM's and ORG's values, by the
// record format's and the organization's codes.
var (
	fileFormats       = []string{"UDF", "FIX", "VAR", "VFC", "STM", "STMLF", "STMCR"}
	fileOrganizations = []string{"SEQ", "REL", "IDX"}
)

// fileItems are F$FILE_ATTRIBUTES's keywords (the DCL Dictionary's Table
// DCLI-5, without PRESHELVED, which is Alpha's), and what each returns:
// the file header's fields, as rms.FileAttributes has them, and an indexed
// file's keys, areas, and prolog level (NOK, NOA, PVN; Phase 88). What an
// ODS-2 volume in govax has no counterpart for is answered as a plain
// sequential file would answer it (unconfirmed against VMS: KNOWN,
// MOVE, SHELVABLE, SHELVED, STORED_SEMANTICS, FILE_LENGTH_HINT; and
// BLS, 512, and DVI's form, the device's name as OPEN's logical name is
// equated to it).
var fileItems = map[string]fileItem{
	"AI":  fileFlag(rms.FileAttributes.AfterImage),
	"ALQ": fileInt(func(a rms.FileAttributes) uint32 { return a.Allocated }),
	"BDT": fileTime(func(a rms.FileAttributes) uint64 { return a.Backup }),
	"BI":  fileFlag(rms.FileAttributes.BeforeImage),
	"BKS": fileInt(func(a rms.FileAttributes) uint8 { return a.BucketSize }),
	"BLS": func(_ *Interpreter, a rms.FileAttributes) dclValue {
		if a.BlockSize != 0 {
			return dclInteger(int32(a.BlockSize))
		}

		return dclInteger(512)
	},
	"CBT": fileFlag(rms.FileAttributes.ContiguousBestTry),
	"CDT": fileTime(func(a rms.FileAttributes) uint64 { return a.Created }),
	"CTG": fileFlag(rms.FileAttributes.Contiguous),
	"DEQ": fileInt(func(a rms.FileAttributes) uint16 { return a.Extend }),
	"DID": func(_ *Interpreter, a rms.FileAttributes) dclValue { return dclString(a.DID) },

	"DIRECTORY": fileFlag(rms.FileAttributes.Directory),
	"DVI": func(c *Interpreter, a rms.FileAttributes) dclValue {
		if a.Device == "" {
			return dclString("")
		}

		return dclString(c.physicalDevice(a.Device))
	},
	"EDT":   fileTime(func(a rms.FileAttributes) uint64 { return a.Expires }),
	"EOF":   fileInt(rms.FileAttributes.Used),
	"ERASE": fileFlag(rms.FileAttributes.Erase),
	"FFB":   fileInt(func(a rms.FileAttributes) uint16 { return a.FirstFreeByte }),
	"FID":   func(_ *Interpreter, a rms.FileAttributes) dclValue { return dclString(a.FID) },

	"FILE_LENGTH_HINT": func(*Interpreter, rms.FileAttributes) dclValue { return dclString("(-1,-1)") },

	"FSZ":          fileInt(func(a rms.FileAttributes) uint8 { return a.FixedControl }),
	"GBC":          fileInt(func(a rms.FileAttributes) uint16 { return a.GlobalBuffers }),
	"GRP":          fileInt(func(a rms.FileAttributes) uint32 { return a.Owner >> 16 }),
	"JOURNAL_FILE": fileFlag(func(rms.FileAttributes) bool { return false }),
	"KNOWN":        fileFlag(func(rms.FileAttributes) bool { return false }),
	"LOCKED":       fileFlag(rms.FileAttributes.Locked),
	"LRL":          fileInt(func(a rms.FileAttributes) uint16 { return a.LongestRecord }),
	"MBM":          fileInt(func(a rms.FileAttributes) uint32 { return a.Owner & 0xFFFF }),
	"MOVE":         fileFlag(func(rms.FileAttributes) bool { return true }),
	"MRN":          fileInt(func(rms.FileAttributes) uint32 { return 0 }),
	"MRS":          fileInt(func(a rms.FileAttributes) uint16 { return a.RecordSize }),
	"NOA":          fileInt(func(a rms.FileAttributes) int { return a.Areas }),
	"NOBACKUP":     fileFlag(rms.FileAttributes.NoBackup),
	"NOK":          fileInt(func(a rms.FileAttributes) int { return a.Keys }),
	"ORG": func(_ *Interpreter, a rms.FileAttributes) dclValue {
		return dclString(codeName(fileOrganizations, a.Organization))
	},
	"PRO": func(_ *Interpreter, a rms.FileAttributes) dclValue { return dclString(a.ProtectionText()) },
	"PVN": fileInt(func(a rms.FileAttributes) int { return a.Prolog }),
	"RAT": func(_ *Interpreter, a rms.FileAttributes) dclValue {
		return dclString(recordAttributeName(a.RecordAttributes))
	},
	"RCK": fileFlag(rms.FileAttributes.ReadCheck),
	"RDT": fileTime(func(a rms.FileAttributes) uint64 { return a.Revised }),
	"RFM": func(_ *Interpreter, a rms.FileAttributes) dclValue {
		return dclString(codeName(fileFormats, a.Format))
	},
	"RU":  fileFlag(rms.FileAttributes.RecoveryUnit),
	"RVN": fileInt(func(a rms.FileAttributes) uint16 { return a.Revision }),

	"SHELVABLE":        fileFlag(func(rms.FileAttributes) bool { return true }),
	"SHELVED":          fileFlag(func(rms.FileAttributes) bool { return false }),
	"STORED_SEMANTICS": func(*Interpreter, rms.FileAttributes) dclValue { return dclString("") },

	"UIC": func(c *Interpreter, a rms.FileAttributes) dclValue {
		return dclString(c.RTL.OwnerText(a.Owner))
	},
	"VERLIMIT": func(_ *Interpreter, a rms.FileAttributes) dclValue {
		if a.VersionLimit == 0 {
			return dclInteger(32767)
		}

		return dclInteger(int32(a.VersionLimit))
	},
	"WCK": fileFlag(rms.FileAttributes.WriteCheck),
}

// codeName is names[code], or "" for a code past its end.
func codeName(names []string, code uint8) string {
	if int(code) < len(names) {
		return names[code]
	}

	return ""
}

// recordAttributeName is RAT's value for a file's record attributes
// (FAB$B_RAT): its carriage control, FTN, CR, or PRN, or "" for none.
func recordAttributeName(rat uint8) string {
	switch {
	case rat&vmsdefByte("FAB$M_FTN") != 0:
		return "FTN"
	case rat&vmsdefByte("FAB$M_CR") != 0:
		return "CR"
	case rat&vmsdefByte("FAB$M_PRN") != 0:
		return "PRN"
	}

	return ""
}

// vmsdefByte is the symbol name's value, as a byte mask.
func vmsdefByte(name string) uint8 { return uint8(vmsdef.Symbols[name]) }

// lexFileAttributes is F$FILE_ATTRIBUTES(filespec, item): an attribute
// of the one file filespec names (fileItems), read from its header
// (rms.Session.FileAttributes). A failure is its condition's message
// with the file specification, as it was given, as the segment. The
// conditions are VMS 7.1's (testdata/dcl211's X05): a name with
// wildcards is RMS$_WLD, a file or a directory that isn't there
// SS$_NOSUCHFILE, and a device that isn't there SS$_IVDEVNAM. A drive
// with no volume mounted, or with no disk in it, is SS$_DEVNOTMOUNT
// (testdata/dcl211b's X21 and Z99).
func lexFileAttributes(e *dclExpression, args []lexicalArg) (dclValue, error) {
	c := e.console

	if _, err := c.lexicalEnvironment(); err != nil {
		return dclValue{}, err
	}

	item, _, err := lexicalKeyword(fileItems, args[1])
	if err != nil {
		return dclValue{}, err
	}

	spec := strings.TrimSpace(args[0].str())

	attrs, err := c.ContainerSession.FileAttributes(spec)
	if err != nil {
		// A file the process's protection keeps it from opening is
		// SS$_NOPRIV, with the name as its segment, as VMS 7.1 said it
		// (the probe's A.4, answer 12); a directory it may not search,
		// RMS$_PRV (unconfirmed).
		if denied, ok := rms.IsDenied(err); ok {
			status := ssNoPriv
			if denied != nil && denied.Search {
				status = vmsdef.Symbols["RMS$_PRV"]
			}

			return dclValue{}, vmserrors.ConditionError{
				Status: status,
				Text:   c.statusText(status) + "\n" + vmserrors.SegmentLine(strings.ToUpper(spec)),
			}
		}

		status := ssAbort

		var fe *rms.DCLFileError

		switch failure := dclcmd.FileFailure(err, spec).(type) {
		case *dclcmd.FileProblem:
			// The process's session knows which devices the system has:
			// a drive with no volume mounted is RMS$_DNR, where a name
			// that no device has is RMS$_DEV.
			status = c.ContainerSession.Condition(err, spec, "", false).Status
		case interface{ Status() uint32 }:
			status = failure.Status()
		default:
			if errors.As(err, &fe) {
				status = fe.Status
			}
		}

		// The file system's own statuses, where RMS has one of its own
		// for the same thing. A device that isn't ready is "not
		// mounted", unless the system gave another reason (one
		// allocated to another user, SS$_DEVALLOC), which is then the
		// status (unconfirmed: the probes had no such device).
		switch status {
		case vmsdef.Symbols["RMS$_FNF"], vmsdef.Symbols["RMS$_DNF"]:
			status = vmsdef.Symbols["SS$_NOSUCHFILE"]
		case vmsdef.Symbols["RMS$_DEV"]:
			status = ssIvDevNam
		case vmsdef.Symbols["RMS$_DNR"]:
			status = vmsdef.Symbols["SS$_DEVNOTMOUNT"]

			if stv := c.ContainerSession.Condition(err, spec, "", false).STV; stv != 0 {
				status = stv
			}
		}

		// A host path keeps its case, which is part of the name.
		segment := strings.ToUpper(spec)
		if loc, sideErr := c.ContainerSession.Side(spec, false); sideErr == nil && loc.Host {
			segment = spec
		}

		return dclValue{}, vmserrors.ConditionError{
			Status: status,
			Text:   c.statusText(status) + "\n" + vmserrors.SegmentLine(segment),
		}
	}

	return item(c, attrs), nil
}

// dviItems are F$GETDVI's keywords: each $GETDVI item (by its name
// without DVI$_), written as corevms's item forms say in DCL's style
// (lexItemValue). init fills it from corevms.DVIItemNames. EXISTS says
// whether there is such a device.
var dviItems = map[string]func(data string, env *corevms.Environment) dclValue{}

func init() {
	for _, full := range corevms.DVIItemNames() {
		form := corevms.DVIItemForm(full, corevms.StyleDCL)

		dviItems[strings.TrimPrefix(full, "DVI$_")] = func(data string, env *corevms.Environment) dclValue {
			return lexItemValue(env, form, data)
		}
	}

	// EXISTS is answered before the device is looked up (lexGetDVI).
	dviItems["EXISTS"] = nil
}

// lexGetDVI is F$GETDVI(device-name, item): the item (dviItems) for the
// device, named as $GETDVI takes it (a device or a logical name for one).
// A name that is no device is SS$_NOSUCHDEV, except for EXISTS, which is
// then "FALSE"; one that can't be a device's name is SS$_IVDEVNAM. Both
// are shown with the name as its segment, as VMS 7.1 showed them
// (testdata/ppf71's subprocess, testdata/mnt191's A02).
// ssIvDevNam is SS$_IVDEVNAM.
var ssIvDevNam = vmsdef.Symbols["SS$_IVDEVNAM"]

// ssNoSuchDev is SS$_NOSUCHDEV.
var ssNoSuchDev = vmsdef.Symbols["SS$_NOSUCHDEV"]

// ssNoPriv is SS$_NOPRIV.
var ssNoPriv = vmsdef.Symbols["SS$_NOPRIV"]

func lexGetDVI(e *dclExpression, args []lexicalArg) (dclValue, error) {
	env, err := e.console.lexicalEnvironment()
	if err != nil {
		return dclValue{}, err
	}

	value, key, err := lexicalKeyword(dviItems, args[1])
	if err != nil {
		return dclValue{}, err
	}

	device := strings.TrimSpace(args[0].str())

	if key == "EXISTS" {
		_, status := env.DVIItem(device, "DVI$_DEVCLASS")

		return dclTrueFalse(status == 0), nil
	}

	data, status := env.DVIItem(device, "DVI$_"+key)
	if status == ssIvDevNam || status == ssNoSuchDev {
		return dclValue{}, vmserrors.ConditionError{
			Status: status,
			Text:   e.console.statusText(status) + "\n" + vmserrors.SegmentLine(strings.ToUpper(device)),
		}
	}

	if status != 0 {
		return dclValue{}, e.console.statusFailure(status)
	}

	// A device no process owns has an empty PID, as VMS 7.1's idle
	// terminal units had (testdata/usr144's case D04), not 00000000.
	if key == "PID" && data == "\x00\x00\x00\x00" {
		return dclString(""), nil
	}

	return value(data, env), nil
}
