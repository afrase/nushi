package jiracloud

import (
	"encoding/json"

	"github.com/afrase/nushi/internal/plaintext"
)

// maxText bounds a one-line field as it's decoded: far over what Jira
// allows a summary (255 characters) or a name.
const maxText = 4 << 10

// text is a one-line string field of Jira's answer that holds someone
// else's words (a summary, a status's or a type's name, a label, a
// person's name, a link's title), plain as it's decoded (plaintext.Line),
// as GitHub's are: the jira_issue tool gives them to an agent, and a
// hidden character could show the reader one thing while the agent reads
// another. Markdown fields (a description, a comment) are written by adf
// instead; ids, keys and enums stay strings.
type text string

// UnmarshalJSON decodes a JSON string (or null, which is "") through
// plaintext.Line.
func (t *text) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	*t = text(plaintext.Line(s, maxText))
	return nil
}

// texts are a list of text as plain strings.
func texts(l []text) []string {
	if l == nil {
		return nil
	}
	out := make([]string, len(l))
	for i, t := range l {
		out[i] = string(t)
	}
	return out
}
