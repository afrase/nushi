package freehand

import (
	"io"
	"testing"
	"time"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/acptest"
)

// deaf is a child's input whose end the child doesn't see until the test
// ends (gone): a `freehand acp` that doesn't take its input's end as its
// stop, as one busy in a tool might not.
type deaf struct {
	io.Reader
	gone <-chan struct{}
}

func (d deaf) Read(p []byte) (int, error) {
	n, err := d.Reader.Read(p)
	if err == io.EOF {
		<-d.gone
	}
	return n, err
}

// The bridge gives a `freehand acp` that doesn't end on its stop the
// bridges' grace (agentproc.StopGrace), not the daemon's whole 5 s
// (chats' Timing.StopGrace), so Serve returns before the daemon kills the
// bridge's process group. It used to wait 5 s, the daemon's wait, and
// a slow stop got SIGKILL with the bridge's last line maybe cut.
func TestServeEndsADeafFreehandInsideTheDaemonsWait(t *testing.T) {
	fake := newFakeFreehand(t.TempDir())
	gone := make(chan struct{})
	t.Cleanup(func() { close(gone) })
	conn := acptest.Connect(t, func(in io.Reader, out io.Writer) {
		Serve(in, out, Config{Home: t.TempDir(), StartChild: func(client acp.Client) (Child, error) {
			bToFReader, bToFWriter := io.Pipe()
			fToBReader, fToBWriter := io.Pipe()
			fc := acp.NewClientConn(deaf{bToFReader, gone}, fToBWriter, func(c *acp.ClientConn) acp.Agent {
				fake.client = c
				return fake
			})
			t.Cleanup(func() { _ = fc.Close(); _ = fToBWriter.Close() })
			return Child{Conn: acp.NewAgentConn(fToBReader, bToFWriter, func(*acp.AgentConn) acp.Client { return client })}, nil
		}})
	})
	if _, err := conn.Initialize(t.Context(), &acp.InitializeRequest{ProtocolVersion: 1}); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	conn.Leave() // as the daemon stopping the bridge closes its input
	select {
	case <-conn.Served():
	case <-time.After(10 * time.Second):
		t.Fatal("Serve never returned")
	}
	// The daemon's 5 s, less a second for the bridge to end once it has.
	if took := time.Since(began); took >= 4*time.Second {
		t.Errorf("Serve took %s to end a deaf Freehand; the daemon kills the bridge at 5 s", took)
	}
}
