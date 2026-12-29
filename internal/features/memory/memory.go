// Package memory says how much memory Nushi takes: the daemon, each chat's
// agent, and the app, as footprint (internal/footprint) reads it. Agents
// in the daemon report their transcript sizes separately.
package memory

import (
	"os"

	"github.com/afrase/nushi/internal/footprint"
	"github.com/afrase/nushi/internal/model"
)

// Chats identifies external processes and measures in-process transcripts.
type Chats interface {
	AgentMemory() (roots map[string][]model.Process, transcripts map[string]uint64)
}

// Report is what each part takes, in bytes.
type Report struct {
	Daemon      uint64            // nushid itself
	App         uint64            // the app that asked, with what it started
	Other       uint64            // the daemon's other processes: terminals, agents no chat holds
	Chats       map[string]uint64 // agent or command processes with their children, by chat id
	Transcripts map[string]uint64 // in-process transcripts, already in Daemon
}

type Service struct{ chats Chats }

func New(chats Chats) *Service { return &Service{chats} }

// Report reads how much each part takes now; app is the asking app's
// process, or 0. It reads every process once (a few milliseconds).
func (s *Service) Report(app int) (Report, error) {
	procs, err := footprint.Snapshot()
	if err != nil {
		return Report{}, err
	}
	chats := map[int]string{}
	roots, transcripts := s.chats.AgentMemory()
	for id, ps := range roots {
		_, builtIn := transcripts[id]
		for _, p := range ps {
			if !builtIn || procs.OwnChild(p.Pid, p.Started) {
				chats[p.Pid] = id
			}
		}
	}
	self := os.Getpid()
	r := Report{Daemon: footprint.Of(self), Chats: map[string]uint64{}, Transcripts: transcripts}
	if app > 0 {
		r.App = procs.Tree(app)
	}
	for _, child := range procs.Children(self) {
		if id, ok := chats[child]; ok {
			r.Chats[id] += procs.Tree(child)
		} else {
			r.Other += procs.Tree(child)
		}
	}
	return r, nil
}
