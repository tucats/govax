package corevms

import (
	"os"
	"strings"
)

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
