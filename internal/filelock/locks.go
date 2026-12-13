package filelock

import (
	"bytes"
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
)

// How the list is read (listed): each read(2) asks for more than a
// kernel page, so the kernel's page decides where a read ends; the first
// read of every other pass asks for less, so that pass's page edges fall
// elsewhere; and a list that never settles is read at most maxReads
// times.
const (
	shiftSize = 2 << 10
	maxReads  = 8
)

// readSize is two pages: more than the kernel hands out a read, and no
// bigger, as Held runs for each session a list of chats shows.
var readSize = 2 * os.Getpagesize()

// listed reads the lock list open gives, as /proc/locks, and says whether
// on finds the lock looked for in it.
//
// The kernel hands the list out a page at most per read(2) (fs/seq_file.c),
// each page one look at the list, and the next read starts at the next
// line's place on the list as it is then. So a lock let go between two
// reads moves every line after it up one, and the line that crosses the
// page's edge is in neither read (one taken repeats one): a lock held
// throughout can be missing from a whole read. Under the nightly stress
// run's lock churn a Codex lock held by the test itself was missing so
// (issue 166); os.ReadFile made it likelier, its first reads 512 bytes.
//
// So a lock found in any read counts (it was held when that page was
// read), and one missing is believed once two reads in a row match byte
// for byte, the second's page edges about shiftSize from the first's:
// then the list didn't change under them, or both lost it at different
// edges and still came out the same. A list that never settles gives
// what maxReads reads found. A read that matches the last isn't parsed
// again, and the two reads' buffers are used over.
func listed(open func() (io.ReadCloser, error), on func([]lock) bool) bool {
	var b, last []byte
	for i := range maxReads {
		first := readSize
		if i%2 == 1 {
			first = shiftSize
		}
		var err error
		b, err = readList(open, first, b[:0])
		if err != nil {
			return false
		}
		if i > 0 && bytes.Equal(b, last) {
			return false
		}
		if on(parseLocks(b)) {
			return true
		}
		b, last = last, b
	}
	return false
}

// readList reads the whole list once into b, asking for first bytes, then
// readSize at a time.
func readList(open func() (io.ReadCloser, error), first int, b []byte) ([]byte, error) {
	r, err := open()
	if err != nil {
		return nil, err
	}
	defer r.Close() //nolint:errcheck // read-only
	for n := first; ; n = readSize {
		b = slices.Grow(b, n)
		got, err := r.Read(b[len(b) : len(b)+n])
		b = b[:len(b)+got]
		if errors.Is(err, io.EOF) || err == nil && got == 0 {
			return b, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// lock is a lock /proc/locks lists as held (proc_locks(5)): the pid of the
// process that took it (-1 for an open file description's, which names
// none) and its file's device and inode.
type lock struct {
	pid          int
	major, minor uint32
	inode        uint64
}

// parseLocks reads /proc/locks, a line a lock:
//
//	1: FLOCK  ADVISORY  WRITE 49564 00:3b:98970 0 EOF
//
// It keeps the held FLOCK, POSIX and OFDLCK locks; a waiter ("1: -> FLOCK
// …"), a lease or a delegation isn't a lock held, and a line it can't
// read is skipped. The device is in hex, the inode in decimal.
func parseLocks(b []byte) []lock {
	var out []lock
	for line := range bytes.Lines(b) {
		f := bytes.Fields(line)
		if len(f) < 6 {
			continue
		}
		switch string(f[1]) {
		case "FLOCK", "POSIX", "OFDLCK":
		default:
			continue
		}
		pid, err := strconv.Atoi(string(f[4]))
		if err != nil {
			continue
		}
		file := bytes.Split(f[5], []byte(":"))
		if len(file) != 3 {
			continue
		}
		major, errMajor := strconv.ParseUint(string(file[0]), 16, 32)
		minor, errMinor := strconv.ParseUint(string(file[1]), 16, 32)
		inode, errInode := strconv.ParseUint(string(file[2]), 10, 64)
		if errMajor != nil || errMinor != nil || errInode != nil {
			continue
		}
		out = append(out, lock{pid: pid, major: uint32(major), minor: uint32(minor), inode: inode})
	}
	return out
}

// onFile says one of locks is on the file of that device and inode. The
// device /proc/locks names is the filesystem's, which isn't always the one
// stat gives: btrfs gives each subvolume a device of its own, and a home
// folder is on one. So a lock on the same inode and another device counts
// when the process that took it has the file open (holds, which never
// sees another user's processes, nor an open file description's lock,
// which names no process).
func onFile(locks []lock, major, minor uint32, inode uint64, holds func(pid int) bool) bool {
	for _, l := range locks {
		if l.inode != inode {
			continue
		}
		if l.major == major && l.minor == minor || l.pid > 0 && holds(l.pid) {
			return true
		}
	}
	return false
}
