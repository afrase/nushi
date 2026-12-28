//go:build unix

package deshi

import (
	"unicode/utf8"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
)

func activity(a harness.Activity) model.Activity {
	out := model.Activity{SkillTokens: a.SkillTokens, MCPTokens: a.MCPTokens}
	for _, s := range a.Skills {
		out.Skills = append(out.Skills, model.SkillActivity(*s))
	}
	for _, t := range a.Tools {
		out.Tools = append(out.Tools, model.ToolActivity(*t))
	}
	return out
}

func capabilities(c harness.CapabilityReport) model.Inspection {
	out := &model.Capabilities{Native: c.Native, Incomplete: c.Incomplete}
	for _, s := range c.Skills {
		out.Skills = append(out.Skills, model.SkillCapability(s))
	}
	// Keep a large schema from crowding out other definitions. Still list
	// every tool when the report's schema allowance has run out.
	left := 1 << 20
	for _, s := range c.Servers {
		v := model.ServerCapability{Name: s.Name, Scope: s.Scope, Transport: s.Transport, State: s.State, Auth: s.Auth, Display: s.Display}
		for _, t := range s.Tools {
			n := min(len(t.Schema), 32<<10, left)
			for n > 0 && n < len(t.Schema) && !utf8.RuneStart(t.Schema[n]) {
				n--
			}
			v.Tools = append(v.Tools, model.CapabilityTool{Name: t.Name, Description: t.Description, Schema: string(t.Schema[:n]), Clipped: n < len(t.Schema)})
			left -= n
		}
		out.Servers = append(out.Servers, v)
	}
	return model.Inspection{At: c.At, Capabilities: out}
}
