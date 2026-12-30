// Command mkjsonrtl builds JSONRTL.EXE, the JSON library.
//
// "go generate ./internal/jsonrtl" runs it. It has no options. It reads the
// MACRO-32 sources and the LINK options file from the current directory,
// which go generate sets to internal/jsonrtl, and writes jsonrtl.exe there.
// It writes the image only if something that affects the image has changed.
// Package buildver explains the rule, and package jsonrtl/build does the
// work.
package main
