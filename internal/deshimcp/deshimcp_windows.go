package deshimcp

import (
	"context"

	"github.com/afrase/nushi/internal/model"
)

// Servers says why there are none here, as all the others do.
func (d Deshi) Servers(string) ([]model.MCPServer, error) { return nil, d.Host.Ready() }

func (d Deshi) Check(context.Context, string) ([]model.MCPServer, error) {
	return nil, d.Host.Ready()
}

func (d Deshi) Add(context.Context, string, string, string, string) error { return d.Host.Ready() }

func (d Deshi) Replace(context.Context, string, string, string, string) error { return d.Host.Ready() }

func (d Deshi) Remove(context.Context, string, string, string) error { return d.Host.Ready() }

func (d Deshi) SetOn(context.Context, string, string, string, bool) error { return d.Host.Ready() }

func (d Deshi) Login(context.Context, string, string) error { return d.Host.Ready() }

func (d Deshi) Logout(context.Context, string, string) error { return d.Host.Ready() }
