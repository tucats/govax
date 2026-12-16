package librtl

import (
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmsdef"
)

// LIB$GET_HOSTNAME and the node name routines (docs/planning/PHASE-158 -
// rounding out LIB.md, S.5, D.9; V.15, V.24, V.35).
//
// The node name routines ask the network's name service about a node's
// name. govax has no network; it answers as VMS 7.1 did on the probe's
// VAX, a DECnet-Plus node with no name service but its own (the author's
// choice, question 3): the node's full name is "LOCAL:." and its SCSNODE
// name (SYI$_NODENAME, GOVAX unless the System says otherwise), and the
// only names the service knows are the node's own, in three forms, any
// case: GOVAX, LOCAL:.GOVAX, and .GOVAX. Any other name, a valid
// DECnet Phase IV name or not, with quotation marks, an access control
// string, or "::", is IPC-E-BCKTRNSFAIL, returned, as 7.1's name service
// answered. An empty name is LIB$_INVARG in every routine.
//
// LIB$GET_HOSTNAME asks the TCP/IP stack for the node's host name: govax
// gives System.HostName, the node name (vax.node.name's, or the host
// computer's short name; docs/planning/PHASE-188 - node name.md). With
// none it answers as 7.1 did with no TCP/IP stack (Phase 158's V.15).

var (
	libNoHosNam  = vmsdef.LibrarySymbols["LIB$_NOHOSNAM"]
	libNodTooLng = vmsdef.LibrarySymbols["LIB$_NODTOOLNG"]
)

// maxNodespec is how long BUILD_NODESPEC's quoted primary name may be.
const maxNodespec = 1024

// nodeFullName is the node's own full name, "LOCAL:." and its SCSNODE
// name.
func nodeFullName(env *corevms.Environment) string {
	return "LOCAL:." + strings.ToUpper(env.NodeName)
}

// knownNode reports whether the name service knows name: whether it is
// one of the node's own names (nodeFullName), "LOCAL:.node", ".node",
// or "node", in any case.
func knownNode(env *corevms.Environment, name string) bool {
	node := strings.ToUpper(env.NodeName)

	switch strings.ToUpper(name) {
	case node, "." + node, "LOCAL:." + node:
		return node != ""
	}

	return false
}

// nodeName reads a node name argument: the string the descriptor at addr
// describes; LIB$_INVARG for none or an empty one.
func nodeName(env *corevms.Environment, addr uint32) (string, uint32, error) {
	if addr == 0 {
		return "", libInvArg, nil
	}

	name, err := readString(env, addr)
	if err != nil {
		return "", 0, err
	}

	if name == "" {
		return "", libInvArg, nil
	}

	return name, 0, nil
}

// optionalWordArg is the word an optional by-reference argument points
// to, 0 when it is omitted.
func optionalWordArg(env *corevms.Environment, addr uint32) (uint16, error) {
	if addr == 0 {
		return 0, nil
	}

	return env.Memory().LoadWord(env.CPU(), addr)
}

// putNodeResult writes s to the output string at out, its length to the
// word at length if that isn't 0: SS$_NORMAL, or LIB$_STRTRU when s
// didn't fit (or truncated says it was cut already).
func putNodeResult(env *corevms.Environment, out, length uint32, s string, truncated bool) (uint32, error) {
	stored, cut, err := writeString(env, out, s)
	if err != nil {
		return stringFailure(env, err)
	}

	if err := storeOptionalWord(env, length, uint16(stored)); err != nil {
		return memoryFault(env, writing(err))
	}

	if cut || truncated {
		return libStrTru, nil
	}

	return ssNormal, nil
}

// libGetHostname is LIB$GET_HOSTNAME:
//
//	LIB$GET_HOSTNAME hostname.wt.dx [,resultant-length.wwu.r] [,flags.rlu.v]
//
// The node's TCP/IP name, System.HostName, written as a string is, with
// flags 0, 1, or none; any other flag LIB$_INVARG. The parsable form
// (flags 1) is the same name: a host's label has nothing in it to quote
// (unconfirmed; the probe's VAX had no TCP/IP). With no host name,
// LIB$_NOHOSNAM, nothing written, with flags 0 or none, and with flags 1
// an empty name, length 0, and SS$_NORMAL, as VMS 7.1 answered with no
// IP stack (Phase 158's V.15).
func libGetHostname(env *corevms.Environment, argv []uint32) (uint32, error) {
	if tooFewArgs(argv, 1) || len(argv) > 3 {
		return libWroNumArg, nil
	}

	flags := arg(argv, 2)
	switch {
	case flags&^1 != 0:
		return libInvArg, nil
	case flags == 0 && env.HostName == "":
		return libNoHosNam, nil
	}

	return putNodeResult(env, arg(argv, 0), arg(argv, 1), env.HostName, false)
}

// libExpandNodename is LIB$EXPAND_NODENAME:
//
//	LIB$EXPAND_NODENAME nodename.rt.dx, fullname.wt.dx [,resultant-length.wwu.r]
//
// The node's full name for one of its own names (LOCAL:.GOVAX).
func libExpandNodename(env *corevms.Environment, argv []uint32) (uint32, error) {
	return knownNodeRoutine(env, argv, nodeFullName)
}

// libCompressNodename is LIB$COMPRESS_NODENAME:
//
//	LIB$COMPRESS_NODENAME nodename.rt.dx, compressed.wt.dx [,resultant-length.wwu.r]
//
// The node's short name for one of its own names (GOVAX).
func libCompressNodename(env *corevms.Environment, argv []uint32) (uint32, error) {
	return knownNodeRoutine(env, argv, func(env *corevms.Environment) string { return strings.ToUpper(env.NodeName) })
}

// knownNodeRoutine is EXPAND_NODENAME and COMPRESS_NODENAME: the name
// form gives for a name the service knows, written to the second
// argument with its length to the third; IPC-E-BCKTRNSFAIL, nothing
// written, for any other.
func knownNodeRoutine(env *corevms.Environment, argv []uint32, form func(*corevms.Environment) string) (uint32, error) {
	if tooFewArgs(argv, 2) || len(argv) > 3 {
		return libWroNumArg, nil
	}

	name, status, err := nodeName(env, arg(argv, 0))
	if err != nil || status != 0 {
		return failedRead(env, status, err)
	}

	if !knownNode(env, name) {
		return vmsdef.IPCBckTrnsFail, nil
	}

	if arg(argv, 1) == 0 {
		return libInvArg, nil
	}

	return putNodeResult(env, arg(argv, 1), arg(argv, 2), form(env), false)
}

// failedRead is a node name argument's failure: its status, or the
// string error's.
func failedRead(env *corevms.Environment, status uint32, err error) (uint32, error) {
	if err != nil {
		return stringFailure(env, err)
	}

	return status, nil
}

// libGetFullnameOffset is LIB$GET_FULLNAME_OFFSET:
//
//	LIB$GET_FULLNAME_OFFSET nodename.rt.dx, offset.wwu.r
//
// Where in the name the node's own name starts: 0 for every name, as
// VMS 7.1's was (V.24, V.35), known to the service or not.
func libGetFullnameOffset(env *corevms.Environment, argv []uint32) (uint32, error) {
	if len(argv) != 2 {
		return libWroNumArg, nil
	}

	if _, status, err := nodeName(env, arg(argv, 0)); err != nil || status != 0 {
		return failedRead(env, status, err)
	}

	if arg(argv, 1) == 0 {
		return libInvArg, nil
	}

	if err := env.Memory().StoreWord(env.CPU(), arg(argv, 1), 0); err != nil {
		return memoryFault(env, writing(err))
	}

	return ssNormal, nil
}

// outputWidth is FIT_NODENAME's and TRIM_FULLNAME's width: the word
// argument at addr, or with none (or 0) the output string's length.
func outputWidth(env *corevms.Environment, addr, out uint32) (int, error) {
	w, err := optionalWordArg(env, addr)
	if err != nil || w != 0 {
		return int(w), err
	}

	d, err := readDescriptor(env, out)
	if err != nil {
		return 0, err
	}

	return int(d.length), nil
}

// cut is s cut to width characters, and whether it was.
func cut(s string, width int) (string, bool) {
	if len(s) > width {
		return s[:width], true
	}

	return s, false
}

// libFitNodename is LIB$FIT_NODENAME:
//
//	LIB$FIT_NODENAME nodename.rt.dx, output-buffer.wt.dx
//	                 [,max-length.rwu.r] [,resultant-length.wwu.r]
//
// The name in at most max-length characters (the buffer's length when
// it's omitted): a name the service knows as its short name if that
// fits, else its full name cut to the width; any other name as given,
// cut to the width. A name cut is LIB$_STRTRU. VMS 7.1 fit SIMVAX in 4
// characters as "LOCA" (V.24).
func libFitNodename(env *corevms.Environment, argv []uint32) (uint32, error) {
	if tooFewArgs(argv, 2) || len(argv) > 4 {
		return libWroNumArg, nil
	}

	name, status, err := nodeName(env, arg(argv, 0))
	if err != nil || status != 0 {
		return failedRead(env, status, err)
	}

	width, err := outputWidth(env, arg(argv, 2), arg(argv, 1))
	if err != nil {
		return stringFailure(env, err)
	}

	if knownNode(env, name) {
		name = strings.ToUpper(env.NodeName)
		if len(name) > width {
			name = nodeFullName(env)
		}
	}

	fitted, truncated := cut(name, width)

	return putNodeResult(env, arg(argv, 1), arg(argv, 3), fitted, truncated)
}

// libTrimFullname is LIB$TRIM_FULLNAME:
//
//	LIB$TRIM_FULLNAME fullname.rt.dx, trimmed-nodename.wt.dx
//	                  [,output-width.rwu.r] [,resultant-length.wwu.r]
//
// The name as given, its case kept, cut to output-width (the buffer's
// length when it's omitted), LIB$_STRTRU when it was cut: VMS 7.1 cut
// "LOCAL:.SIMVAX" to "LOCAL:" (V.24).
func libTrimFullname(env *corevms.Environment, argv []uint32) (uint32, error) {
	if tooFewArgs(argv, 2) || len(argv) > 4 {
		return libWroNumArg, nil
	}

	name, status, err := nodeName(env, arg(argv, 0))
	if err != nil || status != 0 {
		return failedRead(env, status, err)
	}

	width, err := outputWidth(env, arg(argv, 2), arg(argv, 1))
	if err != nil {
		return stringFailure(env, err)
	}

	trimmed, truncated := cut(name, width)

	return putNodeResult(env, arg(argv, 1), arg(argv, 3), trimmed, truncated)
}

// libCompareNodename is LIB$COMPARE_NODENAME:
//
//	LIB$COMPARE_NODENAME nodename1.rt.dx, nodename2.rt.dx, comparison-result.wlu.r
//
// Whether two names are the same node: comparison-result 0 if they are,
// 1 if not. Each name is expanded first, so a name the service doesn't
// know is IPC-E-BCKTRNSFAIL, even compared with itself (V.24, V.35).
// The result is 1 until the comparison is made, a failure's included.
func libCompareNodename(env *corevms.Environment, argv []uint32) (uint32, error) {
	if len(argv) != 3 {
		return libWroNumArg, nil
	}

	result := arg(argv, 2)
	if result == 0 {
		return libInvArg, nil
	}

	mem, cpu := env.Memory(), env.CPU()

	if err := mem.StoreLongword(cpu, result, 1); err != nil {
		return memoryFault(env, writing(err))
	}

	var names [2]string

	for i := range names {
		name, status, err := nodeName(env, arg(argv, i))
		if err != nil || status != 0 {
			return failedRead(env, status, err)
		}

		names[i] = name
	}

	for _, name := range names {
		if !knownNode(env, name) {
			return vmsdef.IPCBckTrnsFail, nil
		}
	}

	// Both are the node's own: the same node.
	if err := mem.StoreLongword(cpu, result, 0); err != nil {
		return memoryFault(env, writing(err))
	}

	return ssNormal, nil
}

// libBuildNodespec is LIB$BUILD_NODESPEC:
//
//	LIB$BUILD_NODESPEC primary-nodename.rt.dx, nodespec.wt.dx
//	                   [,acs.rt.dx] [,secondary-nodename.rt.dx]
//	                   [,nodespec-length.wwu.r]
//
// A node specification: the primary name, quoted if it holds a
// quotation mark, a blank, or "::" (each quotation mark in it doubled),
// then the access control string as given, "::", and the secondary name
// (V.24, V.35). A quoted primary name past 1024 characters is
// LIB$_NODTOOLNG.
func libBuildNodespec(env *corevms.Environment, argv []uint32) (uint32, error) {
	if tooFewArgs(argv, 2) || len(argv) > 5 {
		return libWroNumArg, nil
	}

	primary, status, err := nodeName(env, arg(argv, 0))
	if err != nil || status != 0 {
		return failedRead(env, status, err)
	}

	if strings.ContainsAny(primary, "\" ") || strings.Contains(primary, "::") {
		primary = `"` + strings.ReplaceAll(primary, `"`, `""`) + `"`
	}

	if len(primary) > maxNodespec {
		return libNodTooLng, nil
	}

	acs, err := optionalText(env, arg(argv, 2), "")
	if err != nil {
		return stringFailure(env, err)
	}

	secondary, err := optionalText(env, arg(argv, 3), "")
	if err != nil {
		return stringFailure(env, err)
	}

	return putNodeResult(env, arg(argv, 1), arg(argv, 4), primary+acs+"::"+secondary, false)
}
