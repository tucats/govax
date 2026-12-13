package machine

import (
	"bytes"
	"errors"
	"io"
	"os"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// OpenImage is ReadImage for an image that's mapped rather than copied
// (docs/planning/PHASE-66 - mapped image activation.md, subtask 2): it finds the
// image file fn by the same rules, and returns its bytes (for the
// header, the ISDs, and the debug symbols) with the file held open as
// the page source its sections read their pages from. An image on a
// mounted volume is accessed for reading, others allowed to read it but
// not write it (rms.Session.AccessImage); a host image is an open host
// file (corevms.HostPageSource), its writers not stopped.
//
// The caller hands the source to the sections it maps, then lets it go
// with corevms.System.ReleaseSource, which leaves it open for as long as
// a section uses it.
func (m *Machine) OpenImage(fn string, main bool) ([]byte, corevms.PageSource, error) {
	data, src, _, err := m.openImage(fn, main)

	return data, src, err
}

// openImage is OpenImage, also returning where the image was found.
func (m *Machine) openImage(fn string, main bool) ([]byte, corevms.PageSource, imageSpec, error) {
	return m.openImageIn(m.Hooks.Session(), fn, main)
}

// openImageIn is openImage with a main image found through s, the
// session of the process it goes into (ImageProcess.mainSession).
func (m *Machine) openImageIn(s *rms.Session, fn string, main bool) ([]byte, corevms.PageSource, imageSpec, error) {
	if !main {
		p := m.images()

		found, err := p.findShareable(fn)
		if err != nil {
			return nil, nil, imageSpec{}, err
		}

		return p.openShareable(found)
	}

	if main && s != nil {
		loc, err := s.Locate(fn, m.runHost)
		if err != nil {
			return nil, nil, imageSpec{}, err
		}

		if !loc.Host {
			a, data, found, err := s.AccessImage(s.ImageLocation(loc))

			var notFound *rms.NotFoundError
			if errors.As(err, &notFound) {
				return nil, nil, imageSpec{}, vmserrors.New(vmserrors.RMS_IMAGENOTFOUND, fn)
			}

			if err != nil {
				return nil, nil, imageSpec{}, err
			}

			return data, a, imageSpec{Name: found.Physical}, nil
		}
	}

	path, ok := m.findImage(fn)
	if !ok {
		return nil, nil, imageSpec{}, vmserrors.New(vmserrors.RMS_IMAGENOTFOUND, fn)
	}

	data, src, err := openHostImage(path)

	return data, src, hostImageSpec(path), err
}

// openHostImage opens the host file at path as an image's page source,
// returning its contents too.
func openHostImage(path string) ([]byte, corevms.PageSource, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}

	data, err := io.ReadAll(f)
	if err != nil {
		_ = f.Close()

		return nil, nil, err
	}

	return data, corevms.NewHostPageSource(f, int64(len(data)), f), nil
}

// openShareable opens the shareable image found as OpenImage opens an
// image. An image built into govax is its own page source, in memory.
func (p *ImageProcess) openShareable(found rms.FoundImage) ([]byte, corevms.PageSource, imageSpec, error) {
	loc := found.Location

	if found.Builtin != nil {
		data := found.Builtin

		return data, corevms.NewHostPageSource(bytes.NewReader(data), int64(len(data)), nil), imageSpec{Name: loc.Name}, nil
	}

	if loc.Host {
		data, src, err := openHostImage(loc.Name)

		return data, src, hostImageSpec(loc.Name), err
	}

	a, data, located, err := p.session().AccessImage(loc)
	if err != nil {
		return nil, nil, imageSpec{}, err
	}

	return data, a, imageSpec{Name: located.Physical}, nil
}
