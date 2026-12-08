package jiracloud

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
)

// hidden is what a field of someone's could carry to show the reader one
// thing while an agent reads another: a bidi override, a zero-width
// space, a tag character, a line break that would start a line of its
// own in jira_issue's text.
const hidden = "\u202e\u200b\U000E0041\n"

// oneLine are the keys of the one-line fields of someone's words.
var oneLine = map[string]bool{"summary": true, "displayName": true, "name": true, "inward": true, "outward": true, "title": true, "filename": true, "value": true}

// hiding is v with hidden put after the first character of each one-line
// field of someone's words.
func hiding(v any) any {
	switch v := v.(type) {
	case map[string]any:
		for k, e := range v {
			if s, ok := e.(string); ok && oneLine[k] && s != "" {
				v[k] = s[:1] + hidden + s[1:]
				continue
			}
			v[k] = hiding(e)
		}
	case []any:
		for i, e := range v {
			v[i] = hiding(e)
		}
	}
	return v
}

// serveHiding answers route with the test file name, hidden put in.
func serveHiding(t *testing.T, f *fake, route, name string, more func(map[string]any)) {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	hiding(v)
	if more != nil {
		more(v.(map[string]any))
	}
	f.routes[route] = func(w http.ResponseWriter, _ *http.Request) { _ = json.NewEncoder(w).Encode(v) }
}

// Every one-line field of someone's words that jira_issue and
// jira_transitions give an agent is decoded plain, as GitHub's are: no
// control or format character, no line break.
func TestOneLineFieldsArePlain(t *testing.T) {
	f := issueFake(t)
	serveHiding(t, f, "GET /rest/api/3/issue/SCRUM-5", "issue.json", func(v map[string]any) {
		v["fields"].(map[string]any)["labels"] = []any{"r" + hidden + "elease"}
	})
	serveHiding(t, f, "GET /rest/api/3/issue/SCRUM-5/comment", "comments.json", nil)
	serveHiding(t, f, "GET /rest/api/3/issue/SCRUM-5/remotelink", "remotelink.json", nil)
	serveHiding(t, f, "GET /rest/api/3/issue/SCRUM-5/transitions", "transitions.json", nil)
	c := f.client()
	is, err := c.Issue(t.Context(), "SCRUM-5")
	if err != nil {
		t.Fatal(err)
	}
	moves, err := c.Transitions(t.Context(), "SCRUM-5")
	if err != nil {
		t.Fatal(err)
	}
	if is.Summary != "ADF sample: what Jira's editor makes" || is.Status != "To Do" || is.Type != "Task" || is.Priority != "Medium" ||
		is.Reporter != "Test User" || len(is.Labels) != 1 || is.Labels[0] != "release" {
		t.Errorf("fields: %q %q %q %q %q %q", is.Summary, is.Status, is.Type, is.Priority, is.Reporter, is.Labels)
	}
	if len(is.Subtasks) != 1 || is.Subtasks[0].Summary != "A subtask of the sample" || is.Links[0].Relation != "is blocked by" ||
		is.Links[0].Issue.Summary != "Task 1" || is.RemoteLinks[0].Title != "PR #1: the sample" || is.Comments[1].Author != "Test User" {
		t.Errorf("refs: %+v %+v %+v", is.Subtasks, is.Links, is.RemoteLinks)
	}
	b, err := json.Marshal([]any{is, moves})
	if err != nil {
		t.Fatal(err)
	}
	var all any
	if err := json.Unmarshal(b, &all); err != nil {
		t.Fatal(err)
	}
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, e := range v {
				if s, ok := e.(string); ok && k != "Description" && k != "Body" && k != "AcceptanceCriteria" && strings.ContainsAny(s, "\u202e\u200b\n") {
					t.Errorf("%s kept a hidden character: %q", k, s)
				}
				walk(e)
			}
		case []any:
			for _, e := range v {
				if s, ok := e.(string); ok && strings.ContainsAny(s, "\u202e\u200b\n") {
					t.Errorf("a list kept a hidden character: %q", s)
				}
				walk(e)
			}
		}
	}
	walk(all)
}
