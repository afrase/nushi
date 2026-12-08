package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A decl is one top-level declaration of a package's test files: its
// source as go/printer writes it without comments, so a change to a
// comment or to spacing isn't a change.
type decl struct {
	src  string
	test string // the test's name when it is one go test runs (TestX, FuzzX, ExampleX)
	file string
}

// decls are a package folder's test declarations, keyed by what they
// declare and in which package (x or x_test), so a moved or renamed file
// changes nothing.
type decls map[string]decl

// add parses one test file into d. A file that doesn't parse is an error:
// the caller runs the package's whole suite, and the build says why.
func (d decls) add(name string, src []byte) error {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.SkipObjectResolution)
	if err != nil {
		return fmt.Errorf("parsing %s: %w", name, err)
	}
	pkg := f.Name.Name
	seen := map[string]int{}
	put := func(key string, node ast.Node, test string) {
		// init and _ may repeat: each keeps its place among its own kind.
		seen[key]++
		if n := seen[key]; n > 1 {
			key = fmt.Sprintf("%s#%d", key, n)
		}
		d[pkg+" "+key] = decl{src: source(fset, node), test: test, file: name}
	}
	for _, node := range f.Decls {
		switch node := node.(type) {
		case *ast.FuncDecl:
			node.Doc = nil
			switch {
			case node.Recv != nil && len(node.Recv.List) > 0:
				put("method "+receiver(node.Recv.List[0].Type)+"."+node.Name.Name, node, "")
			case node.Name.Name == "TestMain":
				put("func TestMain", node, "")
			case isTest(node.Name.Name):
				put("func "+node.Name.Name, node, node.Name.Name)
			default:
				put("func "+node.Name.Name, node, "")
			}
		case *ast.GenDecl:
			if node.Tok == token.IMPORT {
				// What a file imports changes with what its code uses,
				// which is compared itself.
				continue
			}
			for _, spec := range node.Specs {
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					spec.Doc, spec.Comment = nil, nil
					put("type "+spec.Name.Name, spec, "")
				case *ast.ValueSpec:
					spec.Doc, spec.Comment = nil, nil
					// A spec is one unit: var a, b = f() changes as one.
					for _, n := range spec.Names {
						put(node.Tok.String()+" "+n.Name, spec, "")
					}
				}
			}
		}
	}
	return nil
}

// source is a node's source without comments, which go/printer writes only
// from a file's comment list.
func source(fset *token.FileSet, node ast.Node) string {
	ast.Inspect(node, func(n ast.Node) bool {
		if field, ok := n.(*ast.Field); ok {
			field.Doc, field.Comment = nil, nil
		}
		return true
	})
	var b bytes.Buffer
	if err := (&printer.Config{Mode: printer.UseSpaces | printer.TabIndent, Tabwidth: 8}).Fprint(&b, fset, node); err != nil {
		return fmt.Sprintf("unprintable: %v", err)
	}
	return b.String()
}

// receiver is a method's receiver type's name, without its pointer or
// type parameters.
func receiver(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.StarExpr:
		return receiver(e.X)
	case *ast.IndexExpr:
		return receiver(e.X)
	case *ast.IndexListExpr:
		return receiver(e.X)
	case *ast.Ident:
		return e.Name
	}
	return "?"
}

// isTest says whether go test runs a function of this name: Test, Fuzz or
// Example, alone or followed by anything but a lower-case letter (the
// testing package's rule).
func isTest(name string) bool {
	for _, prefix := range []string{"Test", "Fuzz", "Example"} {
		rest, ok := strings.CutPrefix(name, prefix)
		if !ok {
			continue
		}
		if rest == "" {
			return true
		}
		r, _ := utf8.DecodeRuneInString(rest)
		return !unicode.IsLower(r)
	}
	return false
}

// testChange is how a package's tests changed from one side to the other.
type testChange struct {
	named   []string // tests added or changed: what to run by name
	removed []string // tests gone: nothing to run
	helpers []string // anything else added, changed or removed, with its file
}

// diff compares a package's test declarations at the base and the head.
func diff(base, head decls) testChange {
	var c testChange
	keys := map[string]bool{}
	for k := range base {
		keys[k] = true
	}
	for k := range head {
		keys[k] = true
	}
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		b, inBase := base[k]
		h, inHead := head[k]
		switch {
		case inBase && inHead && b.src == h.src:
		case inHead && h.test != "":
			c.named = append(c.named, h.test)
		case !inHead && b.test != "":
			c.removed = append(c.removed, b.test)
		case inHead:
			c.helpers = append(c.helpers, strings.SplitN(k, " ", 2)[1]+" in "+h.file)
		default:
			c.helpers = append(c.helpers, strings.SplitN(k, " ", 2)[1]+" (removed) in "+b.file)
		}
	}
	slices.Sort(c.named)
	c.named = slices.Compact(c.named)
	return c
}
