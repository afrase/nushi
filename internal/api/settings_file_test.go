package api

import (
	"testing"

	"google.golang.org/protobuf/proto"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/usersettings"
)

// A settings file with a string saved in another encoding is sent as it
// was read: the value refused, every string of the message valid UTF-8,
// so it marshals without the mending interceptor's help.
func TestSettingsFileNotUTF8(t *testing.T) {
	text := usersettings.Parse([]byte("{\"fonts.code\": \"\xc3\", \"vim.enable\": true}"))
	f := settingsFile(usersettings.State{Path: "/data/User/settings.json", Text: text, Values: text.Values, Read: true, Version: 1})
	if _, err := proto.Marshal(&nushiv1.WatchSettingsResponse{File: f}); err != nil {
		t.Fatal(err)
	}
	if _, there := f.GetValues()["fonts.code"]; there || len(f.GetProblems()) != 1 {
		t.Errorf("sent %+v", f)
	}
}
