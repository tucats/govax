//go:build darwin || linux

package main

import "os"

// rootAccount is what this host calls the account that may do anything.
const rootAccount = "root"

// runsAsRoot reports whether govax runs as root: with the effective
// user id 0, by which the host decides what govax may do.
func runsAsRoot() bool { return os.Geteuid() == 0 }
