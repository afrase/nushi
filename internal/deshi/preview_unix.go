//go:build unix

package deshi

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/skillfile"
)

// PreviewGlobals lists the user-wide entries a new chat can advertise.
// An empty folder means user scope only in both calls. Never use an example
// path for discovery, check server health or return server entries or errors.
func (h *Host) PreviewGlobals() (servers []string, skills, problem string) {
	lib, err := h.harness()
	if err != nil {
		return nil, "", "Couldn't load Deshi's global skills or MCP servers."
	}
	var problems []string
	servers = []string{ToolsServer}
	states, err := lib.MCPServers("")
	if err != nil {
		problems = append(problems, "Couldn't read all global MCP servers.")
	}
	for _, state := range states {
		s := state.Server
		if !state.Project && !s.Off && s.Err == nil && s.Name != ToolsServer {
			servers = append(servers, s.Name)
		}
	}
	slices.Sort(servers)
	all, err := lib.Skills("")
	if err != nil {
		problems = append(problems, "Couldn't read global skills.")
	} else {
		skills = previewSkills(all)
	}
	return servers, skills, strings.Join(problems, " ")
}

// Keep skill text inside its block, including a description that mentions
// the closing tags. These labels aren't part of either Go template.
var previewEnd = regexp.MustCompile(`(?i)<(\s*/\s*(?:skills|context)\b)`)
var previewQuotes = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "`", "\\`")

// Told is Deshi's disclosure for a large window. Real chats may have less
// room or project skills that shadow these. Only show the short description.
func previewSkills(all []harness.Skill) string {
	var lines []string
	for _, s := range all {
		if s.Place.Project || !s.ForModel() || s.Told == "" {
			continue
		}
		if len(lines) == 0 {
			lines = append(lines, `"`+previewQuotes.Replace(skillfile.Clean(s.Place.Folder))+`"/NAME/SKILL.md:`)
		}
		line := "- " + skillfile.Clean(s.Name)
		if folder := filepath.Base(filepath.Dir(s.File)); folder != s.Name {
			line += ` (in "` + previewQuotes.Replace(skillfile.Clean(folder)) + `")`
		}
		if s.Told != "name" && s.Description != "" {
			description := []rune(skillfile.Clean(s.Description))
			if len(description) > 160 {
				description = append(description[:157], '.', '.', '.')
			}
			line += ": " + string(description)
		}
		lines = append(lines, line)
	}
	return previewEnd.ReplaceAllString(strings.Join(lines, "\n"), "< $1")
}
