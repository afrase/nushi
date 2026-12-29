package chats

import (
	"reflect"
	"time"

	"github.com/afrase/nushi/internal/model"
)

// commandAgent runs commands as direct children of the daemon. It reports
// their PIDs and start times, so a reused PID doesn't count for this chat.
type commandAgent interface {
	CommandProcesses() []model.Process
}

// AgentMemory reports the processes to measure for each open chat, plus
// the in-memory transcript size for agents that run in the daemon. A side
// chat shares the agent and counts with its parent. Never load a copy or
// wake an agent for the status bar.
func (s *Service) AgentMemory() (roots map[string][]model.Process, transcripts map[string]uint64) {
	roots, transcripts = map[string][]model.Process{}, map[string]uint64{}
	for _, c := range s.openChats() {
		var agent commandAgent
		c.mu.Lock()
		switch {
		case c.agent == nil:
		case c.kind.inProcess():
			id := c.id
			if c.parent != nil {
				id = c.parent.id
			} else {
				agent, _ = c.agent.(commandAgent)
			}
			transcripts[id] += transcriptBytes(c.items, c.base)
		case c.parent == nil && c.agent.Pid() > 0:
			roots[c.id] = []model.Process{{Pid: c.agent.Pid()}}
		}
		c.mu.Unlock()
		if agent != nil { // once for all its sessions, outside the chat's lock
			roots[c.id] = agent.CommandProcesses()
		}
	}
	return roots, transcripts
}

// transcriptBytes measures the storage of the transcript, not an exclusive
// share of the Go heap. Count the slots for inherited side chat items,
// but not the parent's text and images again. Use len for that prefix:
// on RestoreSide, its capacity includes the side chat's own items too.
func transcriptBytes(items, base []model.Item) uint64 {
	return uint64(len(base))*uint64(reflect.TypeFor[model.Item]().Size()) + backingBytes(reflect.ValueOf(items))
}

// backingBytes counts storage outside v itself. Item and its nested types
// are plain values with strings, slices and optional structs. Count string
// bytes per field, slice backing arrays (including unused capacity) and
// pointed-to values. Never scan the contents of text or images. An image
// held by reference has no Data buffer, regardless of its size on disk.
func backingBytes(v reflect.Value) uint64 {
	var n uint64
	switch v.Kind() {
	case reflect.String:
		n = uint64(len(v.String()))
	case reflect.Pointer:
		if !v.IsNil() {
			n = uint64(v.Elem().Type().Size()) + backingBytes(v.Elem())
		}
	case reflect.Slice:
		if v.Cap() == 0 {
			return 0
		}
		elem := v.Type().Elem()
		n = uint64(v.Cap()) * uint64(elem.Size()) //nolint:gosec // a slice capacity is nonnegative
		if elem.Kind() != reflect.Uint8 {
			for i := range v.Len() {
				n += backingBytes(v.Index(i))
			}
		}
	case reflect.Struct:
		if v.Type() != reflect.TypeFor[time.Time]() { // its location is shared
			for i := range v.NumField() { //nolint:modernize // Fields allocates per field on each poll (BenchmarkTranscriptBytes)
				n += backingBytes(v.Field(i))
			}
		}
	default: // fixed-size fields are already counted with their struct
	}
	return n
}
