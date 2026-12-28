//go:build windows

package main

import "golang.org/x/sys/windows"

// rootAccount is what this host calls the account that may do anything.
const rootAccount = "an administrator (elevated)"

// runsAsRoot reports whether govax runs elevated: with an
// administrator's full rights, as a process started with "Run as
// administrator" has, or any process of an administrator's where User
// Account Control is off. Windows has no user ids, and this is its
// nearest thing to root (docs/SECURITY.md, finding S6-7). An
// administrator's ordinary processes, under User Account Control, are
// not elevated, and pass.
func runsAsRoot() bool { return windows.GetCurrentProcessToken().IsElevated() }
