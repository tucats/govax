package corevms

import (
	"os"
	"strings"
)

// The node's names (docs/planning/PHASE-188 - node name.md). A VMS
// system has two: its SCSNODE name, which $GETSYI's SYI$_NODENAME gives
// and which full device names carry ("_GOVAX$DUA1:"), and the TCP/IP
// host name LIB$GET_HOSTNAME gives. govax gives both the same name, in
// upper case: the configuration key vax.node.name's, or without it the
// host computer's short name (HostNodeName), so that a deployment can
// name its node without showing the host's name. A System no one names
// (a test's) is GOVAX, its host name the host's (hostLabel).

// NodeNameSetting is the configuration key that names the node:
// internal/machine reads it into the System.
const NodeNameSetting = "vax.node.name"

// MaxNodeName is the longest node name: SYI$_NODENAME's buffer holds
// "up to 15 characters" (VSI's system services manual).
const MaxNodeName = 15

// ParseNodeName checks a node name vax.node.name gives: 1 to MaxNodeName
// letters, digits, and underscores, at least one a letter. It returns the
// name in upper case, as VMS keeps a node's name, and false for any other
// value. A "$" or "-" is refused because a node's name is the prefix of
// a full device name, "_NODE$DUA1:", which neither may be part of.
func ParseNodeName(value string) (string, bool) {
	name := strings.ToUpper(strings.TrimSpace(value))
	if name == "" || len(name) > MaxNodeName {
		return "", false
	}

	letter := false

	for i := 0; i < len(name); i++ {
		switch ch := name[i]; {
		case ch >= 'A' && ch <= 'Z':
			letter = true
		case ch >= '0' && ch <= '9', ch == '_':
		default:
			return "", false
		}
	}

	if !letter {
		return "", false
	}

	return name, true
}

// HostNodeName is the node name the host computer's name gives when
// vax.node.name gives none: its short name (hostLabel), in upper case,
// a "-" (which a host name may have and a node name may not) made "_",
// any other character a node name may not have left out, and cut to
// MaxNodeName characters. "BabyGrand.local" is BABYGRAND, "build-01"
// BUILD_01. A host that won't say, or whose name leaves no valid node
// name, gives GOVAX.
func HostNodeName() string {
	return nodeNameFromHost(hostLabel())
}

// nodeNameFromHost is HostNodeName for the host label given.
func nodeNameFromHost(label string) string {
	var b strings.Builder

	for _, ch := range strings.ToUpper(label) {
		switch {
		case ch == '-':
			b.WriteByte('_')
		case ch >= 'A' && ch <= 'Z', ch >= '0' && ch <= '9', ch == '_':
			b.WriteRune(ch)
		}

		if b.Len() == MaxNodeName {
			break
		}
	}

	if name, ok := ParseNodeName(b.String()); ok {
		return name
	}

	return nominalNodeName
}

// SetNodeName names the node: its SCSNODE name (NodeName) and its TCP/IP
// host name (HostName) are both name in upper case, so that $GETSYI,
// full device names, and LIB$GET_HOSTNAME all say the same ("Dev1" is
// DEV1 everywhere).
func (sys *System) SetNodeName(name string) {
	sys.NodeName = strings.ToUpper(name)
	sys.HostName = sys.NodeName
}

// hostLabel is the host computer's name up to its first ".", the name a
// VMS node with TCP/IP gives for itself through LIB$GET_HOSTNAME
// (docs/planning/PHASE-159 - WHAT utility.md, question 2): "BabyGrand"
// for BabyGrand.local. It is "" when the host won't say.
func hostLabel() string {
	name, err := os.Hostname()
	if err != nil {
		return ""
	}

	label, _, _ := strings.Cut(name, ".")

	return label
}
