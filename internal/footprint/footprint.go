// Package footprint reads how much memory processes take. On macOS it
// is their physical footprint (phys_footprint), what Activity Monitor
// shows as Memory, with no cgo: proc_pid_rusage is the proc_info system
// call (footprint_darwin.go). On Linux it is each process's proportional
// set size and swapped-out share, from /proc/<pid>/smaps_rollup
// (footprint_linux.go). On Windows it is each process's private bytes
// (GetProcessMemoryInfo; footprint_windows.go, ADR 0133). Who started
// whom is proctree's list on each. It builds for those three only
// (ADR 0124).
package footprint

import (
	"os"
	"time"

	"github.com/afrase/nushi/internal/proctree"
)

// Processes is a snapshot of which process started which.
type Processes struct {
	children map[int][]int     // by the parent's id
	own      map[int]time.Time // start times of this process's direct children
}

// Snapshot lists the running processes (proctree.List: on Windows a
// parent id that names a process started after its child, the id used
// again, is no parent, so a walk down never takes another's process).
func Snapshot() (Processes, error) {
	if err := readable(); err != nil {
		return Processes{}, err
	}
	ps, err := proctree.List()
	if err != nil {
		return Processes{}, err
	}
	self := os.Getpid()
	p := Processes{children: map[int][]int{}, own: map[int]time.Time{}}
	for _, pr := range ps {
		p.children[pr.Ppid] = append(p.children[pr.Ppid], pr.Pid)
		if pr.Ppid == self {
			p.own[pr.Pid] = pr.Started
		}
	}
	return p, nil
}

// OwnChild checks a command's identity against the same snapshot used to
// count its process tree. A reused PID must not claim another child's bytes.
func (p Processes) OwnChild(pid int, started time.Time) bool {
	return !started.IsZero() && p.own[pid].Equal(started)
}

// Tree returns the footprint of pid and every process under it, each
// counted once.
func (p Processes) Tree(pid int) uint64 { return p.tree(pid, map[int]bool{}) }

func (p Processes) tree(pid int, seen map[int]bool) uint64 {
	if seen[pid] {
		return 0
	}
	seen[pid] = true
	n := Of(pid)
	for _, child := range p.Children(pid) {
		n += p.tree(child, seen)
	}
	return n
}

// Children returns the processes pid started.
func (p Processes) Children(pid int) []int {
	var out []int
	for _, c := range p.children[pid] {
		if c != pid { // the kernel's own process 0 is its own parent
			out = append(out, c)
		}
	}
	return out
}
