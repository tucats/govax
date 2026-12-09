//go:build !govax_zip

package main

// tagged is false in a build without the govax_zip tag, the one gen runs
// in (tagged.go).
const tagged = false
