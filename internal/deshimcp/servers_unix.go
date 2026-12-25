//go:build unix

package deshimcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	harness "github.com/afrase/deshi"

	"github.com/afrase/nushi/internal/model"
)

// Servers returns yours and those of folder's project, by name within each.
// One of yours is Shadowed by a project's of its name that is used. Those of a
// file that can be read are there beside the error of another.
func (d Deshi) Servers(folder string) ([]model.MCPServer, error) {
	lib, err := d.Host.Library()
	if err != nil {
		return nil, err
	}
	used, broken := lib.MCPServers(folder)
	yours, _ := lib.MCPServers("") // broken has these errors too
	projects, _ := lib.ProjectMCPServers(folder)
	how := func(project bool, name string) (harness.MCPHow, bool) {
		i := slices.IndexFunc(used, func(s harness.MCPState) bool { return s.Project == project && s.Server.Name == name })
		if i < 0 {
			return "", false
		}
		return used[i].How, true
	}
	var out []model.MCPServer
	for _, s := range yours {
		_, counts := how(false, s.Server.Name)
		sv := entry(s.Server, "user")
		sv.Shadowed = !counts
		out = append(out, sv)
	}
	for _, s := range projects {
		is, _ := how(true, s.Name)
		sv := entry(s, "project")
		sv.Untrusted = is == harness.MCPNotAllowed
		out = append(out, sv)
	}
	return out, broken
}

// entry is a server as its file has it.
func entry(s harness.MCPServer, scope string) model.MCPServer {
	return model.MCPServer{Name: s.Name, Scope: scope, Source: s.Source, Config: shown(s.Entry(), s.Kind == harness.MCPRemote), Off: s.Off}
}

// checkFor is how long a check may take in all. The library gives each server a
// minute to start and one to list its tools, eight at a time.
var checkFor = 3 * time.Minute

// Check starts and reaches the servers that a chat in folder has, and ends them
// again. ctx's end stops it.
func (d Deshi) Check(ctx context.Context, folder string) ([]model.MCPServer, error) {
	lib, err := d.Host.Library()
	if err != nil {
		return nil, err
	}
	within, cancel := context.WithTimeoutCause(ctx, checkFor, errSlow)
	defer cancel()
	states, err := lib.CheckMCPServers(within, folder)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil && len(states) == 0 {
		if within.Err() != nil {
			return nil, errSlow
		}
		return nil, err
	}
	var out []model.MCPServer // Servers says what else err may say, of a file
	for _, s := range states {
		scope := "user"
		if s.Project {
			scope = "project"
		}
		sv := entry(s.Server, scope)
		switch s.How {
		case harness.MCPNotAllowed: // it wasn't asked
			continue
		case harness.MCPOK:
			sv.State = "connected"
		case harness.MCPOff:
			sv.State = "disabled"
		case harness.MCPNeedsSignIn:
			sv.State, sv.Detail = "needs_auth", signInDetail(s.Err)
		case harness.MCPFailed:
			sv.State, sv.Detail = "failed", without(s.Server.Name, s.Err)
			if errors.Is(s.Err, errSlow) {
				sv.Detail = "Didn't answer in time"
			}
		case harness.MCPNotChecked:
			sv.State = "unknown"
		}
		out = append(out, sv)
	}
	return append(out, unusable(lib, folder, states)...), nil
}

// unusable are the servers of folder's project that can't be used and whose names
// yours have. Yours is used, so the library checks that one alone, and the page has
// to say why the project's isn't.
func unusable(lib *harness.Harness, folder string, states []harness.MCPState) []model.MCPServer {
	projects, _ := lib.ProjectMCPServers(folder)
	var out []model.MCPServer
	for _, s := range projects {
		if s.Err == nil || slices.ContainsFunc(states, func(st harness.MCPState) bool { return st.Project && st.Server.Name == s.Name }) {
			continue
		}
		sv := entry(s, "project")
		sv.State, sv.Detail = "failed", "Can't be used: "+s.Err.Error()
		if s.Off {
			sv.State, sv.Detail = "disabled", ""
		}
		out = append(out, sv)
	}
	return out
}

var errSlow = errors.New("The check took too long")

// signInDetail says what the user has to know before they sign in: that a key was
// refused, what the server wants on top, or its own words. "" for a plain one.
func signInDetail(err error) string {
	e, ok := errors.AsType[*harness.SignInError](err)
	switch {
	case !ok:
		return ""
	case len(e.Scopes) > 0:
		return "Needs a new sign-in that allows " + strings.Join(e.Scopes, " ")
	}
	var says []string
	if e.Keyed {
		says = append(says, "The server didn't take the key in this entry. Check the key first, or sign in.")
	}
	if e.Said != "" && !strings.EqualFold(e.Said, http.StatusText(http.StatusUnauthorized)) { // which says nothing
		says = append(says, "The server says: "+e.Said)
	}
	return strings.Join(says, " ")
}

// without is the library's words on a server without its name, which stands
// beside them on the page.
func without(name string, err error) string {
	if err == nil {
		return ""
	}
	return sentence(strings.TrimPrefix(err.Error(), name+" "))
}

// said is the library's words on a server as a sentence. A name that they begin
// with stays as it is.
func said(name string, err error) string {
	if strings.HasPrefix(err.Error(), name+" ") {
		return err.Error()
	}
	return sentence(err.Error())
}

// sentence begins text with a capital.
func sentence(text string) string {
	r, n := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(r)) + text[n:]
}

// Add adds a server that isn't there yet. The library checks its name and entry.
func (d Deshi) Add(_ context.Context, folder, scope, name, config string) error {
	raw, err := d.stored(folder, scope, name)
	switch {
	case err == nil && raw != nil:
		return fmt.Errorf("there is a server %q already: edit that one", name)
	case err != nil:
		return err
	}
	return d.save(folder, scope, name, json.RawMessage(config))
}

// Replace puts config in the place of a server's entry, in one write.
func (d Deshi) Replace(_ context.Context, folder, scope, name, config string) error {
	raw, err := d.stored(folder, scope, name)
	switch {
	case err != nil:
		return err
	case raw == nil:
		return errNoServer
	}
	return d.save(folder, scope, name, inOrderOf(raw, json.RawMessage(config)))
}

// stored is a server's entry in its file, nil when it has none.
func (d Deshi) stored(folder, scope, name string) (json.RawMessage, error) {
	lib, err := d.Host.Library()
	if err != nil {
		return nil, err
	}
	var all []harness.MCPServer
	if scope == "project" {
		all, err = lib.ProjectMCPServers(folder)
	} else {
		var states []harness.MCPState
		states, err = lib.MCPServers("")
		for _, s := range states {
			all = append(all, s.Server)
		}
	}
	if i := slices.IndexFunc(all, func(s harness.MCPServer) bool { return s.Name == name }); i >= 0 {
		return all[i].Entry(), nil
	}
	return nil, err
}

func (d Deshi) save(folder, scope, name string, entry json.RawMessage) error {
	return d.change(folder, scope, name, func(lib *harness.Harness) error {
		if scope == "project" {
			return lib.SaveProjectMCPEntry(folder, name, entry)
		}
		return lib.SaveMCPEntry(name, entry)
	})
}

// Remove takes a server out of its file, and forgets a sign-in to it. That of one of
// yours stays if the project of folder has the server too.
func (d Deshi) Remove(_ context.Context, folder, scope, name string) error {
	return d.change(folder, scope, name, func(lib *harness.Harness) error {
		if scope == "project" {
			return lib.DeleteProjectMCPServer(folder, name)
		}
		return lib.DeleteMCPServer(name, folder)
	})
}

// change makes a change of the user's. One of a project's servers keeps the
// trust that the project had.
func (d Deshi) change(folder, scope, name string, do func(*harness.Harness) error) error {
	if scope == "project" {
		return d.Host.ChangeProject(folder, name, do)
	}
	lib, err := d.Host.Library()
	if err != nil {
		return err
	}
	return do(lib)
}

// SetOn turns one of yours on or off in every chat, or a project's for you alone.
func (d Deshi) SetOn(_ context.Context, folder, scope, name string, on bool) error {
	lib, err := d.Host.Library()
	if err != nil {
		return err
	}
	if scope == "project" {
		return lib.TurnProjectMCPServer(folder, name, on)
	}
	return lib.TurnMCPServer(name, on)
}

// signInFor and signOutFor are how long each may take. The library gives the
// browser five minutes.
const (
	signInFor  = 6 * time.Minute
	signOutFor = time.Minute
)

// Login has the user sign in to a server in the browser, and waits for that.
// ctx's end stops it.
func (d Deshi) Login(ctx context.Context, folder, name string) error {
	lib, err := d.Host.Library()
	if err != nil {
		return err
	}
	within, cancel := context.WithTimeout(ctx, signInFor)
	defer cancel()
	err = lib.SignIn(within, folder, name, func(page string) error { return d.Open(within, page) })
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, harness.ErrNotKept):
		return &accountError{"You are signed in to " + name + " until Nushi restarts. The key store couldn't keep the sign-in, so after that you have to sign in again.",
			"signed in to a server of deshi's, but the key store didn't keep it"}
	}
	return &accountError{said(name, err), "a sign-in to a server of deshi's failed"}
}

// Logout forgets the sign-in to a server, and tells its authorization server.
func (d Deshi) Logout(ctx context.Context, folder, name string) error {
	lib, err := d.Host.Library()
	if err != nil {
		return err
	}
	within, cancel := context.WithTimeout(ctx, signOutFor)
	defer cancel()
	if err := lib.SignOut(within, folder, name); err != nil {
		return &accountError{said(name, err), "a sign-out from a server of deshi's failed"}
	}
	return nil
}
