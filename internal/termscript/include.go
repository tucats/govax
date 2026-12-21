package termscript

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/tucats/govax/internal/hostpath"
)

// hostFrom is a host path a script or probe names, as a person writes
// one: a leading "~" a home directory (internal/hostpath's rules, by
// host), a relative path from dir, and "/" the host's separator. A "~"
// whose home can't be found is left as it is, for the open to report.
func hostFrom(dir, name string) string {
	path, err := hostpath.From(dir, filepath.FromSlash(name))
	if err != nil {
		return name
	}

	return path
}

// HostIncluder is the Includer a script uses unless it is given another:
// an INCLUDE names a file on the host, found from the directory of the
// file that includes it unless its name is absolute or starts with "~"
// (hostFrom). These are files the person running govax names, read
// before anything boots, as the script itself is; they are never VMS's
// files.
func HostIncluder(name, from string) (string, string, error) {
	path := hostFrom(filepath.Dir(from), name)

	src, err := os.ReadFile(path)
	if err != nil {
		return "", "", fmt.Errorf("the included file %s can't be read", name)
	}

	return path, string(src), nil
}
