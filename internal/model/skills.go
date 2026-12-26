package model

import (
	"errors"
	"fmt"
)

// Skills is what an agent's skills manager shows for a folder: its skills,
// its plugins, and whether the agent's own built-in skills are on.
type Skills struct {
	Skills  []Skill
	Plugins []Plugin
	// PluginsError says why the plugins couldn't be listed (their skills
	// are then missing too).
	PluginsError string
	// PluginsPending says the plugins weren't asked for (skills.ListFiles).
	PluginsPending bool
	// BuiltInOff says the agent's built-in skills are turned off;
	// BuiltInSetIn names a settings file that decides it other than the
	// one Nushi changes.
	BuiltInOff   bool
	BuiltInSetIn string
	// NoSkills says why the agent has no skills to show ("" when it has).
	NoSkills string
	// NoSwitch says why the agent's skills have no switch ("" when they
	// have one).
	NoSwitch string
	// ReadsShared says the agent reads the project's .agents/skills (or
	// will once the folder is trusted).
	ReadsShared bool
	// HasBuiltIn and HasPlugins say the agent has such a thing to show,
	// even with no plugin installed.
	HasBuiltIn, HasPlugins bool
	// About is the line the Skills page shows under a group, by source
	// ("user", "project", "system"): where the agent reads those skills
	// in the folder, as its reader's roots have them (its settings and a
	// variable that moves its folder included). The reader fills it
	// beside its roots, so the two can't drift.
	About map[string]string
}

// Find is the listed skill of source and name, the first if several.
func (s Skills) Find(source, name string) (Skill, bool) {
	for _, sk := range s.Skills {
		if sk.Source == source && sk.Name == name {
			return sk, true
		}
	}
	return Skill{}, false
}

// Switch is the listed skill of source and name a switch of agent's acts
// on: refused with NoSwitch's why where the list says its skills have
// none (a settings file that doesn't read, so what the switch would
// write can't be known), else where agent lists no such skill.
func (s Skills) Switch(agent, source, name string) (Skill, error) {
	if s.NoSwitch != "" {
		return Skill{}, errors.New(s.NoSwitch)
	}
	if sk, ok := s.Find(source, name); ok {
		return sk, nil
	}
	return Skill{}, fmt.Errorf("%s has no %s skill %q here", agent, source, name)
}

// Skill is one skill, as its files give it.
type Skill struct {
	// Name is the skill's name as the agent lists it (a plugin's
	// "<plugin>:<skill>").
	Name string
	// Description is its front matter's (else its first line): text of
	// whoever wrote the skill, a third party's for a plugin's.
	Description string
	// Source is "user", "project", "plugin", "system" (the agent's own,
	// installed with it) or "shared" (.agents/skills, which several agents
	// read); Plugin is a plugin's id.
	Source, Plugin string
	// Path is the skill's folder (SKILL.md is in it); with OneFile, the
	// skill's one Markdown file, which no folder of its own holds
	// (opencode's lone <name>.md, or the SKILL.md right in a place).
	Path    string
	OneFile bool
	// State is "on", "name-only", "user-invocable-only", "model-only", "off"
	// or SkillUnusable; SetIn names a settings file that decides it other
	// than the one Nushi changes for the skill.
	State, SetIn string
	// Problem is why the agent can't use the skill, or how little its chats
	// hear of it, as a sentence for a person; "" when all is well.
	Problem string
	// Tokens is about what listing the skill costs every session's
	// context.
	Tokens int
	// Everywhere says a shared skill is in your own shared folder
	// (~/.agents/skills), not the project's.
	Everywhere bool
	// Linked is where Path points when the skill's folder is a symlink,
	// as the link says.
	Linked string
	// Agents are the agents that read a shared skill's folder, each with
	// the skill's state for it.
	Agents []SkillAgent
	// NoTrash says Nushi's Trash would refuse the skill for what it is or
	// where it is (a file, one in a group, another agent's, a plugin's),
	// and NoLink that Link would refuse to give the listing's agent this
	// shared skill. The Skills service sets both, by the checks Trash and
	// Link refuse by.
	NoTrash, NoLink bool
	// TrashWhy and LinkWhy are why, as a sentence for a person, when an
	// agent Nushi links for would be refused; LinkWhy is empty for one it
	// doesn't, which has no Link to explain.
	TrashWhy, LinkWhy string
}

// SkillUnusable is the state of a skill that the agent lists and can't use:
// its file is broken, or another skill of its name comes first. Problem says
// which.
const SkillUnusable = "unusable"

// SkillAgent is a shared skill as one agent has it.
type SkillAgent struct {
	// Agent is the agent's name ("codex").
	Agent string
	// State is "on", "off", or "untrusted": the agent loads it once the
	// folder is trusted, or another of Skill's. SetIn and Problem are as
	// Skill's.
	State, SetIn, Problem string
	// Via is the agent's own skill folder that is a link to it (Claude's
	// .claude/skills/<name>), when that's how the agent loads it.
	Via string
}

// Plugin is one installed plugin, with what it brings.
type Plugin struct {
	// ID is "<name>@<marketplace>".
	ID, Name, Version, Description string
	// Scope is where it's installed: "user", "project" or "local".
	Scope string
	// Path is its folder.
	Path    string
	Enabled bool
	// What it brings, counted.
	Skills, Commands, Agents, MCPServers int
}
