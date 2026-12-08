package main

import (
	"bytes"
	"strings"
)

// passwdShell is the user's shell in the user database: `id -P` prints
// the user's passwd entry, and the shell is its last field.
func passwdShell() string {
	out := passwdOutput(passwdFor, "/usr/bin/id", "-P")
	return strings.TrimSpace(string(out[bytes.LastIndexByte(out, ':')+1:]))
}
