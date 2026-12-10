package anldisk

import (
	"strings"

	"github.com/tucats/govax/internal/vmsdef"
)

// Code is the finding's condition value: its ANALDISK message's.
func (f Finding) Code() uint32 {
	code, _ := vmsdef.AnaldiskCode(f.Ident)

	return code
}

// Message is the finding as VMS shows it: its message, then each reason
// and its system status on lines of their own, each starting with "-":
//
//	%ANALDISK-W-BADDIR, directory [ODD] has invalid format
//	-ANALDISK-I-BAD_DIRSIZE, directory record has invalid size
func (f Finding) Message() string {
	var b strings.Builder

	b.WriteString("%")
	b.WriteString(vmsdef.FormatMessage(f.Code(), f.Args...))

	for _, reason := range f.Reasons {
		code, _ := vmsdef.AnaldiskCode(reason)
		b.WriteString("\n-")
		b.WriteString(vmsdef.FormatMessage(code))
	}

	if f.Status != 0 {
		b.WriteString("\n-")
		b.WriteString(vmsdef.FormatMessage(f.Status))
	}

	return b.String()
}

// FatalMessage is a fatal error's message.
func (e *FatalError) Message() string {
	code, _ := vmsdef.AnaldiskCode(e.Ident)

	text := "%" + vmsdef.FormatMessage(code, e.Args...)
	if e.Status != 0 {
		text += "\n-" + vmsdef.FormatMessage(e.Status)
	}

	return text
}
