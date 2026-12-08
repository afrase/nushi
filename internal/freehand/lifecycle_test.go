package freehand

import (
	"io"
	"testing"

	acp "github.com/afrase/acp-go/unstable"

	"github.com/afrase/nushi/internal/acptest"
)

// The bridges' lifecycle (acptest.BridgeLifecycle), on a fake `freehand
// acp` in the test's process. Freehand's bridge is a proxy: its Stops go
// on to Freehand as they come, so nothing counts what reached it.
func TestBridgeLifecycle(t *testing.T) {
	acptest.BridgeLifecycle(t, func(t *testing.T) acptest.Bridge {
		t.Helper()
		home := t.TempDir()
		fake := newFakeFreehand(home)
		fake.waiting = make(chan string)
		return acptest.Bridge{
			Serve: func(in io.Reader, out, errOut io.Writer) {
				Serve(in, out, Config{Home: home, ErrOut: errOut, StartChild: func(client acp.Client) (Child, error) {
					bToFReader, bToFWriter := io.Pipe()
					fToBReader, fToBWriter := io.Pipe()
					fc := acp.NewClientConn(bToFReader, fToBWriter, func(c *acp.ClientConn) acp.Agent {
						fake.client = c
						return fake
					})
					conn := acp.NewAgentConn(fToBReader, bToFWriter, func(*acp.AgentConn) acp.Client { return client })
					go func() { // as a `freehand acp` ends with its connection (ServeBridge kills it)
						<-conn.Done()
						_ = fc.Close()
						_ = fToBWriter.Close()
					}()
					return Child{Conn: conn, Ended: fake.ended}, nil
				}})
			},
			Wait: "wait", Waiting: fake.waiting,
			Packages: []string{"github.com/afrase/nushi/internal/freehand"},
		}
	})
}
