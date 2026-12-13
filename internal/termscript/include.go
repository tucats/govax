package termscript

import (
	"fmt"
	"os"
	"path/filepath"
)

// HostIncluder is the Includer a script uses unless it is given another:
// an INCLUDE names a file on the host, found from the directory of the
// file that includes it unless its name is absolute. These are files the
// person running govax names, read before anything boots, as the script
// itself is; they are never VMS's files.
func HostIncluder(name, from string) (string, string, error) {
	path := name
	if !filepath.IsAbs(name) {
		path = filepath.Join(filepath.Dir(from), name)
	}

	src, err := os.ReadFile(path)
	if err != nil {
		return "", "", fmt.Errorf("the included file %s can't be read", name)
	}

	return path, string(src), nil
}
