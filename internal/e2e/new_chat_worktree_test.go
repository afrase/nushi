//go:build unix

package e2e

import (
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/features/agents"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/knownagents"
)

// chat_new with worktree starts a chat in a new worktree of the calling
// chat's repository, on a branch of its own. A folder that is no repository
// makes no chat and says why.
func TestAChatStartsAnotherInAWorktree(t *testing.T) {
	var trusted atomic.Bool
	trusted.Store(true)
	d := startDaemonKnowing(t, t.TempDir(), &acptest.History{}, []knownagents.Agent{{Agent: agents.Agent{Name: "fake"}, Trust: trustOnFake{&trusted}}})
	a := open(t, d)
	repo := gitRepo(t)
	from := a.start(&nushiv1.StartChatRequest{Folder: repo})
	a.say(from, "Shop tidy")

	text, failed := callTool(t, d, keyOf(d, from), "chat_new", map[string]any{"text": "Draw the labels", "title": "Rye labels", "worktree": true})
	var made struct{ ID, Project string }
	if failed || json.Unmarshal([]byte(text), &made) != nil || made.Project != repo {
		t.Fatalf("chat_new: %s, failed %v", text, failed)
	}
	chat := a.settled(made.ID).Chat
	if wt := chat.Worktree; wt == nil || wt.Repo != repo || chat.Folder != wt.Path || chat.Folder == repo || !branchExists(repo, wt.Branch) {
		t.Errorf("it works in %v", chat)
	}

	plain := a.start(&nushiv1.StartChatRequest{Folder: t.TempDir()})
	a.say(plain, "Garden notes")
	count := func() int {
		return len(must(a.c.ListChats(t.Context(), connect.NewRequest(&nushiv1.ListChatsRequest{}))).Chats)
	}
	before := count()
	if text, failed = callTool(t, d, keyOf(d, plain), "chat_new", map[string]any{"text": "Draw it", "title": "Beds", "worktree": true}); !failed || !strings.HasPrefix(text, "Couldn't start fake: ") || !strings.HasSuffix(text, "is not in a git repository") {
		t.Errorf("of a plain folder: %s, failed %v", text, failed)
	}
	if n := count(); n != before {
		t.Errorf("%d chats, were %d", n, before)
	}
}
