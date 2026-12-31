//go:build unix

package deshi

import (
	"context"
	"errors"
	"strings"
)

// Complete asks a model, named as a chat's model option names it
// ("connection/model"), for one answer to text, with no chat
// (chats.Completer). Deshi keeps and logs nothing of either, and asks no other
// connection. Its error can repeat words of the text.
func (h *Host) Complete(ctx context.Context, model, instructions, text string) (string, error) {
	connection, name, ok := strings.Cut(model, "/")
	if !ok || connection == "" || name == "" {
		return "", errors.New("the model isn't named by its connection and id")
	}
	lib, err := h.harness()
	if err != nil {
		return "", err
	}
	answer, err := lib.Complete(ctx, connection, name, instructions, text)
	return answer.Text, err
}
