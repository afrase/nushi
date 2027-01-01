//go:build unix

package e2e

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"connectrpc.com/connect"
	"github.com/afrase/deshi/fake"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/features/chats"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/testcheck"
)

// A phone sees a reply but not the tool call that supplied its image.
// Deshi's filename must still identify the chat's own image after restart.
func TestDeshiMarkdownImage(t *testing.T) {
	png := acptest.NoisePNG(12, 12, 1)
	hash := chats.ImageHash(png)
	name := hash[:32] + ".png"
	text := "![Loaf]($DESHI_CHAT/img/" + name + ")"
	b := newBakery(t, fake.Reply{fake.Call{Tool: "view_image", Arguments: `{"path":"bread.png"}`}}, fake.Reply{fake.Text(text)})
	path := filepath.Join(b.folder, "bread.png")
	testcheck.NoErr(t, os.WriteFile(path, png, 0o600))
	b.say(b.id, "Show the loaf")
	testcheck.NoErr(t, os.Remove(path))
	for _, restart := range []bool{false, true} {
		if restart {
			b.app = b.d.reopen(t)
		}
		phone := openAt(t, b.d.devices)
		page := must(phone.c.GetChat(t.Context(), connect.NewRequest(&nushiv1.GetChatRequest{ChatId: b.id, Recent: 1, ImageRefs: true})))
		if len(page.Items) != 1 || page.Items[0].Text != text || len(page.OlderImages) != 1 {
			t.Fatalf("restart %t: %d items, %d older images", restart, len(page.Items), len(page.OlderImages))
		}
		img := page.OlderImages[0]
		if img.Sha256 != hash || len(img.Data) != 0 {
			t.Fatalf("older image %q, %d bytes", img.Sha256, len(img.Data))
		}
		saved, err := os.ReadFile(filepath.Join(os.Getenv("DESHI_HOME"), "sessions", page.Chat.SessionId, "img", name))
		testcheck.NoErr(t, err)
		got := must(phone.c.GetChatImage(t.Context(), connect.NewRequest(&nushiv1.GetChatImageRequest{ChatId: b.id, Sha256: img.Sha256})))
		if !bytes.Equal(got.Data, saved) {
			t.Fatal("the phone got a different picture")
		}
	}
}
