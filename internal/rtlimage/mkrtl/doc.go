// Command mkrtl builds the run-time library images of package rtlimage.
//
// "go generate ./internal/rtlimage" runs it. It has no options. For each library
// in rtlimage.Libraries, it reads the MACRO-32 sources and the LINK options file
// in the current directory, which go generate sets to internal/rtlimage, and
// writes the image beside them, as in librtl.exe.
//
// It writes an image only if something that affects the image has changed.
// Package buildver explains the rule, and package rtlimage/build does the work.
package main
