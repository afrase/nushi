package skillfile

import (
	"os"
	"slices"
	"strings"
)

// The Skills page's line under each group of an agent's skills
// (model.Skills.About) says where the agent reads them in the folder. Each
// reader writes it from its own places (its roots, and a project's linked
// one, which the agent follows and Nushi doesn't list), each naming
// itself in its words, so a root added without words is a root the line
// leaves out.

// Words are the words naming a reader's roots, by source: each root's
// once, in the roots' order.
type Words map[string][]string

// Add puts a root's words under its source, unless they are there.
func (w Words) Add(source, words string) {
	if !slices.Contains(w[source], words) {
		w[source] = append(w[source], words)
	}
}

// And lists names as a sentence does: "a", "a and b", "a, b and c".
func And(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// Yours names a folder of yours in the line: words where the folder is
// at usual, where the agent keeps it unless a variable moves it, else its
// path (the Skills service writes your home folder as ~).
func Yours(path, usual, words string) string {
	if path == usual {
		return words
	}
	return path
}

// NoneHere is the project's line where the agent reads no skills folder
// of the project in folder: in your home folder, its skills folders are
// yours.
func NoneHere(folder string) string {
	if home, _ := os.UserHomeDir(); folder == home {
		return "None in your home folder: the skills there are yours."
	}
	return "None in this folder."
}
