// Package deshiskills shows the skills deshi uses in a folder and turns them on
// and off, through the library that runs its chats in the daemon
// (internal/deshi's Host; ADR 0173). The library says what there is, so the page
// can't differ from what the model is told:
//   - the project's, in the chat's folder and each one above it up to the top
//     of its repository: .agents/skills ("shared") and .claude/skills
//     ("project"). For a kind that the top of a worktree lacks, that of the main
//     checkout counts;
//   - yours: ~/.agents/skills ("shared", everywhere) and ~/.claude/skills
//     ("user");
//   - of two with one name the first counts, and the nearest folder comes first;
//   - off by name, everywhere: skills.json in deshi's folder.
//
// No skill's file is ever changed. Open chats use a change from their next
// message on. The library doesn't build on Windows, where every call says so.
package deshiskills

import "github.com/afrase/nushi/internal/deshi"

// Deshi reads and changes deshi's skills.
type Deshi struct{ Host *deshi.Host }

// Own are no places: the shared ones are everybody's, and the others Claude's.
func (Deshi) Own(string) (project, yours []string) { return nil, nil }
