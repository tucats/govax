//go:build !unix

package browsertest

import "errors"

// lockSafari: Safari is macOS's.
func lockSafari() (func(), error) {
	return nil, errors.New("Safari is macOS's")
}
