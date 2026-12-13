package main

import (
	"log/slog"
	"os"
	"os/exec"
	"strconv"
	"sync"
)

// caffeinateProgram is caffeinate; tests swap in their own.
var caffeinateProgram = "/usr/bin/caffeinate"

// keepAwake keeps the Mac from idle sleep until stop: caffeinate, which
// ends with the daemon too. Remote access holds one while it is on, and
// the assistant's scheduler one for each run that works. stop kills it
// once, however often it is called. The reason it is given goes
// nowhere: caffeinate takes none (pmset -g assertions names caffeinate).
func keepAwake(string) (stop func()) {
	cmd := exec.Command(caffeinateProgram, "-i", "-w", strconv.Itoa(os.Getpid())) //nolint:gosec,noctx // caffeinate with our pid, until stop
	if err := cmd.Start(); err != nil {
		slog.Warn("keeping the Mac awake", "err", err)
		return func() {}
	}
	go func() { _ = cmd.Wait() }() // reaps it; it ends with the daemon or stop
	var once sync.Once
	return func() { once.Do(func() { _ = cmd.Process.Kill() }) }
}
