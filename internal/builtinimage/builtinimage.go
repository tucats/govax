package builtinimage

import (
	"strings"

	"github.com/tucats/govax/internal/dclshr"
	"github.com/tucats/govax/internal/ftnrtl"
	"github.com/tucats/govax/internal/jsonrtl"
	"github.com/tucats/govax/internal/plirtl"
	"github.com/tucats/govax/internal/rtlimage"
)

// Image is one shareable image built into govax.
type Image struct {
	// Name is the image's name, as a program's list of shareable images
	// names it (FTNRTL).
	Name string

	// Prefix starts every routine's name the image defines (FTN$): LINK
	// asks the image about a name only if it starts with it.
	Prefix string

	// Bytes returns the image's contents. They are shared: the caller
	// must not change them.
	Bytes func() []byte
}

// Images are the shareable images built into govax, in the order LINK
// asks them about a name.
var Images = []Image{
	{Name: ftnrtl.Name, Prefix: "FTN$", Bytes: func() []byte { data, _ := ftnrtl.Image(ftnrtl.Name); return data }},
	{Name: plirtl.Name, Prefix: "PLIG$", Bytes: func() []byte { data, _ := plirtl.Image(plirtl.Name); return data }},
	{Name: dclshr.Name, Prefix: "DCL$", Bytes: func() []byte { data, _ := dclshr.Image(dclshr.Name); return data }},
	{Name: jsonrtl.Name, Prefix: jsonrtl.Prefix, Bytes: func() []byte { data, _ := jsonrtl.Image(jsonrtl.Name); return data }},
}

// Find returns the contents of the built-in image name (in any case), and
// true, or false if govax carries no image of that name: one of Images,
// or a run-time library image (internal/rtlimage). It is a shareable
// image locator's last place to look (rms.ImageLocator.Builtin).
func Find(name string) ([]byte, bool) {
	name = strings.TrimSpace(name)

	for _, image := range Images {
		if strings.EqualFold(name, image.Name) {
			return image.Bytes(), true
		}
	}

	return rtlimage.Image(name)
}
