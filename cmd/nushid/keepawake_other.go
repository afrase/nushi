//go:build !darwin && !linux && !windows

package main

// keepAwake does nothing on this OS (ADR 0097), and its reason goes
// nowhere.
func keepAwake(string) (stop func()) { return func() {} }
