package build

import (
	"io/fs"
	"testing"

	"github.com/tucats/govax/internal/buildver"
	"github.com/tucats/govax/internal/rtlimage"
)

// TestCommittedImages: each library's committed image is what its
// committed sources build. If it fails, run "go generate
// ./internal/rtlimage" and commit the images.
func TestCommittedImages(t *testing.T) {
	t.Parallel()

	for _, lib := range rtlimage.Libraries {
		committed, err := fs.ReadFile(rtlimage.Files, lib.ImageFile())
		if err != nil {
			t.Errorf("%s: %v", lib.Name, err)

			continue
		}

		// The committed image built again with the version it names
		// (buildver.Committed), so a new govax build breaks nothing.
		built, err := buildver.Committed(committed, func(version string) ([]byte, error) {
			return Build(rtlimage.Files, lib, version)
		})
		if err != nil {
			t.Errorf("%s: %v", lib.Name, err)

			continue
		}

		if string(built) != string(committed) {
			t.Errorf("%s: %s isn't what its sources build: run go generate ./internal/rtlimage", lib.Name, lib.ImageFile())
		}
	}
}
