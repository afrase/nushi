//go:build !windows

package atomicfile

import (
	"os"
	"path/filepath"
)

// createIn makes tmp inside root, the new file that will replace name,
// with mode: the permissions a save keeps (createIn on Windows, which has
// no mode bits, keeps the old file's access list).
func createIn(root *os.Root, _, tmp string, mode os.FileMode) (*os.File, error) {
	return root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
}

// createTemp makes the new file Stage writes beside path: a fresh name,
// 0600 until write gives it its mode.
func createTemp(path string, _ os.FileMode) (*os.File, error) {
	return os.CreateTemp(filepath.Dir(path), ".nushi-*")
}
