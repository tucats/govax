package main

import (
	"fmt"
	"os"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/jsonrtl"
	"github.com/tucats/govax/internal/jsonrtl/build"
)

func main() {
	// go generate runs a command in the directory of the file that names
	// it, internal/jsonrtl, so the sources are in ".". Reading them from
	// the directory, and not from the embedded copy, builds from the
	// sources as they are now.
	//
	// buildver.Generate writes the image only if it changed, and names the
	// govax build in cmd/govax/tools/buildver.txt. If the committed image
	// is what the sources build with the version that it names, it stays.
	if _, err := buildver.Generate(jsonrtl.ImageFile, func(version string) ([]byte, error) {
		return build.Build(os.DirFS("."), version)
	}); err != nil {
		fmt.Fprintf(os.Stderr, "mkjsonrtl: %v\n", err)
		os.Exit(1)
	}

	// The message file, JSONMSG.EXE, by the same rule.
	if _, err := buildver.Generate(jsonrtl.MessageFile, func(version string) ([]byte, error) {
		return build.BuildMessageFile(os.DirFS("."), version)
	}); err != nil {
		fmt.Fprintf(os.Stderr, "mkjsonrtl: %v\n", err)
		os.Exit(1)
	}
}
