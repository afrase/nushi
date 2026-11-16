//go:build unix

package regularfile

import (
	"io/fs"
	"os"
	"syscall"
)

// Owner is the hard links of the file fi is a stat of (f, open, is that
// file: Windows reads both from its handle), and whether the daemon's user
// owns it; ok is false for a stat without them.
func Owner(_ *os.File, fi fs.FileInfo) (links uint64, mine, ok bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false, false
	}
	return widen(st.Nlink), int64(st.Uid) == int64(os.Getuid()), true
}

// widen widens a link count, whose type is the platform's (uint16 on
// darwin, uint32 on linux/arm64, uint64 on linux/amd64, where a plain
// conversion reads to unconvert as one too many).
func widen[T uint16 | uint32 | uint64](n T) uint64 { return uint64(n) }
