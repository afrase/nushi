package assistant

import (
	"os"
	"testing"

	"github.com/afrase/nushi/internal/atomicfile"
	"github.com/afrase/nushi/internal/testcheck"
)

// Some tests run a real git store in a temp folder (storeGit): git reads
// the user's config from the home folder and XDG_CONFIG_HOME, so those
// are the test's, never the user's. No test makes a ~/.nushi outside the
// temp folder: makeNushiFolder refuses one, so the real one is never
// touched whatever HOME says. Writes skip their fsyncs: the move's crash
// tests start the home's move hundreds of times, and on macOS the
// fsyncs were most of their time.
func TestMain(m *testing.M) {
	atomicfile.NotDurableInTests()
	nushiFolderCheck = func(dir string) error {
		if !within(dir, os.TempDir()) {
			panic("a test made " + dir + ", outside the temp folder")
		}
		return nil
	}
	testcheck.RunInTempHome(m)
}
