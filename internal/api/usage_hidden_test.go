package api

import (
	"testing"

	"github.com/afrase/nushi/internal/model"
)

// The usage report names no hidden chat (the assistant's while it is off,
// ADR 0168), nor its home among the folders, nor its home before it moved
// (an earlier session's folder); the totals keep its turns.
func TestUsageLeavesHiddenChatsOut(t *testing.T) {
	r := model.UsageReport{
		Totals:  model.UsageTotals{Turns: 3},
		Folders: []model.UsageGroup{{Key: "/work/app"}, {Key: "/home/sam/.nushi/assistant"}, {Key: "/data/assistant/home"}},
		Chats:   []model.UsageChat{{ID: "c1", Title: "Fix the build"}, {ID: "a1", Title: "Assistant"}},
	}
	got := withoutChats(r, []model.ChatRecord{{ID: "a1", Folder: "/home/sam/.nushi/assistant", Assistant: true,
		Earlier: []model.AgentSession{{ID: "s0", Folder: "/data/assistant/home"}}}})
	if len(got.Chats) != 1 || got.Chats[0].ID != "c1" || len(got.Folders) != 1 || got.Folders[0].Key != "/work/app" || got.Totals.Turns != 3 {
		t.Errorf("report = %+v", got)
	}
	if len(r.Chats) != 2 || len(r.Folders) != 3 {
		t.Errorf("the report given changed: %+v", r)
	}
	if same := withoutChats(r, nil); len(same.Chats) != 2 {
		t.Errorf("nothing hidden: %+v", same)
	}
}
