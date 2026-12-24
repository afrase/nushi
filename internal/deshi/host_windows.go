package deshi

import "errors"

// Host stands for the library, which doesn't build on Windows.
type Host struct{}

// Ready says why no chat can start.
func (*Host) Ready() error { return errors.New("Runs on macOS and Linux only so far") }
