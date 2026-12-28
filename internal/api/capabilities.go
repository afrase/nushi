package api

import (
	nushiv1 "github.com/afrase/nushi/internal/gen/nushi/v1"
	"github.com/afrase/nushi/internal/model"
)

func activityProto(a model.Activity) *nushiv1.ActivityReport {
	out := &nushiv1.ActivityReport{SkillTokens: a.SkillTokens, McpTokens: a.MCPTokens}
	for _, s := range a.Skills {
		out.Skills = append(out.Skills, &nushiv1.SkillActivity{Name: s.Name, File: s.File, Loads: s.Loads, Reads: s.Reads, Tokens: s.Tokens})
	}
	for _, t := range a.Tools {
		out.Tools = append(out.Tools, &nushiv1.ToolActivity{Kind: t.Kind, Server: t.Server, Tool: t.Tool, Calls: t.Calls, Failed: t.Failed,
			Repeated: t.Repeated, Truncated: t.Truncated, ResultTokens: t.ResultTokens, Bytes: t.Bytes, WaitMs: t.WaitMS, Starts: t.Starts, StartupMs: t.StartupMS})
	}
	return out
}

func capabilitiesProto(c *model.Capabilities) *nushiv1.SessionCapabilities {
	out := &nushiv1.SessionCapabilities{NativeTools: c.Native, Incomplete: c.Incomplete}
	for _, s := range c.Skills {
		out.Skills = append(out.Skills, &nushiv1.SkillCapability{Name: s.Name, File: s.File, Description: s.Description, Scope: s.Scope, State: s.State, HiddenBy: s.HiddenBy, Display: s.Display})
	}
	for _, s := range c.Servers {
		v := &nushiv1.ServerCapability{Name: s.Name, Scope: s.Scope, Transport: s.Transport, State: s.State, Auth: s.Auth, Display: s.Display}
		for _, t := range s.Tools {
			v.Tools = append(v.Tools, &nushiv1.CapabilityTool{Name: t.Name, Description: t.Description, InputSchema: t.Schema, Clipped: t.Clipped})
		}
		out.Servers = append(out.Servers, v)
	}
	return out
}
