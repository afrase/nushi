package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"strings"
)

// goSame says the Go code of names (the whole file when none) is the
// same in before and after: their syntax trees are equal, positions and
// comments aside, and so are the directives (//go:build, //go:embed,
// //export) and a cgo preamble, which are comments that are code. ok is
// false when either version doesn't parse.
func goSame(before, after []byte, names []string) (same, ok bool) {
	a, errA := parseGo(before)
	b, errB := parseGo(after)
	if errA != nil || errB != nil {
		return false, false
	}
	if len(names) == 0 {
		return equal(reflect.ValueOf(a.file), reflect.ValueOf(b.file)) && a.directives(a.file) == b.directives(b.file), true
	}
	for _, name := range names {
		na, nb := a.decls(name), b.decls(name)
		if len(na) != len(nb) {
			return false, true
		}
		for i := range na {
			if !equal(reflect.ValueOf(na[i]), reflect.ValueOf(nb[i])) || a.directives(na[i]) != b.directives(nb[i]) {
				return false, true
			}
		}
	}
	return true, true
}

// goHas says a Go file declares name.
func goHas(src []byte, name string) bool {
	f, err := parseGo(src)
	return err == nil && len(f.decls(name)) > 0
}

// goFile is a parsed Go file with its source.
type goFile struct {
	fset *token.FileSet
	file *ast.File
	src  []byte
}

func parseGo(src []byte) (goFile, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "x.go", src, parser.ParseComments|parser.SkipObjectResolution)
	return goFile{fset: fset, file: f, src: src}, err
}

// decls are the nodes declaring name: a function, a method as
// Type.method, or the spec of a type, a variable or a constant (with its
// declaration's keyword when it is alone in it).
func (g goFile) decls(name string) []ast.Node {
	recv, fn, isMethod := strings.Cut(name, ".")
	var out []ast.Node
	for _, d := range g.file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if isMethod && d.Recv != nil && d.Name.Name == fn && receiver(d) == recv ||
				!isMethod && d.Recv == nil && d.Name.Name == name {
				out = append(out, d)
			}
		case *ast.GenDecl:
			if isMethod {
				continue
			}
			for _, s := range d.Specs {
				if specNames(s, name) {
					if len(d.Specs) == 1 {
						out = append(out, d)
					} else {
						out = append(out, s)
					}
				}
			}
		}
	}
	return out
}

func specNames(s ast.Spec, name string) bool {
	switch s := s.(type) {
	case *ast.TypeSpec:
		return s.Name.Name == name
	case *ast.ValueSpec:
		for _, n := range s.Names {
			if n.Name == name {
				return true
			}
		}
	}
	return false
}

// receiver is a method's receiver's type name, without * or type
// parameters.
func receiver(d *ast.FuncDecl) string {
	t := d.Recv.List[0].Type
	for {
		switch e := t.(type) {
		case *ast.StarExpr:
			t = e.X
		case *ast.IndexExpr:
			t = e.X
		case *ast.IndexListExpr:
			t = e.X
		case *ast.ParenExpr:
			t = e.X
		case *ast.Ident:
			return e.Name
		default:
			return ""
		}
	}
}

// directives are the comments inside n (its doc comment too) that are
// code: //go: and //export lines, and the doc of an import of "C".
func (g goFile) directives(n ast.Node) string {
	start, end := n.Pos(), n.End()
	if doc := docOf(n); doc != nil {
		start = doc.Pos()
	}
	if f, ok := n.(*ast.File); ok { // //go:build is above the package clause
		start, end = f.FileStart, f.FileEnd
	}
	var b strings.Builder
	for _, cg := range g.file.Comments {
		if cg.Pos() < start || cg.End() > end {
			continue
		}
		for _, c := range cg.List {
			if strings.HasPrefix(c.Text, "//go:") || strings.HasPrefix(c.Text, "//export ") {
				b.WriteString(c.Text + "\n")
			}
		}
	}
	for _, d := range g.file.Decls {
		if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.IMPORT && gd.Doc != nil && d.Pos() >= start && d.End() <= end && importsC(gd) {
			b.WriteString(gd.Doc.Text())
		}
	}
	return b.String()
}

func importsC(d *ast.GenDecl) bool {
	for _, s := range d.Specs {
		if is, ok := s.(*ast.ImportSpec); ok && is.Path.Value == `"C"` {
			return true
		}
	}
	return false
}

func docOf(n ast.Node) *ast.CommentGroup {
	switch n := n.(type) {
	case *ast.FuncDecl:
		return n.Doc
	case *ast.GenDecl:
		return n.Doc
	case *ast.TypeSpec:
		return n.Doc
	case *ast.ValueSpec:
		return n.Doc
	}
	return nil
}

var (
	posType      = reflect.TypeFor[token.Pos]()
	commentType  = reflect.TypeFor[*ast.CommentGroup]()
	commentsType = reflect.TypeFor[[]*ast.CommentGroup]()
	identsType   = reflect.TypeFor[[]*ast.Ident]()
)

// equal compares two syntax trees, leaving out positions, comments and
// the parser's resolution of names: what gofmt or a comment changes.
func equal(a, b reflect.Value) bool {
	if a.Kind() != b.Kind() {
		return false
	}
	switch a.Kind() {
	case reflect.Pointer, reflect.Interface:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		if a.Elem().Type() != b.Elem().Type() {
			return false
		}
		return equal(a.Elem(), b.Elem())
	case reflect.Slice:
		if a.Len() != b.Len() {
			return false
		}
		for i := range a.Len() {
			if !equal(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Struct:
		for i := range a.NumField() {
			f := a.Type().Field(i)
			if skipped(f) {
				continue
			}
			if !equal(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	case reflect.String:
		return a.String() == b.String()
	case reflect.Bool:
		return a.Bool() == b.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return a.Int() == b.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return a.Uint() == b.Uint()
	default:
		return false
	}
}

// skipped are the fields equal leaves out.
func skipped(f reflect.StructField) bool {
	switch f.Type {
	case posType, commentType, commentsType:
		return true
	case identsType:
		return f.Name == "Unresolved"
	}
	// The parser's resolution of names (ast.Object, ast.Scope), by name:
	// both types are deprecated.
	t := f.Type.String()
	return t == "*ast.Object" || t == "*ast.Scope"
}
