//go:build !darwin

package main

// takeStampedRelease does nothing on this OS: its release packages are
// built with their version compiled in.
func takeStampedRelease() {}
