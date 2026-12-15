package daemon

import (
	"path/filepath"
	"testing"

	"github.com/afrase/nushi/internal/store"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/internal/usersettings"
)

// woken says whether ch is closed now.
func woken(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// A value of the Offers switch the settings file refuses (broken) isn't
// dropped: it's written at the file's next change, once it reads, even
// when the fix leaves the same values; one the file has by then is not
// written again.
func TestOffersWaitForABrokenFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "User", "settings.json")
	testcheck.Write(t, path, "{\"assistant.offers\": true}\n")
	set := usersettings.Open(path, store.New(dir))
	broken := func() {
		testcheck.Write(t, path, "{\"assistant.offers\": true,,}\n")
		set.Look()
		set.Look() // a file newly broken counts at the second look
	}
	offers := func() bool {
		st, _ := set.State()
		return usersettings.Bool(st.Values, usersettings.Offers)
	}

	broken()
	w := offersWriter{set: set}
	w.want(false)
	next := w.write()
	if next == nil || woken(next) {
		t.Fatal("a refused value wasn't kept for the next change")
	}
	testcheck.Write(t, path, "{\n  \"assistant.offers\": true\n}\n")
	set.Look()
	if !woken(next) {
		t.Fatal("the fix didn't wake it")
	}
	if w.write() != nil || offers() {
		t.Fatalf("not written after the fix: offers %v", offers())
	}

	broken()
	w.want(true)
	if next = w.write(); next == nil {
		t.Fatal("a refused value wasn't kept")
	}
	testcheck.Write(t, path, "{\"assistant.offers\": true, \"vim.enable\": true}\n")
	set.Look()
	if !woken(next) || w.write() != nil || w.pending != nil {
		t.Fatal("a value the fixed file has was still due")
	}
}
