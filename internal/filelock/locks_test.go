package filelock

import (
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"slices"
	"testing"
)

// A sample /proc/locks: each kind of lock held, a waiter, a lease and a
// delegation, a device past two hex digits (an NVMe partition's 259:5 is
// 103:05), and lines it can't read.
func TestParseLocks(t *testing.T) {
	b, err := os.ReadFile("testdata/proc-locks")
	if err != nil {
		t.Fatal(err)
	}
	want := []lock{
		{pid: 812, major: 0x00, minor: 0x1a, inode: 1043},
		{pid: 49564, major: 0x00, minor: 0x3b, inode: 98970},
		{pid: -1, major: 0x00, minor: 0x06, inode: 9},
		{pid: 1203, major: 0x103, minor: 0x105, inode: 277315},
		{pid: 1204, major: 0x00, minor: 0x26, inode: 277315},
	}
	if got := parseLocks(b); !reflect.DeepEqual(got, want) {
		t.Errorf("parseLocks =\n%+v\nwant\n%+v", got, want)
	}
	if got := parseLocks(nil); got != nil {
		t.Errorf("parseLocks(nil) = %+v", got)
	}
}

func TestOnFile(t *testing.T) {
	locks := []lock{
		{pid: 49564, major: 0, minor: 0x3b, inode: 98970},
		{pid: 1204, major: 0, minor: 0x26, inode: 277315}, // btrfs: the filesystem's device
		{pid: -1, major: 0, minor: 0x26, inode: 4242},     // an open file description's
	}
	holder := func(want int) func(int) bool { return func(pid int) bool { return pid == want } }
	never := func(int) bool { return false }
	for _, c := range []struct {
		name         string
		major, minor uint32
		inode        uint64
		holds        func(int) bool
		want         bool
	}{
		{"device and inode", 0, 0x3b, 98970, never, true},
		{"another inode", 0, 0x3b, 98971, holder(49564), false},
		{"a subvolume's device, its holder has it open", 0, 0x35, 277315, holder(1204), true},
		{"a subvolume's device, its holder hasn't it open", 0, 0x35, 277315, never, false},
		{"another device, an open file description's", 0, 0x35, 4242, holder(-1), false},
		{"nothing listed", 0, 0x3b, 1, never, false},
	} {
		if got := onFile(locks, c.major, c.minor, c.inode, c.holds); got != c.want {
			t.Errorf("%s: onFile = %v, want %v", c.name, got, c.want)
		}
	}
}

// kernel plays /proc/locks as Linux serves it (fs/seq_file.c's
// seq_read_iter): a read(2) first hands out what the last one left, then,
// with room left, takes lines from its place on the list as the list is
// then, until the read is full or a page is (a line that won't fit waits
// for the next read), and keeps what the read had no room for. churn
// changes the list before each read, told whether it's an open's first.
type kernel struct {
	list  []string
	churn func(k *kernel, first bool)
	opens int
}

const page = 4096

func (k *kernel) open() (io.ReadCloser, error) {
	k.opens++
	return &procLocks{k: k}, nil
}

type procLocks struct {
	k     *kernel
	place int
	left  []byte
	reads int
}

func (r *procLocks) Read(p []byte) (int, error) {
	if r.k.churn != nil {
		r.k.churn(r.k, r.reads == 0)
	}
	r.reads++
	n := copy(p, r.left)
	r.left = r.left[n:]
	if len(r.left) > 0 || n == len(p) {
		return n, nil
	}
	var buf []byte
	for r.place < len(r.k.list) {
		line := fmt.Sprintf("%d: %s\n", r.place+1, r.k.list[r.place])
		if len(buf) > 0 && len(buf)+len(line) > page {
			break
		}
		buf = append(buf, line...)
		r.place++
		if len(buf) >= len(p)-n {
			break
		}
	}
	if n == 0 && len(buf) == 0 {
		return 0, io.EOF
	}
	m := copy(p[n:], buf)
	r.left = buf[m:]
	return n + m, nil
}

func (*procLocks) Close() error { return nil }

// flockLine is a FLOCK line of /proc/locks without its number.
func flockLine(pid int, inode uint64) string {
	return fmt.Sprintf("FLOCK  ADVISORY  WRITE %d 00:1f:%d 0 EOF", pid, inode)
}

// manyLocks is a list of 150 locks, about 8 KB, none on inode 7.
func manyLocks() []string {
	var out []string
	for i := range 150 {
		out = append(out, flockLine(2000+i, uint64(5000+i)))
	}
	return out
}

// onSeven finds a lock on inode 7 of device 00:1f.
func onSeven(locks []lock) bool { return onFile(locks, 0, 0x1f, 7, func(int) bool { return false }) }

// A lock held throughout is found though a lock let go between two reads
// drops it from every read whose page ends where the first pass's do (as
// a process taking and letting go one lock in a loop can): a second pass
// with its page edges elsewhere finds it. Issue 166.
func TestListedAcrossAPageEdge(t *testing.T) {
	churner := flockLine(1500, 9000)
	list := append([]string{churner}, manyLocks()...)
	edge, size := 0, 0 // the first line the first page has no room for
	for i, l := range list {
		size += len(fmt.Sprintf("%d: %s\n", i+1, l))
		if size > page {
			edge = i
			break
		}
	}
	list = slices.Insert(list, edge, flockLine(1999, 7))
	k := &kernel{list: list, churn: func(k *kernel, first bool) {
		has := k.list[0] == churner
		switch {
		case first && !has:
			k.list = slices.Insert(k.list, 0, churner) // taken again
		case !first && has:
			k.list = k.list[1:] // let go
		}
	}}

	b, err := readList(k.open, readSize, nil)
	if err != nil {
		t.Fatal(err)
	}
	if onSeven(parseLocks(b)) {
		t.Fatal("one read found it: the fake kernel doesn't drop the line at the page's edge")
	}
	if !listed(k.open, onSeven) {
		t.Error("a lock held throughout wasn't found")
	}
}

func TestListed(t *testing.T) {
	held := append(manyLocks(), flockLine(1999, 7))
	t.Run("held, a quiet list", func(t *testing.T) {
		k := &kernel{list: held}
		if !listed(k.open, onSeven) || k.opens != 1 {
			t.Errorf("listed after %d reads: want held after 1", k.opens)
		}
	})
	t.Run("not held, a quiet list", func(t *testing.T) {
		k := &kernel{list: manyLocks()}
		if listed(k.open, onSeven) || k.opens != 2 {
			t.Errorf("listed after %d reads: want not held after 2 that match", k.opens)
		}
	})
	t.Run("not held, a list that never settles", func(t *testing.T) {
		k := &kernel{list: manyLocks(), churn: func(k *kernel, first bool) {
			if first {
				k.list = append(k.list, flockLine(3000+len(k.list), 4))
			}
		}}
		if listed(k.open, onSeven) || k.opens != maxReads {
			t.Errorf("listed after %d reads: want not held after %d", k.opens, maxReads)
		}
	})
	t.Run("no list", func(t *testing.T) {
		if listed(func() (io.ReadCloser, error) { return nil, errors.New("no /proc") }, onSeven) {
			t.Error("held without a list")
		}
	})
}
