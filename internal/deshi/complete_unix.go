//go:build unix

package deshi

import (
	"context"
	"errors"
	"strings"
)

// Complete asks the selected connection/model for a chat title without
// opening a session. Deshi neither stores nor logs the prompt or answer,
// but an error can repeat words from the prompt.
func (h *Host) Complete(ctx context.Context, model, instructions, text string) (string, error) {
	connection, name, ok := strings.Cut(model, "/")
	if !ok || connection == "" || name == "" {
		return "", errors.New("the model isn't named by its connection and id")
	}
	lib, err := h.harness()
	if err != nil {
		return "", err
	}
	// Let gateways distinguish title requests from ordinary chat turns.
	answer, err := lib.CompleteWithTitle(ctx, connection, name, instructions, text, "Nushi Titles")
	return answer.Text, err
}
