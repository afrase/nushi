package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

// modelID is the one model it lists and answers as.
const modelID = "fake-1"

// answerText is what every reply says that calls no tool.
const answerText = "Hello from the fake model."

// callRE is a prompt's ask for a tool call: CALL, the tool's name, then
// optionally its arguments as a JSON object.
var callRE = regexp.MustCompile(`(?s)\bCALL ([\w.:-]+)(?:\s+(\{.*\}))?`)

// reply is what a request gets: a call of a tool it offers when its prompt
// asks for one, else the text.
type reply struct {
	tool, args string // tool "" for the text
}

// replyTo reads prompt, the last message when it is the user's ("" when
// the last is a tool's result), against the tools offered.
func replyTo(prompt string, tools []string) reply {
	m := callRE.FindStringSubmatch(prompt)
	if len(m) < 3 || !slices.Contains(tools, m[1]) {
		return reply{}
	}
	args := m[2]
	if args == "" || !json.Valid([]byte(args)) {
		args = "{}"
	}
	return reply{tool: m[1], args: args}
}

// content is a message's text: a string, or the text of its parts.
func content(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct{ Text string }
	_ = json.Unmarshal(raw, &parts) // not text: none
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

// handler serves the APIs, logging each request on logger.
func handler(logger *log.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, _ *http.Request) {
		type model struct {
			ID      string `json:"id"`
			Object  string `json:"object"`
			OwnedBy string `json:"owned_by"`
		}
		writeJSON(w, struct {
			Object string  `json:"object"`
			Data   []model `json:"data"`
		}{"list", []model{{modelID, "model", "fakemodel"}}})
	})
	mux.HandleFunc("POST /v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		var req chatRequest
		if !decode(w, r, &req) {
			return
		}
		prompt, tools := req.prompt(), req.tools()
		logger.Printf("chat: tools %v: %.160q", tools, prompt)
		chat(w, req.Stream, replyTo(prompt, tools))
	})
	mux.HandleFunc("POST /v1/responses", func(w http.ResponseWriter, r *http.Request) {
		var req responsesRequest
		if !decode(w, r, &req) {
			return
		}
		prompt, tools := req.prompt(), req.tools()
		logger.Printf("responses: tools %v: %.160q", tools, prompt)
		responses(w, req.Stream, replyTo(prompt, tools), req)
	})
	return mux
}

// decode reads r's JSON body into v, or answers 400.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		http.Error(w, fmt.Sprintf(`{"error":{"message":%q,"type":"invalid_request_error"}}`, err.Error()), http.StatusBadRequest)
		return false
	}
	return true
}

// writeJSON answers v.
func writeJSON(w http.ResponseWriter, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b) // the client went
}

// events writes server-sent events, flushed one by one.
type events struct{ w http.ResponseWriter }

func startEvents(w http.ResponseWriter) events {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	return events{w}
}

// send writes one event: named when name isn't "", its data v as JSON
// (or as it is when a string).
func (e events) send(name string, v any) {
	data, ok := v.(string)
	if !ok {
		b, err := json.Marshal(v)
		if err != nil {
			log.Printf("fakemodel: %v", err)
			return
		}
		data = string(b)
	}
	if name != "" {
		_, _ = fmt.Fprintf(e.w, "event: %s\n", name)
	}
	_, _ = fmt.Fprintf(e.w, "data: %s\n\n", data)
	if f, ok := e.w.(http.Flusher); ok {
		f.Flush()
	}
}
