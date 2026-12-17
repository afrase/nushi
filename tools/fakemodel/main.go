// Command fakemodel is a model on loopback for running an agent's real
// CLI through Nushi without a real model or a key: the harness update
// check in docs/development.md's Working notes, which has each CLI's
// recipe. It answers OpenAI's chat completions (Ante, Pi, PiG, oh-my-pi,
// OpenCode, Freehand) and Responses (Codex), streamed or not, and lists
// one model, fake-1. Claude's Messages API is claude-acp-go's fakeapi.
//
// Every answer is "Hello from the fake model.", but for a prompt (the
// last message, the user's) that holds CALL <tool> and, after it, the
// call's arguments as JSON: then it calls that tool, when the request
// offers one of that name (a tool in a namespace, as Codex offers an MCP
// server's, by <namespace>__<tool>: mcp__nushi__chat_send). What follows
// a tool's result is text again, so a turn ends. Each request is logged
// on stderr: the API, the tools offered and the start of the prompt.
//
//	go run ./tools/fakemodel -addr 127.0.0.1:8471
//
// It prints the base URL to give the CLI and serves until stopped. It
// listens on loopback only.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:0", "where to listen, on loopback")
	flag.Parse()
	host, _, err := net.SplitHostPort(*addr)
	if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
		log.Fatalf("fakemodel: %s isn't a loopback address", *addr)
	}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	_, _ = fmt.Fprintf(os.Stdout, "fakemodel: http://%s/v1\n", ln.Addr())
	log.Fatal(http.Serve(ln, handler(log.New(os.Stderr, "", log.Ltime)))) //nolint:gosec // a fake on loopback, run by hand: no timeouts wanted
}
