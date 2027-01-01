//go:build unix

package deshi

import (
	_ "embed"
	"strings"

	harness "github.com/afrase/deshi"
	templates "github.com/afrase/deshi/prompt"
)

//go:embed prompts/default.md
var defaultMarkdown string

//go:embed prompts/fixed.md
var fixedMarkdown string

// defaultPrompt expands the library prompt before Settings or the user's
// template engine sees the editable text.
func defaultPrompt() string {
	return strings.ReplaceAll(strings.TrimSpace(defaultMarkdown), "{{.DeshiPrompt}}", harness.DefaultPrompt())
}

// nushisPrompt is the literal text that follows even a custom template.
var nushisPrompt = strings.TrimSpace(fixedMarkdown)

// fromUser is the line before the user's own instructions.
const fromUser = "User instructions:"

// Prompts gives Settings the editable default and the read-only part.
func (h *Host) Prompts() (deshis, nushis string) { return defaultPrompt(), nushisPrompt }

// prompt is the first part of a chat's system prompt, as the chat is made: the
// user's template, or the default for Deshi in Nushi.
func (h *Host) prompt() string {
	if own := wish(h.wished().Prompt); own != "" {
		return own
	}
	return defaultPrompt()
}

// instructions uses the same facts as the first part. A condition can leave
// the chat with no instructions of the user's, so add the heading last.
func (h *Host) instructions(data templates.Data) (string, error) {
	text := wish(h.wished().Instructions)
	if text == "" {
		return "", nil
	}
	own, err := templates.Render(text, data)
	if err != nil {
		return "", err
	}
	own = strings.TrimSpace(own)
	if own == "" {
		return "", nil
	}
	return fromUser + "\n" + own, nil
}

func (h *Host) livePlans() bool {
	read := h.wished().LivePlans
	return read == nil || read()
}

func (h *Host) pruneContext() bool {
	read := h.wished().PruneContext
	return read != nil && read()
}

// projectInstructions follows the setting whenever Deshi reloads a folder's files.
func (h *Host) projectInstructions(folder string) bool {
	read := h.wished().ProjectInstructions
	return read == nil || read(folder)
}

// modelsDev says whether the library may use the public list of models now.
func (h *Host) modelsDev() bool {
	read := h.wished().ModelsDev
	return read != nil && read()
}

// wish is a text the user set, without blanks around it; "" for none.
func wish(read func() string) string {
	if read == nil {
		return ""
	}
	return strings.TrimSpace(read())
}
