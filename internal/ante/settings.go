package ante

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/afrase/nushi/internal/filelock"
	"github.com/afrase/nushi/internal/jsonsettings"
	"github.com/afrase/nushi/internal/realpath"
)

// SettingsFile is your Ante settings: $ANTE_HOME/settings.json.
func SettingsFile() string { return filepath.Join(Home(), "settings.json") }

// ProjectSettings is the project's settings file Ante reads in folder,
// layered over yours: the nearest .ante/settings.json from folder up,
// through a linked .ante as Ante follows one, but never in Ante's own
// folders ($ANTE_HOME, and ~/.ante when ANTE_HOME is elsewhere), which
// are yours; "" for none. The walk and the comparison are on real paths,
// so a link to one of Ante's folders is that folder. The trust card
// (antetrust) and the skills' switches (anteskills) read by it.
func ProjectSettings(folder string) string {
	own := ownFolders()
	for dir := realpath.Of(folder); ; dir = filepath.Dir(dir) {
		root := filepath.Join(dir, ".ante")
		if !slices.Contains(own, realpath.Of(root)) {
			if p := filepath.Join(root, "settings.json"); fileThere(p) {
				return p
			}
		}
		if dir == filepath.Dir(dir) {
			return ""
		}
	}
}

// ownFolders are Ante's own folders by their real paths: $ANTE_HOME, and
// ~/.ante.
func ownFolders() []string {
	home, _ := os.UserHomeDir()
	return []string{realpath.Of(Home()), realpath.Of(filepath.Join(home, ".ante"))}
}

// Own says root, a folder's .ante, is one of Ante's own folders (a link
// to one counts): your settings, never a project's.
func Own(root string) bool { return slices.Contains(ownFolders(), realpath.Of(root)) }

// fileThere says path is there, a link followed.
func fileThere(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// EditSettings changes your Ante settings through change (jsonsettings.Edit:
// other keys kept, the file replaced at once with its mode) while holding
// Ante's own lock, settings.json.lock beside it (flock; Ante 0.2.14 waits
// on it before it rewrites the file). A file that isn't JSON is refused,
// unwritten.
func EditSettings(change func(map[string]json.RawMessage) error) error {
	unlock, err := filelock.Lock(SettingsFile()+".lock", 5*time.Second)
	if err != nil {
		return err
	}
	defer unlock()
	_, err = jsonsettings.Edit(SettingsFile(), change)
	return err
}
