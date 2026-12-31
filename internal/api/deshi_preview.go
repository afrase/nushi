package api

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"connectrpc.com/connect"
	"github.com/afrase/deshi/prompt"

	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/usersettings"
)

// Use the same invented snapshots for suggestions and previews. Never look
// up the user's project, shell, time or model connections for a draft.
var gitExample = prompt.Data{
	ModelID: "lark-1", ModelName: "Lark", ContextWindow: 64_000, PruneContext: true,
	Folder: "/work/atlas/web", FolderName: "web", ProjectRoot: "/work/atlas", ProjectName: "atlas", InGit: true,
	System: "macOS (arm64)", OS: "darwin", Arch: "arm64", Program: "Nushi",
	Date: "2026-12-29", Time: "09:42:00", Weekday: "Tuesday", TimeZone: "PST",
}

var plainExample = prompt.Data{
	ModelID: "finch-2", ModelName: "Finch", ContextWindow: 200_000,
	Folder: "/work/notes", FolderName: "notes", ProjectRoot: "/work/notes", ProjectName: "notes",
	System: "Linux (amd64)", OS: "linux", Arch: "amd64", Program: "Nushi",
	Date: "2026-12-29", Time: "17:42:00", Weekday: "Tuesday", TimeZone: "UTC",
}

func templateFields() []*nushiv1.DeshiTemplateField {
	g, p := gitExample, plainExample
	return []*nushiv1.DeshiTemplateField{
		{Name: "Folder", Description: "Full path where the chat runs commands.", Git: g.Folder, Plain: p.Folder},
		{Name: "FolderName", Description: "Last part of the chat folder path.", Git: g.FolderName, Plain: p.FolderName},
		{Name: "ProjectRoot", Description: "Path to the Git root, or the chat folder outside Git.", Git: g.ProjectRoot, Plain: p.ProjectRoot},
		{Name: "ProjectName", Description: "Name of the project root folder.", Git: g.ProjectName, Plain: p.ProjectName},
		{Name: "InGit", Description: "True when the chat is in a Git repository.", Git: strconv.FormatBool(g.InGit), Plain: strconv.FormatBool(p.InGit)},
		{Name: "System", Description: "Operating system and processor architecture.", Git: g.System, Plain: p.System},
		{Name: "OS", Description: "Operating system identifier, such as darwin or linux.", Git: g.OS, Plain: p.OS},
		{Name: "Arch", Description: "Processor architecture, such as arm64 or amd64.", Git: g.Arch, Plain: p.Arch},
		{Name: "Date", Description: "Local date when the chat starts, in YYYY-MM-DD format.", Git: g.Date, Plain: p.Date},
		{Name: "Time", Description: "Local time when the chat starts, in 24-hour format.", Git: g.Time, Plain: p.Time},
		{Name: "Weekday", Description: "Day of the week when the chat starts.", Git: g.Weekday, Plain: p.Weekday},
		{Name: "TimeZone", Description: "Local time zone abbreviation when the chat starts.", Git: g.TimeZone, Plain: p.TimeZone},
		{Name: "ModelID", Description: "Initial model ID without the connection name.", Git: g.ModelID, Plain: p.ModelID},
		{Name: "ModelName", Description: "Initial model display name, or its ID if unnamed.", Git: g.ModelName, Plain: p.ModelName},
		{Name: "ContextWindow", Description: "Initial token limit including overrides, or 0 if unknown.", Git: strconv.FormatInt(g.ContextWindow, 10), Plain: strconv.FormatInt(p.ContextWindow, 10)},
		{Name: "PruneContext", Description: "True if trimming old tool results was on at chat start.", Git: strconv.FormatBool(g.PruneContext), Plain: strconv.FormatBool(p.PruneContext)},
		{Name: "Program", Description: "The application that started the chat.", Git: g.Program, Plain: p.Program},
	}
}

// sampleValues changes only this request's copy. Keep the types that Go
// template conditions see in a real chat. Return a display message
// without quoting invalid input.
func sampleValues(data *prompt.Data, overrides map[string]string) string {
	if len(overrides) == 0 {
		return ""
	}
	text := map[string]*string{
		"Folder": &data.Folder, "FolderName": &data.FolderName,
		"ProjectRoot": &data.ProjectRoot, "ProjectName": &data.ProjectName,
		"System": &data.System, "OS": &data.OS, "Arch": &data.Arch,
		"Date": &data.Date, "Time": &data.Time, "Weekday": &data.Weekday,
		"TimeZone": &data.TimeZone, "Program": &data.Program,
		"ModelID": &data.ModelID, "ModelName": &data.ModelName,
	}
	for name, value := range overrides {
		switch name {
		case "InGit", "PruneContext":
			if value != "true" && value != "false" {
				return name + " must be true or false."
			}
			if name == "InGit" {
				data.InGit = value == "true"
			} else {
				data.PruneContext = value == "true"
			}
		case "ContextWindow":
			n, err := strconv.ParseInt(value, 10, 64)
			if err != nil || n < 0 {
				return "ContextWindow must be a whole number of tokens, 0 or more."
			}
			data.ContextWindow = n
		default:
			field := text[name]
			if field == nil {
				return "Unknown template field."
			}
			if utf8.RuneCountInString(value) > 1024 {
				return "Use at most 1024 characters for " + name + "."
			}
			*field = value
		}
	}
	return ""
}

// PreviewDeshiPrompt checks a draft as the user types. Only an explicit
// preview runs it, with the same renderer and limits as a new chat.
func (s *server) PreviewDeshiPrompt(_ context.Context, req *connect.Request[nushiv1.PreviewDeshiPromptRequest]) (*connect.Response[nushiv1.PreviewDeshiPromptResponse], error) {
	if s.Connections == nil {
		return nil, errNoConnections
	}
	in := req.Msg
	id, render := usersettings.DeshisInstructions, prompt.Render
	if in.System {
		id, render = usersettings.DeshisPrompt, prompt.System
	}
	setting, _ := usersettings.Lookup(id)
	out := &nushiv1.PreviewDeshiPromptResponse{}
	if utf8.RuneCountInString(in.Text) > setting.MaxLength {
		out.Problem = fmt.Sprintf("Use at most %d characters.", setting.MaxLength)
		return connect.NewResponse(out), nil
	}
	var err error
	if !in.Render {
		err = prompt.Check(in.Text)
	} else {
		data := gitExample
		if in.Plain {
			data = plainExample
		}
		if out.Problem = sampleValues(&data, in.Overrides); out.Problem != "" {
			return connect.NewResponse(out), nil
		}
		out.Result, err = render(strings.TrimSpace(in.Text), data)
		if !in.System {
			// Host.instructions drops surrounding blanks after expansion.
			out.Result = strings.TrimSpace(out.Result)
		}
	}
	if err != nil {
		out.Problem = err.Error() // prompt errors omit the draft and values
	} else if !utf8.ValidString(out.Result) {
		out.Problem = "The result is not valid UTF-8 text."
		out.Result = ""
	}
	return connect.NewResponse(out), nil
}

// PreviewDeshiGlobals is separate from template rendering. The dialog asks
// once when the user opts in, not on edits or when it changes samples.
func (s *server) PreviewDeshiGlobals(context.Context, *connect.Request[nushiv1.PreviewDeshiGlobalsRequest]) (*connect.Response[nushiv1.PreviewDeshiGlobalsResponse], error) {
	if s.Connections == nil {
		return nil, errNoConnections
	}
	servers, skills, problem := s.Connections.PreviewGlobals()
	return connect.NewResponse(&nushiv1.PreviewDeshiGlobalsResponse{Servers: servers, Skills: skills, Problem: problem}), nil
}
