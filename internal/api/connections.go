package api

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
)

// Connections are the model servers of the agent Deshi (internal/deshi's
// Host), kept in its own file, their keys in the system's key store. Its
// errors go to the app and the log: none quotes a key.
type Connections interface {
	Connections() ([]model.Connection, error)
	SaveConnection(c model.Connection, key []byte, add bool) (model.Connection, error)
	DeleteConnection(name string) error
	TestConnection(ctx context.Context, name string) (model.ConnectionTest, error)
	SignInChatGPT(ctx context.Context, name string) (c model.Connection, problem string, err error)
	SignOutChatGPT(ctx context.Context, name string) error
	// Prompts are the agent's own system prompt, with places to fill in, and
	// what Nushi adds to it in every new chat.
	Prompts() (deshis, nushis string)
	// PreviewGlobals gives only the names and short skill list for the example.
	PreviewGlobals() (servers []string, skills, problem string)
}

var errNoConnections = connect.NewError(connect.CodeUnimplemented, errors.New("this Nushi has no connections"))

func (s *server) ListConnections(ctx context.Context, req *connect.Request[nushiv1.ListConnectionsRequest]) (*connect.Response[nushiv1.ListConnectionsResponse], error) {
	if s.Connections == nil {
		return nil, errNoConnections
	}
	if req.Msg.RefreshEnvironment { // DESHI_HOME, and the variables that have keys
		s.Agents.Environment(ctx, time.Minute)
	}
	all, err := s.Connections.Connections()
	deshis, nushis := s.Connections.Prompts()
	out := &nushiv1.ListConnectionsResponse{DeshisPrompt: deshis, Prompt: nushis, TemplateFields: templateFields()}
	for _, c := range all {
		out.Connections = append(out.Connections, connectionProto(c))
	}
	if err != nil {
		out.Problem = err.Error()
	}
	return connect.NewResponse(out), nil
}

func (s *server) SaveConnection(_ context.Context, req *connect.Request[nushiv1.SaveConnectionRequest]) (*connect.Response[nushiv1.SaveConnectionResponse], error) {
	if s.Connections == nil {
		return nil, errNoConnections
	}
	in := req.Msg.GetConnection()
	c := model.Connection{Name: in.GetName(), API: in.GetApi(), BaseURL: in.GetBaseUrl(), KeyEnv: in.GetKeyEnv()}
	for _, m := range in.GetTyped() {
		c.Typed = append(c.Typed, model.TypedModel{ID: m.Id, Window: m.Window, Output: m.Output, API: m.Api})
	}
	if !req.Msg.ChoosesApis {
		s.fromOlderApp(&c)
	}
	saved, err := s.Connections.SaveConnection(c, req.Msg.Key, req.Msg.Add)
	if err != nil {
		return nil, refused(err)
	}
	return connect.NewResponse(&nushiv1.SaveConnectionResponse{Connection: connectionProto(saved)}), nil
}

// fromOlderApp puts in what an app before API 190 can't say. It knows one API,
// which it always sends, so what was chosen stays, and it leaves Anthropic's
// address out.
func (s *server) fromOlderApp(c *model.Connection) {
	c.API, c.BaseURL = "", cmp.Or(strings.TrimSpace(c.BaseURL), "https://api.anthropic.com")
	all, _ := s.Connections.Connections() // the save says what is wrong with it
	i := slices.IndexFunc(all, func(o model.Connection) bool { return o.Name == c.Name })
	if i < 0 {
		return
	}
	c.API = all[i].API
	for n := range c.Typed {
		if at := slices.IndexFunc(all[i].Typed, func(o model.TypedModel) bool { return o.ID == c.Typed[n].ID }); at >= 0 {
			c.Typed[n].API = all[i].Typed[at].API
		}
	}
}

func (s *server) DeleteConnection(_ context.Context, req *connect.Request[nushiv1.DeleteConnectionRequest]) (*connect.Response[nushiv1.DeleteConnectionResponse], error) {
	if s.Connections == nil {
		return nil, errNoConnections
	}
	return done[nushiv1.DeleteConnectionResponse](s.Connections.DeleteConnection(req.Msg.Name), refused)
}

func (s *server) TestConnection(ctx context.Context, req *connect.Request[nushiv1.TestConnectionRequest]) (*connect.Response[nushiv1.TestConnectionResponse], error) {
	if s.Connections == nil {
		return nil, errNoConnections
	}
	var age time.Duration // the variable may have been set a moment ago
	if req.Msg.RecentEnvironment {
		age = time.Minute
	}
	all, _ := s.Connections.Connections() // the test says what is wrong with it
	for _, c := range all {
		if c.Name == req.Msg.Name && (c.KeyEnv != "" || c.Headers) {
			s.Agents.Environment(ctx, age)
		}
	}
	t, err := s.Connections.TestConnection(ctx, req.Msg.Name)
	if err != nil {
		return nil, waitErr(ctx, err)
	}
	return connect.NewResponse(&nushiv1.TestConnectionResponse{Models: int32(t.Models), Problem: t.Problem, NoList: t.NoList,
		Failure: string(t.Failure)}), nil
}

func (s *server) SignInChatGPT(ctx context.Context, req *connect.Request[nushiv1.SignInChatGPTRequest]) (*connect.Response[nushiv1.SignInChatGPTResponse], error) {
	if s.Connections == nil {
		return nil, errNoConnections
	}
	c, problem, err := s.Connections.SignInChatGPT(ctx, req.Msg.Name)
	if err != nil {
		return nil, waitErr(ctx, err)
	}
	return connect.NewResponse(&nushiv1.SignInChatGPTResponse{Connection: connectionProto(c), Problem: problem}), nil
}

func (s *server) SignOutChatGPT(ctx context.Context, req *connect.Request[nushiv1.SignOutChatGPTRequest]) (*connect.Response[nushiv1.SignOutChatGPTResponse], error) {
	if s.Connections == nil {
		return nil, errNoConnections
	}
	return done[nushiv1.SignOutChatGPTResponse](s.Connections.SignOutChatGPT(ctx, req.Msg.Name), refused)
}

func connectionProto(c model.Connection) *nushiv1.Connection {
	out := &nushiv1.Connection{Name: c.Name, Api: c.API, BaseUrl: c.BaseURL, KeyEnv: c.KeyEnv, HasKey: c.HasKey, Headers: c.Headers,
		ModelsUrl: c.ModelsURL, Models: int32(c.Models)}
	if on := c.ChatGPT; on != nil {
		out.ChatGpt = &nushiv1.ChatGPT{SignedIn: on.SignedIn, Email: on.Email, NoPlan: on.NoPlan, UsagePage: on.UsagePage}
	}
	for _, m := range c.Typed {
		out.Typed = append(out.Typed, &nushiv1.TypedModel{Id: m.ID, Window: m.Window, Output: m.Output, Api: m.API})
	}
	for _, m := range c.Listed {
		out.Listed = append(out.Listed, &nushiv1.ListedModel{Id: m.ID, Name: m.Name})
	}
	return out
}
