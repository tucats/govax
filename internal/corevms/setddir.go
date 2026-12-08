package corevms

import (
	"strings"

	"github.com/tucats/govax/internal/vmsdef"
)

// rmsDIR is RMS$_DIR, "error in directory name", $SETDDIR's status for a
// new default directory that isn't one.
var rmsDIR = vmsdef.Symbols["RMS$_DIR"]

// serviceSysSetddir is SYS$SETDDIR, Set Default Directory (System
// Services Reference Manual):
//
//	SYS$SETDDIR [new-dir-addr] ,[length-addr] ,[cur-dir-addr]
//
// It writes the process's default directory, the directory part alone
// ("[USER.WORK]", as F$DIRECTORY gives it; the device is SYS$DISK's), to
// the buffer cur-dir-addr's descriptor describes, and its length to the
// word at length-addr, either if given; then makes the string
// new-dir-addr's descriptor describes, if given, the new default
// directory, as SET DEFAULT [dir] does. The current directory written is
// the one before the change, as $SETDFPROT trades its codes (unconfirmed).
//
// The manual says the new string must be a directory alone, no device or
// file name, and that it is checked for correct syntax: one that isn't a
// bracketed directory, or that SET DEFAULT refuses, is RMS$_DIR, nothing
// changed. An argument the service can't read or write is RMS$_IAL. A
// current directory longer than its buffer is cut short (unconfirmed:
// the manual gives no status for it). There are no $SETDDIR_S or _G
// macros: a program calls the service itself.
func serviceSysSetddir(env *Environment, argv []uint32) (uint32, error) {
	newAddr, lenAddr, curAddr := optArg(argv, 0), optArg(argv, 1), optArg(argv, 2)

	current := "[000000]"
	if env.Session != nil {
		current = env.Session.DefaultDirectory()
	}

	var newDir string

	if newAddr != 0 {
		text, ok, err := strGet(env, newAddr, 255)
		if err != nil || !ok {
			return rmsIAL, nil
		}

		newDir = strings.TrimSpace(text)
		if !bracketedDirectory(newDir) || env.Session == nil {
			return rmsDIR, nil
		}
	}

	written := uint16(len(current))

	if curAddr != 0 {
		n, _, err := storeDescriptor(env, curAddr, current)
		if err != nil {
			return rmsIAL, nil
		}

		written = n
	}

	if lenAddr != 0 {
		if err := env.mem.StoreWord(env.cpu, lenAddr, written); err != nil {
			return rmsIAL, nil
		}
	}

	if newAddr != 0 {
		if err := env.Session.SetDefault(newDir); err != nil {
			return rmsDIR, nil
		}
	}

	return rmsNormal, nil
}

// bracketedDirectory reports whether text is a directory alone: "[...]"
// or "<...>", its closing bracket last.
func bracketedDirectory(text string) bool {
	if len(text) < 2 {
		return false
	}

	open, last := text[0], text[len(text)-1]

	return (open == '[' && last == ']' || open == '<' && last == '>') &&
		!strings.ContainsAny(text[1:len(text)-1], "[]<>")
}

func registerDefaultDirectoryServices(t *ServiceTable) {
	t.Register("SYS$SETDDIR", serviceSysSetddir)
}
