package main

import (
	"bufio"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/afrase/nushi/internal/testcheck"
)

// serve is the fake on a test server, and a POST of body to its path
// answered: its status and body.
func serve(t *testing.T) func(method, path, body string) (int, string) {
	t.Helper()
	srv := httptest.NewServer(handler(log.New(io.Discard, "", 0)))
	t.Cleanup(srv.Close)
	return func(method, path, body string) (int, string) {
		req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, strings.NewReader(body))
		testcheck.NoErr(t, err)
		res, err := srv.Client().Do(req)
		testcheck.NoErr(t, err)
		defer res.Body.Close() //nolint:errcheck // read whole
		b, err := io.ReadAll(res.Body)
		testcheck.NoErr(t, err)
		return res.StatusCode, string(b)
	}
}

// data is each event's data in a stream, and the names of the named ones.
func data(stream string) (datas, names []string) {
	sc := bufio.NewScanner(strings.NewReader(stream))
	for sc.Scan() {
		if d, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
			datas = append(datas, d)
		}
		if n, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
			names = append(names, n)
		}
	}
	return datas, names
}

func TestModels(t *testing.T) {
	status, body := serve(t)("GET", "/v1/models", "")
	if status != 200 || !strings.Contains(body, `"id":"fake-1"`) {
		t.Errorf("%d %s", status, body)
	}
}

// A chat completion streams the text word by word, then the finish, the
// usage and [DONE]; asked for a tool it offers, it calls it with the
// prompt's arguments; one it doesn't offer, or a tool's result, gets the
// text; unstreamed, one completion.
func TestChatCompletions(t *testing.T) {
	post := serve(t)
	ask := func(prompt string, stream bool, tools ...string) string {
		req := map[string]any{"model": "fake-1", "stream": stream, "messages": []any{map[string]any{"role": "user", "content": prompt}}}
		var offered []any
		for _, name := range tools {
			offered = append(offered, map[string]any{"type": "function", "function": map[string]any{"name": name}})
		}
		req["tools"] = offered
		status, body := post("POST", "/v1/chat/completions", testcheck.JSON(t, req))
		if status != 200 {
			t.Fatalf("%d %s", status, body)
		}
		return body
	}
	datas, _ := data(ask("Say hi.", true))
	var text strings.Builder
	for _, d := range datas[:len(datas)-1] {
		var c struct {
			Choices []struct {
				Delta struct{ Content string }
			}
		}
		testcheck.NoErr(t, json.Unmarshal([]byte(d), &c))
		for _, ch := range c.Choices {
			text.WriteString(ch.Delta.Content)
		}
	}
	if text.String() != answerText || datas[len(datas)-1] != "[DONE]" || !strings.Contains(datas[len(datas)-2], `"usage"`) ||
		!strings.Contains(datas[len(datas)-3], `"finish_reason":"stop"`) {
		t.Errorf("text %q, stream %q", text.String(), datas)
	}
	body := ask(`Run it. CALL Bash {"command": "echo hi"}`, true, "Read", "Bash")
	if !strings.Contains(body, `"name":"Bash"`) || !strings.Contains(body, `"arguments":"{\"command\": \"echo hi\"}"`) ||
		!strings.Contains(body, `"finish_reason":"tool_calls"`) {
		t.Errorf("a call: %s", body)
	}
	if body := ask("CALL Bash", true, "Read"); strings.Contains(body, "tool_calls") {
		t.Errorf("a tool not offered: %s", body)
	}
	if body := ask("CALL Bash", false, "Bash"); !strings.Contains(body, `"object":"chat.completion"`) || !strings.Contains(body, `"arguments":"{}"`) {
		t.Errorf("unstreamed: %s", body)
	}
	after := `{"stream": true, "tools": [{"type": "function", "function": {"name": "Bash"}}], "messages": [
		{"role": "user", "content": [{"type": "text", "text": "CALL Bash"}]},
		{"role": "assistant", "tool_calls": [{"id": "call_1", "type": "function", "function": {"name": "Bash", "arguments": "{}"}}]},
		{"role": "tool", "tool_call_id": "call_1", "content": "hi"}]}`
	if _, body := post("POST", "/v1/chat/completions", after); strings.Contains(body, "tool_calls") || !strings.Contains(body, "fake") {
		t.Errorf("after a tool's result: %s", body)
	}
	if status, _ := post("POST", "/v1/chat/completions", "{"); status != 400 {
		t.Errorf("a broken request: %d", status)
	}
}

// A Responses request streams its events, response.completed last; a
// function call is one output item with the prompt's arguments; a list
// of input items is read by its last.
func TestResponses(t *testing.T) {
	post := serve(t)
	_, body := post("POST", "/v1/responses", `{"model": "fake-1", "stream": true, "input": "Say hi."}`)
	datas, names := data(body)
	want := []string{"response.created", "response.output_item.added"}
	for range strings.FieldsSeq(answerText) {
		want = append(want, "response.output_text.delta")
	}
	want = append(want, "response.output_item.done", "response.completed")
	if strings.Join(names, " ") != strings.Join(want, " ") || len(datas) != len(names) || !strings.Contains(datas[len(datas)-1], answerText) {
		t.Errorf("events %q, data %q", names, datas)
	}
	call := `{"stream": true, "tools": [{"type": "function", "name": "shell"}], "input": [
		{"type": "message", "role": "developer", "content": [{"type": "input_text", "text": "Be brief."}]},
		{"type": "message", "role": "user", "content": [{"type": "input_text", "text": "CALL shell {\"command\": [\"ls\"]}"}]}]}`
	if _, body := post("POST", "/v1/responses", call); !strings.Contains(body, `"type":"function_call"`) ||
		!strings.Contains(body, `"name":"shell"`) || !strings.Contains(body, "response.function_call_arguments.delta") {
		t.Errorf("a call: %s", body)
	}
	namespaced := `{"stream": true, "tools": [{"type": "namespace", "name": "mcp__garden", "tools": [{"type": "function", "name": "plant"}]}],
		"input": [{"type": "message", "role": "user", "content": [{"type": "input_text", "text": "CALL mcp__garden__plant {\"seed\": \"basil\"}"}]}]}`
	if _, body := post("POST", "/v1/responses", namespaced); !strings.Contains(body, `"namespace":"mcp__garden","name":"plant"`) {
		t.Errorf("a namespace's tool: %s", body)
	}
	_, first := post("POST", "/v1/responses", `{"input": "Say hi."}`)
	if _, second := post("POST", "/v1/responses", `{"input": "Say hi."}`); first == second {
		t.Errorf("two answers with one id: %s", first)
	}
	after := `{"stream": false, "tools": [{"type": "function", "name": "shell"}], "input": [
		{"type": "message", "role": "user", "content": [{"type": "input_text", "text": "CALL shell"}]},
		{"type": "function_call", "call_id": "call_1", "name": "shell", "arguments": "{}"},
		{"type": "function_call_output", "call_id": "call_1", "output": "a.txt"}]}`
	if _, body := post("POST", "/v1/responses", after); !strings.Contains(body, `"status":"completed"`) || strings.Contains(body, "function_call") {
		t.Errorf("after a tool's result: %s", body)
	}
}

// A prompt's CALL takes the tool's name and its arguments, which must be
// JSON; without, the arguments are empty.
func TestReplyTo(t *testing.T) {
	for _, c := range []struct {
		prompt string
		want   reply
	}{
		{"Hello", reply{}},
		{`CALL write_file {"path": "a.md"}`, reply{"write_file", `{"path": "a.md"}`}},
		{"Please CALL write_file now", reply{"write_file", "{}"}},
		{"CALL write_file {not json}", reply{"write_file", "{}"}},
		{"CALL unknown", reply{}},
	} {
		if got := replyTo(c.prompt, []string{"write_file"}); got != c.want {
			t.Errorf("%q: %+v, want %+v", c.prompt, got, c.want)
		}
	}
}
