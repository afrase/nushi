package main

import (
	"os"
	"testing"

	"github.com/afrase/nushi/internal/knownagents"
	"github.com/afrase/nushi/internal/shellenv"
)

// The chats get each agent's reader of saved models, which a draft asks.
func TestChatKindsHaveSavedModels(t *testing.T) {
	known := knownagents.All(t.TempDir())
	kinds := chatKinds(t.TempDir(), known, newAgents(known, shellenv.Off(os.Environ())))
	if len(kinds) != len(known) {
		t.Fatalf("%d agents of %d", len(kinds), len(known))
	}
	for i, k := range kinds {
		if k.Saved != known[i].Saved {
			t.Errorf("%s: reads saved models %v, want %v", known[i].Agent.Name, k.Saved != nil, known[i].Saved != nil)
		}
	}
}
