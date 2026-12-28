//go:build unix

package deshi

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"

	acp "github.com/afrase/acp-go/unstable"
	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/imagefit"
	"github.com/afrase/nushi/internal/model"
)

// What a server takes of an image, as the library's Image says: a long edge
// of 2,000 pixels, and 5 MB in base64.
const (
	maxEdge  = 2000
	maxImage = 5_000_000 / 4 * 3
)

// prompt is a message of Nushi's as the library takes it: the user's own
// words apart from what Nushi adds, which goes as notes. A prompt that names
// no message is Nushi's own (a hidden turn's), and all of it is the text, in which
// a /name loads no skill.
func prompt(blocks []acp.ContentBlock) (harness.Prompt, error) {
	var p harness.Prompt
	named := slices.ContainsFunc(blocks, func(b acp.ContentBlock) bool {
		if b.Text == nil {
			return false
		}
		_, own := model.MessageID(b.Text.Meta)
		return own
	})
	for _, b := range blocks {
		switch {
		case b.Text != nil:
			id, own := model.MessageID(b.Text.Meta)
			switch {
			case own:
				p.ID, p.Text, p.Slash = id, b.Text.Text, typedWords(b.Text.Text)
			case !named:
				p.Text = strings.TrimPrefix(p.Text+"\n\n"+b.Text.Text, "\n\n")
			default:
				p.Notes = append(p.Notes, harness.Note{Kind: "nushi", Text: b.Text.Text})
			}
		case b.ResourceLink != nil:
			path := b.ResourceLink.URI
			if u, err := url.Parse(path); err == nil && u.Scheme == "file" {
				path = u.Path
			}
			p.Notes = append(p.Notes, harness.Note{Kind: "file", Attrs: [][2]string{{"path", path}}, Text: "The user attached this file."})
		case b.Image != nil:
			i, err := fitted(b.Image)
			if err != nil {
				return p, err
			}
			p.Images = append(p.Images, i)
		}
	}
	return p, nil
}

// fitted is i small enough for a server.
func fitted(i *acp.ImageContent) (harness.Image, error) {
	data, err := base64.StdEncoding.DecodeString(i.Data)
	if err != nil {
		return harness.Image{}, fmt.Errorf("an image can't be read: %w", err)
	}
	return fit(harness.Image{Type: i.MimeType, Data: data})
}

// fit makes an image small enough for a server, one of the user's or one that a
// tool gave (harness.Config.Fit). One that can't be read is refused here: the
// server would refuse it with every later message too.
func fit(i harness.Image) (harness.Image, error) {
	data, kind, ok := imagefit.Fit(i.Data, i.Type, maxImage, maxEdge)
	if !ok {
		return harness.Image{}, errors.New("an image is too large for the model, also when it is made smaller")
	}
	if err := imagefit.Check(data, kind); err != nil {
		return harness.Image{}, fmt.Errorf("an image can't be read: %w", err)
	}
	return harness.Image{Type: kind, Data: data}, nil
}

// causeChat is why another chat's message is there: the user didn't write it.
const causeChat = "chat"

// fromAChat says that a message is another chat's agent's, or that a turn there
// has ended, by the tag that Nushi puts in front.
func fromAChat(notes []harness.Note) bool {
	return slices.ContainsFunc(notes, func(n harness.Note) bool {
		return strings.HasPrefix(n.Text, "<nushi-from-chat ") || strings.HasPrefix(n.Text, "<nushi-chat-ended ")
	})
}
