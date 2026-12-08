package acptest

import "os"

// alive says process pid still runs: on Windows, one FindProcess can still
// open.
func alive(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	_ = p.Release()
	return true
}
