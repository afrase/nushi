package usersettings

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"

	"github.com/afrase/nushi/internal/jsonsettings"
	"github.com/afrase/nushi/internal/regularfile"
)

// The file's whole text, as the JSON view in Settings opens and saves it
// (ADR 0166): VS Code's settings.json in its own editor.

// ChangedError refuses a save made on a text the file no longer has
// (another editor saved it, a row changed it): nothing is written over
// a change the user hasn't seen.
type ChangedError struct{}

func (ChangedError) Error() string {
	return "settings.json changed since it was opened, so it wasn't saved"
}

// TooLargeError refuses a text larger than the file is read at (1 MiB):
// one saved would never be read back.
type TooLargeError struct{}

func (TooLargeError) Error() string {
	return "the text is larger than 1 MiB, so it wasn't saved"
}

// sum is b's sha256 in hex, as Text.Sum has it; "" for no file (nil).
func sum(b []byte) string {
	if b == nil {
		return ""
	}
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// ReadText is the file's text as it is now, its bytes as written, and
// their sum (Text.Sum's); missing says there is no file, whose sum is
// "". A file that can't be read is an UnreadableError, saying why.
func (f *File) ReadText() (text []byte, textSum string, missing bool, err error) {
	b, err := regularfile.Read(f.path, maxText)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, "", true, nil
	case err != nil:
		return nil, "", false, UnreadableError{Why: whyUnreadable(err)}
	}
	if b == nil {
		b = []byte{}
	}
	return b, sum(b), false, nil
}

// SaveText writes text as the whole file, as it is: a text that doesn't
// read is saved too, as VS Code saves one (the file is the user's; the
// last good values stay in force and the problems say why). Only if the
// file is still the text whose sum is base ("" for none): else nothing
// is written (ChangedError). Written as an edit is, under the same lock,
// at once (replaced whole), through a link to where it leads, refused
// for a file Nushi can't write (read-only, a link to nothing) or can't
// read (UnreadableError); then read again: the state after.
func (f *File) SaveText(text []byte, base string) (State, error) {
	if len(text) > maxText {
		return State{}, TooLargeError{}
	}
	if text == nil {
		text = []byte{}
	}
	f.writing.Lock()
	defer f.writing.Unlock()
	_, err := jsonsettings.EditText(f.path, func(old []byte) ([]byte, error) {
		if sum(old) != base {
			return nil, ChangedError{}
		}
		return text, nil
	})
	if err != nil && !errors.As(err, new(ChangedError)) {
		if _, rerr := jsonsettings.ReadFile(f.path); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
			err = UnreadableError{Why: whyUnreadable(rerr)}
		}
	}
	f.lookLocked(false)
	st, _ := f.State()
	return st, err
}
