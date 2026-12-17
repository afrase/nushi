package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
)

// answered counts the answers, each of whose ids (a response's, an
// item's, a call's) is its number: an agent keeps its items by id, so
// two answers of one id would be one item.
var answered atomic.Int64

// The chat completions API, as much of it as the CLIs read.
type (
	chatRequest struct {
		Stream   bool `json:"stream"`
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
		Tools []struct {
			Function struct {
				Name string `json:"name"`
			} `json:"function"`
		} `json:"tools"`
	}
	chatCall struct {
		Index    int          `json:"index"`
		ID       string       `json:"id"`
		Type     string       `json:"type"`
		Function chatFunction `json:"function"`
	}
	chatFunction struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	}
	// chatMessage is a choice's message, and a chunk's delta.
	chatMessage struct {
		Role      string     `json:"role,omitempty"`
		Content   string     `json:"content,omitempty"`
		ToolCalls []chatCall `json:"tool_calls,omitempty"`
	}
	chatChoice struct {
		Index        int          `json:"index"`
		Delta        *chatMessage `json:"delta,omitempty"`
		Message      *chatMessage `json:"message,omitempty"`
		FinishReason *string      `json:"finish_reason"`
	}
	chatUsage struct {
		Prompt     int `json:"prompt_tokens"`
		Completion int `json:"completion_tokens"`
		Total      int `json:"total_tokens"`
	}
	// chatAnswer is a completion, and a chunk of one.
	chatAnswer struct {
		ID      string       `json:"id"`
		Object  string       `json:"object"`
		Model   string       `json:"model"`
		Choices []chatChoice `json:"choices"`
		Usage   *chatUsage   `json:"usage,omitempty"`
	}
)

func (r chatRequest) prompt() string {
	if len(r.Messages) == 0 || r.Messages[len(r.Messages)-1].Role != "user" {
		return ""
	}
	return content(r.Messages[len(r.Messages)-1].Content)
}

func (r chatRequest) tools() []string {
	names := []string{}
	for _, t := range r.Tools {
		names = append(names, t.Function.Name)
	}
	return names
}

// chat answers a chat completion with re: a stream of chunks, the usage
// last, then [DONE]; or one completion.
func chat(w http.ResponseWriter, stream bool, re reply) {
	n := answered.Add(1)
	usage := &chatUsage{Prompt: 100, Completion: 5, Total: 105}
	answer := func(object string, choices ...chatChoice) chatAnswer {
		return chatAnswer{ID: fmt.Sprintf("chatcmpl-%d", n), Object: object, Model: modelID, Choices: append([]chatChoice{}, choices...)}
	}
	var calls []chatCall
	finish := "stop"
	if re.tool != "" {
		calls = []chatCall{{ID: fmt.Sprintf("call_%d", n), Type: "function", Function: chatFunction{Name: re.tool, Arguments: re.args}}}
		finish = "tool_calls"
	}
	if !stream {
		message := &chatMessage{Role: "assistant", Content: answerText, ToolCalls: calls}
		if calls != nil {
			message.Content = ""
		}
		whole := answer("chat.completion", chatChoice{Message: message, FinishReason: &finish})
		whole.Usage = usage
		writeJSON(w, whole)
		return
	}
	e := startEvents(w)
	if calls != nil {
		e.send("", answer("chat.completion.chunk", chatChoice{Delta: &chatMessage{Role: "assistant", ToolCalls: calls}}))
	} else {
		for i, word := range strings.SplitAfter(answerText, " ") {
			delta := &chatMessage{Content: word}
			if i == 0 {
				delta.Role = "assistant"
			}
			e.send("", answer("chat.completion.chunk", chatChoice{Delta: delta}))
		}
	}
	e.send("", answer("chat.completion.chunk", chatChoice{Delta: &chatMessage{}, FinishReason: &finish}))
	last := answer("chat.completion.chunk")
	last.Usage = usage
	e.send("", last)
	e.send("", "[DONE]")
}

// The Responses API, as much of it as Codex reads.
type (
	responsesRequest struct {
		Stream bool            `json:"stream"`
		Input  json.RawMessage `json:"input"` // a string or a list of items
		Tools  []struct {
			Type string `json:"type"`
			Name string `json:"name"`
			// Tools are a namespace's (Codex's MCP servers, mcp__<server>).
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"tools"`
	}
	responsesText struct {
		Type        string   `json:"type"`
		Text        string   `json:"text"`
		Annotations []string `json:"annotations"`
	}
	// responsesItem is an output item: a message or a function call.
	responsesItem struct {
		Type      string          `json:"type"`
		ID        string          `json:"id"`
		Status    string          `json:"status"`
		Role      string          `json:"role,omitempty"`
		Content   []responsesText `json:"content,omitempty"`
		CallID    string          `json:"call_id,omitempty"`
		Namespace string          `json:"namespace,omitempty"`
		Name      string          `json:"name,omitempty"`
		Arguments *string         `json:"arguments,omitempty"`
	}
	responsesUsage struct {
		Input        int `json:"input_tokens"`
		Output       int `json:"output_tokens"`
		Total        int `json:"total_tokens"`
		InputDetails struct {
			Cached int `json:"cached_tokens"`
		} `json:"input_tokens_details"`
		OutputDetails struct {
			Reasoning int `json:"reasoning_tokens"`
		} `json:"output_tokens_details"`
	}
	responsesAnswer struct {
		ID     string          `json:"id"`
		Object string          `json:"object"`
		Model  string          `json:"model"`
		Status string          `json:"status"`
		Output []responsesItem `json:"output"`
		Usage  *responsesUsage `json:"usage,omitempty"`
	}
	responsesEvent struct {
		Type         string           `json:"type"`
		Response     *responsesAnswer `json:"response,omitempty"`
		OutputIndex  *int             `json:"output_index,omitempty"`
		ContentIndex *int             `json:"content_index,omitempty"`
		ItemID       string           `json:"item_id,omitempty"`
		Item         *responsesItem   `json:"item,omitempty"`
		Delta        string           `json:"delta,omitempty"`
	}
)

func (r responsesRequest) prompt() string {
	var s string
	if json.Unmarshal(r.Input, &s) == nil {
		return s
	}
	var items []struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	}
	if json.Unmarshal(r.Input, &items) != nil || len(items) == 0 {
		return ""
	}
	last := items[len(items)-1]
	if last.Role != "user" {
		return "" // a tool's output, or the model's own
	}
	return content(last.Content)
}

// tools are the tools offered, a namespace's each as <namespace>__<tool>
// (Codex offers each MCP server's tools in a namespace, mcp__<server>).
func (r responsesRequest) tools() []string {
	names := []string{}
	for _, t := range r.Tools {
		if t.Type == "namespace" {
			for _, in := range t.Tools {
				names = append(names, t.Name+"__"+in.Name)
			}
			continue
		}
		if t.Name != "" {
			names = append(names, t.Name)
		}
	}
	return names
}

// namespaced is tool, a name tools gave, as its namespace and its name
// there: "" and tool for one outside a namespace.
func (r responsesRequest) namespaced(tool string) (namespace, name string) {
	for _, t := range r.Tools {
		if t.Type != "namespace" {
			continue
		}
		for _, in := range t.Tools {
			if t.Name+"__"+in.Name == tool {
				return t.Name, in.Name
			}
		}
	}
	return "", tool
}

// responses answers req, a Responses request, with re: the events of one
// output item, then response.completed; or the response. A call of a
// namespace's tool names its namespace.
func responses(w http.ResponseWriter, stream bool, re reply, req responsesRequest) {
	n := answered.Add(1)
	resp, msg, fc := fmt.Sprintf("resp_%d", n), fmt.Sprintf("msg_%d", n), fmt.Sprintf("fc_%d", n)
	item := responsesItem{Type: "message", ID: msg, Status: "completed", Role: "assistant",
		Content: []responsesText{{Type: "output_text", Text: answerText, Annotations: []string{}}}}
	if re.tool != "" {
		namespace, name := req.namespaced(re.tool)
		item = responsesItem{Type: "function_call", ID: fc, Status: "completed", CallID: fmt.Sprintf("call_%d", n), Namespace: namespace, Name: name, Arguments: &re.args}
	}
	done := &responsesAnswer{ID: resp, Object: "response", Model: modelID, Status: "completed", Output: []responsesItem{item},
		Usage: &responsesUsage{Input: 100, Output: 5, Total: 105}}
	if !stream {
		writeJSON(w, done)
		return
	}
	zero, none := 0, ""
	e := startEvents(w)
	e.send("response.created", responsesEvent{Type: "response.created",
		Response: &responsesAnswer{ID: resp, Object: "response", Model: modelID, Status: "in_progress", Output: []responsesItem{}}})
	added := item
	added.Status, added.Content = "in_progress", nil
	if re.tool != "" {
		added.Arguments = &none
	}
	e.send("response.output_item.added", responsesEvent{Type: "response.output_item.added", OutputIndex: &zero, Item: &added})
	if re.tool != "" {
		e.send("response.function_call_arguments.delta", responsesEvent{Type: "response.function_call_arguments.delta",
			ItemID: fc, OutputIndex: &zero, Delta: re.args})
	} else {
		for _, word := range strings.SplitAfter(answerText, " ") {
			e.send("response.output_text.delta", responsesEvent{Type: "response.output_text.delta",
				ItemID: msg, OutputIndex: &zero, ContentIndex: &zero, Delta: word})
		}
	}
	e.send("response.output_item.done", responsesEvent{Type: "response.output_item.done", OutputIndex: &zero, Item: &item})
	e.send("response.completed", responsesEvent{Type: "response.completed", Response: done})
}
