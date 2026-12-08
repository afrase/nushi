package e2e

import (
	"bytes"
	"context"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	"github.com/afrase/nushi/internal/features/chats"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
)

// A phone takes a chat's larger images as references and each on its own
// (ADR 0099); the Mac, which doesn't ask, gets them inline as before.
func TestImagesAsReferences(t *testing.T) {
	ctx := context.Background()
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	mac := open(t, d)
	phone := openAt(t, d.devices)
	big, small := acptest.NoisePNG(200, 150, 1), acptest.NoisePNG(4, 4, 1)
	if len(big) <= 64<<10 || len(small) > 64<<10 {
		t.Fatalf("sizes: %d, %d", len(big), len(small))
	}
	start := func() string {
		return must(phone.c.StartChat(ctx, connect.NewRequest(&nushiv1.StartChatRequest{Agent: "codex", Folder: t.TempDir()}))).ChatId
	}
	id, other := start(), start()

	// The phone's events, with references.
	evCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := phone.c.Events(evCtx, connect.NewRequest(&nushiv1.EventsRequest{ImageRefs: true}))
	if err != nil || !stream.Receive() {
		t.Fatalf("events: %v", err)
	}
	must(phone.c.SendPrompt(ctx, connect.NewRequest(&nushiv1.SendPromptRequest{ChatId: id, Text: "look",
		Images: []*nushiv1.ImageData{{MimeType: "image/png", Data: big}, {MimeType: "image/png", Data: small}}})))
	mac.waitFor("the reply", turnEnded(id))
	for {
		if !stream.Receive() {
			t.Fatalf("the phone's events ended before the message with its images: %v", stream.Err())
		}
		if it := stream.Msg().GetItem().GetItem(); it != nil && len(it.Images) == 2 {
			checkRefs(t, "an event", it.Images, big, small)
			break
		}
	}

	// With it: the big one a reference, the small one inline.
	snap := must(phone.c.GetChat(ctx, connect.NewRequest(&nushiv1.GetChatRequest{ChatId: id, Recent: 80, ImageRefs: true})))
	checkRefs(t, "GetChat", snap.Items[0].Images, big, small)
	phone.say(id, "and again")
	last := must(phone.c.GetChat(ctx, connect.NewRequest(&nushiv1.GetChatRequest{ChatId: id, Recent: 1})))
	page := must(phone.c.GetChatItems(ctx, connect.NewRequest(&nushiv1.GetChatItemsRequest{ChatId: id, Before: last.Items[0].Id, ImageRefs: true})))
	checkRefs(t, "GetChatItems", page.Items[0].Images, big, small)
	// A page without the flag (a phone page from before v0.19.2): the
	// image the chat holds as a reference (ADR 0105) goes as one all the
	// same, never read back, and the small one inline.
	page = must(mac.c.GetChatItems(ctx, connect.NewRequest(&nushiv1.GetChatItemsRequest{ChatId: id, Before: last.Items[0].Id})))
	checkRefs(t, "GetChatItems without image_refs", page.Items[0].Images, big, small)

	// The reference brings the bytes, over the device's API (not macOnly),
	// from that chat only.
	ref := snap.Items[0].Images[0].Sha256
	got := must(phone.c.GetChatImage(ctx, connect.NewRequest(&nushiv1.GetChatImageRequest{ChatId: id, Sha256: ref})))
	if !bytes.Equal(got.Data, big) {
		t.Errorf("GetChatImage: %d bytes", len(got.Data))
	}
	refused := func(chat, hash string, code connect.Code) {
		t.Helper()
		_, err := phone.c.GetChatImage(ctx, connect.NewRequest(&nushiv1.GetChatImageRequest{ChatId: chat, Sha256: hash}))
		if connect.CodeOf(err) != code {
			t.Errorf("GetChatImage(%s, %.12s): %v, want %v", chat, hash, err, code)
		}
	}
	refused(other, ref, connect.CodeNotFound)                               // another chat's
	refused(id, chats.ImageHash([]byte("made up")), connect.CodeNotFound)   // none of its own
	refused(id, "../../settings.json", connect.CodeInvalidArgument)         // not a hash
	refused("no-such-chat", ref, connect.CodeNotFound)                      // no chat
	refused(id, chats.ImageHash(nil)[:63]+"G", connect.CodeInvalidArgument) // not lowercase hex

	// A tool call's image (a browser's screenshot, say) is a reference too,
	// on the fake agent shaped like Claude's.
	id = must(phone.c.StartChat(ctx, connect.NewRequest(&nushiv1.StartChatRequest{Folder: t.TempDir()}))).ChatId
	phone.send(id, "take a screenshot")
	phone.waitFor("the screenshot", turnEnded(id))
	shot := acptest.Screenshot()
	var call *nushiv1.Item
	for _, it := range must(phone.c.GetChat(ctx, connect.NewRequest(&nushiv1.GetChatRequest{ChatId: id, Recent: 80, ImageRefs: true}))).Items {
		if it.Kind == nushiv1.ItemKind_ITEM_KIND_TOOL_CALL && len(it.Images) > 0 {
			call = it
		}
	}
	if call == nil || len(call.Images) != 1 {
		t.Fatalf("no tool call with an image: %v", call)
	}
	if img := call.Images[0]; len(img.Data) != 0 || img.Sha256 != chats.ImageHash(shot) || img.Size != int64(len(shot)) || img.Width != 200 || img.Height != 150 {
		t.Fatalf("the tool call's image: %d bytes, %q, size %d, %dx%d", len(img.Data), img.Sha256, img.Size, img.Width, img.Height)
	}
	got = must(phone.c.GetChatImage(ctx, connect.NewRequest(&nushiv1.GetChatImageRequest{ChatId: id, Sha256: call.Images[0].Sha256})))
	if !bytes.Equal(got.Data, shot) {
		t.Errorf("GetChatImage of the tool call's: %d bytes", len(got.Data))
	}
}

// checkRefs checks images are big as a reference and small inline.
func checkRefs(t *testing.T, where string, images []*nushiv1.ImageData, big, small []byte) {
	t.Helper()
	if len(images) != 2 {
		t.Fatalf("%s: %d images", where, len(images))
	}
	b, s := images[0], images[1]
	if len(b.Data) != 0 || b.Sha256 != chats.ImageHash(big) || b.Size != int64(len(big)) || b.Width != 200 || b.Height != 150 || b.MimeType != "image/png" {
		t.Errorf("%s: the big image: %d bytes, %q, size %d, %dx%d", where, len(b.Data), b.Sha256, b.Size, b.Width, b.Height)
	}
	if !bytes.Equal(s.Data, small) || s.Sha256 != "" {
		t.Errorf("%s: the small image: %d bytes, %q", where, len(s.Data), s.Sha256)
	}
}

// An event of an item whose image the chat holds as a reference (ADR
// 0105) brings it as one to a client that didn't ask for references too
// (a phone page from before v0.19.2, which shows it as failed): nothing
// is read back for it, and one whose copy lost it comes the same way,
// never as empty bytes.
func TestAnEventOfAHeldImage(t *testing.T) {
	ctx := context.Background()
	d := startDaemon(t, t.TempDir(), &acptest.History{})
	mac := open(t, d)
	big := acptest.NoisePNG(200, 150, 1)
	id := mac.start(&nushiv1.StartChatRequest{Agent: "codex", Folder: t.TempDir()})
	must(mac.c.SendPrompt(ctx, connect.NewRequest(&nushiv1.SendPromptRequest{ChatId: id, Text: "look",
		Images: []*nushiv1.ImageData{{MimeType: "image/png", Data: big}}})))
	mac.waitFor("the reply", turnEnded(id))
	user := must(mac.c.GetChat(ctx, connect.NewRequest(&nushiv1.GetChatRequest{ChatId: id, ImageRefs: true}))).Items[0]
	ref := user.Images[0]

	// As a later change of the item would send it (the chat holds it so).
	held := model.Image{MimeType: "image/png", Hash: ref.Sha256, Size: ref.Size, Width: int(ref.Width), Height: int(ref.Height)}
	gone := held
	gone.Hash = chats.ImageHash([]byte("not in the copy"))
	d.hub.Publish(model.Event{ChatID: id, Item: &model.Item{ID: user.Id, Kind: model.UserMessage, Text: "look", Images: []model.Image{held, gone}}})
	e := mac.waitFor("the item's event", func(e *nushiv1.EventsResponse) bool { return e.GetItem().GetItem().GetId() == user.Id })
	imgs := e.GetItem().GetItem().Images
	if len(imgs) != 2 {
		t.Fatalf("the event's images: %v", imgs)
	}
	for i, want := range []string{chats.ImageHash(big), gone.Hash} {
		if imgs[i].Sha256 != want || len(imgs[i].Data) != 0 {
			t.Errorf("image %d: %d bytes, %q, want a reference", i, len(imgs[i].Data), imgs[i].Sha256)
		}
	}
}
