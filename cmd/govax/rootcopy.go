package main

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/tucats/gopackages/app-cli/settings"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// A profile copied from another (docs/planning/PHASE-173 - profile
// roots.md, Decision 10). "govax -p NEW config copy OLD" is gopackages'
// command: NEW's settings become OLD's. govax registers
// copyProfileSettings to see them first, and leaves out what would make
// the two profiles one system: vax.root, and a key that names one of the
// system's own files by a path that doesn't depend on the root (an
// absolute path, or one from "~/"). A relative path is copied: it is
// from the new profile's root, so it names a file of the new system's.

// systemFileKeys are the keys that name one of a system's own files, which
// two systems must not share.
var systemFileKeys = []string{
	"vax.default.system.file",
	"vax.authorization.file",
	"vax.queue.file",
	hostKeyKey,
	"vax.default.volume.file",
}

// copyProfileSettings is the hook "config copy" runs (settings.CopyHook),
// each key it leaves out said on out (NOTCOPIED).
func copyProfileSettings(out io.Writer) settings.CopyHook {
	return func(_, _ string, items map[string]string) (map[string]string, error) {
		for _, key := range notCopied(items) {
			value := strings.TrimSpace(items[key])
			delete(items, key)
			fmt.Fprintln(out, "%"+vmserrors.New(vmserrors.GOVAX_NOTCOPIED, key, rms.QuoteHost(value)).Error())
		}

		return items, nil
	}
}

// notCopied are the keys of items that a copy leaves out, in order:
// vax.root, and each of systemFileKeys whose path doesn't depend on the
// root.
func notCopied(items map[string]string) []string {
	var keys []string

	if strings.TrimSpace(items[rootKey]) != "" {
		keys = append(keys, rootKey)
	}

	for _, key := range systemFileKeys {
		value := strings.TrimSpace(items[key])

		switch {
		case value == "", strings.EqualFold(value, dclcmd.NoSystemVolume):
			continue
		case value == "~", strings.HasPrefix(value, "~/"), filepath.IsAbs(value):
			keys = append(keys, key)
		}
	}

	return keys
}
