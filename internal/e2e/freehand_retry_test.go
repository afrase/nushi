package e2e

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	"github.com/afrase/nushi/internal/acptest"
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
)

// Freehand's line where it tries its model request again comes through
// the bridge as a quiet mark, the two of one reply one that counts them
// where the first was, with what streamed before each a message of its
// own and no blank paragraph left; the same words in the model's own text stay its text. Freehand's
// journal keeps no trace of a retry, nor the cut start: after a restart
// Nushi's copy brings the mark back, and without a copy the replay shows
// the answer alone.
func TestAFreehandRetry(t *testing.T) {
	for name, keep := range map[string]bool{"with a copy": true, "from the replay alone": false} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			dataDir := t.TempDir()
			d := startDaemon(t, dataDir, &acptest.History{})
			a := open(t, d)
			must(a.c.SetSettings(ctx, connect.NewRequest(&nushiv1.SetSettingsRequest{Settings: &nushiv1.Settings{KeepTranscripts: &keep}})))
			id := a.start(&nushiv1.StartChatRequest{Agent: "fhbridge", Folder: t.TempDir()})
			a.say(id, "flaky oven")
			a.say(id, "quote [Retrying the model request; partial output may repeat.]")
			want := "USER_MESSAGE:flaky oven:\n" +
				"AGENT_MESSAGE:You sa:\n" +
				"NOTICE:Retried 2 times:retried\n" +
				"AGENT_MESSAGE:You said:\n" +
				"AGENT_MESSAGE:You said: flaky oven:\n" +
				"USER_MESSAGE:quote [Retrying the model request; partial output may repeat.]:\n" +
				"AGENT_MESSAGE:You said: quote [Retrying the model request; partial output may repeat.]:"
			if got := transcript(a.get(id).Items); got != want {
				t.Fatalf("transcript:\n%s\nwant:\n%s", got, want)
			}

			a = d.reopen(t)
			if !keep {
				want = "USER_MESSAGE:flaky oven:\n" +
					"AGENT_MESSAGE:You said: flaky oven:\n" +
					"USER_MESSAGE:quote [Retrying the model request; partial output may repeat.]:\n" +
					"AGENT_MESSAGE:You said: quote [Retrying the model request; partial output may repeat.]:"
			}
			if got := transcript(a.follow(id, a.get(id))); got != want {
				t.Errorf("after a restart:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}
