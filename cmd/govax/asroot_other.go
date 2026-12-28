//go:build !(darwin || linux || windows)

package main

// rootAccount is what this host calls the account that may do anything.
const rootAccount = "root"

// runsAsRoot reports whether govax runs as root. This host isn't asked.
func runsAsRoot() bool { return false }
