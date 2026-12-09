//go:build govax_zip

package main

// tagged is true in a build with the govax_zip tag. In one, the packages'
// file systems are the archives gen is about to replace, not the files
// themselves, so run refuses and the tests skip.
const tagged = true
