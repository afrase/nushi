package filewatch

import "testing"

// A path on another machine isn't looked for: that alone would sign in to
// it. One on the share the chat's folder is on is.
func TestPlaceRefusesAnotherMachine(t *testing.T) {
	for _, path := range []string{
		`\\bakery\share\menu.md`, `//bakery/share/menu.md`,
		`\\?\UNC\bakery\share\menu.md`, `\\.\UNC\bakery\share\menu.md`,
		`\??\UNC\bakery\share\menu.md`, `/??/UNC/bakery/share/menu.md`,
	} {
		if got, err := Place([]string{`C:\work`}, path); err == nil {
			t.Errorf("Place(%q) = %q; want refused", path, got)
		}
	}
	if got, err := Place([]string{`C:\work`}, `D:\garden\plan.md`); err != nil || got != `D:\garden\plan.md` {
		t.Errorf("another drive: %q, %v", got, err)
	}
	if got, err := Place([]string{`\\bakery\share\app`}, "menu.md"); err != nil || got != `\\bakery\share\app\menu.md` {
		t.Errorf("in the chat's folder: %q, %v", got, err)
	}
}
