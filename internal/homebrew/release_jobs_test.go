package homebrew

import (
	"go/ast"
	"go/parser"
	"os"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/afrase/nushi/internal/testcheck"
)

// Which jobs and steps run, by the conditions the workflow files give them.

// workflow is a workflow file's jobs, as far as these tests read them.
type workflow struct {
	Jobs map[string]struct {
		Needs  names             `yaml:"needs"`
		If     string            `yaml:"if"`
		RunsOn string            `yaml:"runs-on"`
		Env    map[string]string `yaml:"env"`
		Steps  []struct {
			Name string            `yaml:"name"`
			If   string            `yaml:"if"`
			Uses string            `yaml:"uses"`
			Run  string            `yaml:"run"`
			With map[string]string `yaml:"with"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

// names is one name or a list of them.
type names []string

func (n *names) UnmarshalYAML(v *yaml.Node) error {
	if v.Kind == yaml.ScalarNode {
		*n = names{v.Value}
		return nil
	}
	return v.Decode((*[]string)(n))
}

func readWorkflow(t *testing.T, file string) workflow {
	t.Helper()
	data, err := os.ReadFile("../../.github/workflows/" + file)
	testcheck.NoErr(t, err)
	var wf workflow
	testcheck.NoErr(t, yaml.Unmarshal(data, &wf))
	return wf
}

// evaluate gives a workflow's condition its value, with values by name
// ("needs.app.result") for its contexts and functions. What it doesn't
// know fails the test. GitHub's operators are Go's, its strings aside.
func evaluate(t *testing.T, cond string, values map[string]any) bool {
	t.Helper()
	cond = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(cond), "${{"), "}}")
	cond = strings.NewReplacer("'", `"`, "needs.*.result", "results").Replace(cond)
	tree, err := parser.ParseExpr(strings.Join(strings.Fields(cond), " "))
	testcheck.NoErr(t, err)
	var eval func(ast.Expr) any
	is := func(e ast.Expr) bool { b, _ := eval(e).(bool); return b }
	name := func(e ast.Expr) any {
		var b strings.Builder
		ast.Inspect(e, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				b.WriteString("." + id.Name)
			}
			return true
		})
		v, ok := values[b.String()[1:]]
		if !ok {
			t.Fatalf("%s: nothing gives %s", cond, b.String()[1:])
		}
		return v
	}
	eval = func(e ast.Expr) any {
		switch e := e.(type) {
		case *ast.ParenExpr:
			return eval(e.X)
		case *ast.UnaryExpr:
			return !is(e.X)
		case *ast.BinaryExpr:
			switch e.Op.String() {
			case "&&":
				return is(e.X) && is(e.Y)
			case "||":
				return is(e.X) || is(e.Y)
			case "==":
				return eval(e.X) == eval(e.Y)
			case "!=":
				return eval(e.X) != eval(e.Y)
			}
		case *ast.BasicLit:
			return strings.Trim(e.Value, `"`)
		case *ast.CallExpr:
			if len(e.Args) == 2 {
				return slices.Contains(eval(e.Args[0]).([]string), eval(e.Args[1]).(string))
			}
			return name(e.Fun)
		case *ast.Ident, *ast.SelectorExpr:
			return name(e)
		}
		t.Fatalf("%s: can't read %T", cond, e)
		return nil
	}
	return is(tree)
}

// CI keeps an app from main only, made before its lint and tests run
// anything, on the release's own kind of runner, under the names
// release-mac-package.sh looks for.
func TestCIKeepsAnAppOnlyFromMain(t *testing.T) {
	mac, app := readWorkflow(t, "ci.yml").Jobs["mac"], readWorkflow(t, "release.yml").Jobs["app"]
	if mac.RunsOn != "macos-26" || app.RunsOn != mac.RunsOn {
		t.Errorf("CI packages on %s and the release on %s; the script looks for macos-26", mac.RunsOn, app.RunsOn)
	}
	for _, tc := range []struct {
		ref           string
		input, macish any
		want          bool
	}{
		{"refs/heads/main", "", false, true},
		{"refs/heads/main", "a commit", true, true},
		{"refs/heads/main", "a commit", false, false},
		{"refs/pull/7/merge", "", false, false},
		{"refs/heads/feature", "a commit", true, false},
		{"refs/tags/v1.2.3", "a commit", true, false},
	} {
		got := evaluate(t, mac.Env["KEEP_PACKAGE"], map[string]any{
			"github.ref": tc.ref, "inputs.ref": tc.input != "", "inputs.mac_only": tc.macish,
		})
		if got != tc.want {
			t.Errorf("KEEP_PACKAGE is %v for %+v", got, tc)
		}
	}
	const only = "env.KEEP_PACKAGE == 'true'"
	kept := false
	for i, s := range mac.Steps {
		if s.With["name"] == "mac-app" {
			made := mac.Steps[i-1]
			kept = s.Name == "Keep the Mac app for a release" && s.If == only &&
				made.If == only && made.Run == "tools/release.sh 0.0.0-ci app"
			break
		}
		if strings.Contains(s.Run, "make ") || strings.Contains(s.Run, "go test") {
			t.Errorf("%q runs before the app is kept", s.Run)
		}
	}
	if !kept {
		t.Error("no step keeps the app right after it is packaged, on main only")
	}
}
