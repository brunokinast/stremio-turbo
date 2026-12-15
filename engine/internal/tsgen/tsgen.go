// Package tsgen writes TypeScript types for the engine's client-facing Go
// types (internal/types), so the UI never keeps its own copy: the state
// document, its downloads and the commands' bodies. The test in this package
// compares ui/src/engine/generated.ts with a fresh generation; run it with
// UPDATE_GENERATED=1 (`mise run gen`) to rewrite the file.
package tsgen

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// Roots are the types generated, with every type they reference.
var Roots = []string{"StateSnapshot", "StatePatch", "DownloadRequest", "DownloadPatch", "ScrapeRequest", "ScrapeResult", "PlayRequest", "PlayCommand", "PlayerFacts", "AddonsRequest", "SeasonRequest", "JobRequest", "PlayErrorCode", "CastErrorCode"}

// Values are the untyped number constants generated as TypeScript consts:
// rules a client shows by (the UI's copy can't drift).
var Values = []string{"WeakSeeders"}

type pkg struct {
	types  map[string]*ast.TypeSpec
	docs   map[string]*ast.CommentGroup
	consts map[string][]string // string type → its constants' values
	values map[string]string   // untyped number constant → its literal
	vdocs  map[string]*ast.CommentGroup
}

func load(dir string) (*pkg, error) {
	p := &pkg{types: map[string]*ast.TypeSpec{}, docs: map[string]*ast.CommentGroup{}, consts: map[string][]string{}, values: map[string]string{}, vdocs: map[string]*ast.CommentGroup{}}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range g.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					p.types[s.Name.Name] = s
					doc := s.Doc
					if doc == nil && len(g.Specs) == 1 {
						doc = g.Doc
					}
					p.docs[s.Name.Name] = doc
				case *ast.ValueSpec:
					if g.Tok == token.CONST && s.Type == nil && len(s.Names) == 1 && len(s.Values) == 1 {
						if lit, ok := s.Values[0].(*ast.BasicLit); ok && (lit.Kind == token.INT || lit.Kind == token.FLOAT) {
							p.values[s.Names[0].Name] = lit.Value
							doc := s.Doc
							if doc == nil && len(g.Specs) == 1 {
								doc = g.Doc
							}
							p.vdocs[s.Names[0].Name] = doc
						}
					}
					if g.Tok != token.CONST || s.Type == nil {
						continue
					}
					id, ok := s.Type.(*ast.Ident)
					if !ok {
						continue
					}
					for _, v := range s.Values {
						if lit, ok := v.(*ast.BasicLit); ok && lit.Kind == token.STRING {
							val, _ := strconv.Unquote(lit.Value)
							p.consts[id.Name] = append(p.consts[id.Name], val)
						}
					}
				}
			}
		}
	}
	return p, nil
}

// Generate returns the TypeScript for the roots found in the Go package at
// dir.
func Generate(dir string) (string, error) {
	p, err := load(dir)
	if err != nil {
		return "", err
	}
	g := &gen{p: p, done: map[string]bool{}}
	for _, r := range Roots {
		g.need(r)
	}
	var names []string
	for n := range g.done {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("// Copyright (C) 2017-2026 Smart code 203358507\n\n")
	b.WriteString("// Generated from engine/internal/types by engine/internal/tsgen. Do not edit:\n")
	b.WriteString("// change the Go types and run `mise run gen`.\n")
	for _, n := range names {
		b.WriteString("\n")
		b.WriteString(g.out[n])
	}
	for _, v := range Values {
		lit, ok := p.values[v]
		if !ok {
			g.errs = append(g.errs, "no number constant "+v)
			continue
		}
		b.WriteString("\n" + comment(p.vdocs[v], "") + "const " + v + " = " + lit + ";\n")
	}
	b.WriteString("\nexport type { " + strings.Join(names, ", ") + " };\n")
	if len(Values) > 0 {
		b.WriteString("export { " + strings.Join(Values, ", ") + " };\n")
	}
	if len(g.errs) > 0 {
		return "", fmt.Errorf("tsgen: %s", strings.Join(g.errs, "; "))
	}
	return b.String(), nil
}

type gen struct {
	p    *pkg
	done map[string]bool
	out  map[string]string
	errs []string
}

func (g *gen) need(name string) {
	if g.done[name] {
		return
	}
	spec, ok := g.p.types[name]
	if !ok {
		g.errs = append(g.errs, "unknown type "+name)
		return
	}
	g.done[name] = true
	if g.out == nil {
		g.out = map[string]string{}
	}
	var b strings.Builder
	b.WriteString(comment(g.p.docs[name], ""))
	switch t := spec.Type.(type) {
	case *ast.StructType:
		var bases []string
		var fields strings.Builder
		for _, f := range t.Fields.List {
			if len(f.Names) == 0 { // embedded
				bases = append(bases, g.tsType(f.Type))
				continue
			}
			jsonName, omit, skip := jsonTag(f)
			if skip || !f.Names[0].IsExported() {
				continue
			}
			if jsonName == "" {
				jsonName = f.Names[0].Name
			}
			ts := g.tsType(f.Type)
			override := tag(f, "ts")
			if override != "" {
				ts = override // as written: a slice tagged "T[]" is never null
			}
			nullable := !omit && override == "" && nilable(f.Type)
			if nullable {
				ts += " | null"
			}
			doc := f.Doc
			if doc == nil {
				doc = f.Comment
			}
			fields.WriteString(comment(doc, "    "))
			opt := ""
			if omit {
				opt = "?"
			}
			fmt.Fprintf(&fields, "    %s%s: %s,\n", jsonName, opt, ts)
		}
		obj := "{\n" + fields.String() + "}"
		if len(bases) > 0 {
			obj = strings.Join(bases, " & ") + " & " + obj
		}
		fmt.Fprintf(&b, "type %s = %s;\n", name, obj)
	case *ast.Ident:
		vals := g.p.consts[name]
		if t.Name == "string" && len(vals) > 0 {
			quoted := make([]string, len(vals))
			for i, v := range vals {
				quoted[i] = "'" + v + "'"
			}
			fmt.Fprintf(&b, "type %s = %s;\n", name, strings.Join(quoted, " | "))
		} else {
			fmt.Fprintf(&b, "type %s = %s;\n", name, g.tsType(t))
		}
	default:
		fmt.Fprintf(&b, "type %s = %s;\n", name, g.tsType(spec.Type))
	}
	g.out[name] = b.String()
}

func (g *gen) tsType(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.Ident:
		switch t.Name {
		case "string":
			return "string"
		case "bool":
			return "boolean"
		case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "float32", "float64":
			return "number"
		case "any":
			return "unknown"
		}
		g.need(t.Name)
		return t.Name
	case *ast.StarExpr:
		return g.tsType(t.X)
	case *ast.ArrayType:
		inner := g.tsType(t.Elt)
		if strings.Contains(inner, " ") {
			inner = "(" + inner + ")"
		}
		return inner + "[]"
	case *ast.MapType:
		return "Record<" + g.tsType(t.Key) + ", " + g.tsType(t.Value) + ">"
	case *ast.SelectorExpr:
		if x, ok := t.X.(*ast.Ident); ok {
			switch x.Name + "." + t.Sel.Name {
			case "time.Time":
				return "string"
			case "time.Duration":
				return "number"
			case "json.RawMessage":
				return "unknown"
			}
		}
	case *ast.InterfaceType:
		return "unknown"
	}
	g.errs = append(g.errs, fmt.Sprintf("unsupported type %T", e))
	return "unknown"
}

func nilable(e ast.Expr) bool {
	switch e.(type) {
	case *ast.StarExpr, *ast.ArrayType, *ast.MapType:
		return true
	}
	return false
}

func tag(f *ast.Field, key string) string {
	if f.Tag == nil {
		return ""
	}
	raw, _ := strconv.Unquote(f.Tag.Value)
	return reflect.StructTag(raw).Get(key)
}

func jsonTag(f *ast.Field) (name string, omit, skip bool) {
	t := tag(f, "json")
	if t == "-" {
		return "", false, true
	}
	parts := strings.Split(t, ",")
	for _, o := range parts[1:] {
		if o == "omitempty" || o == "omitzero" {
			omit = true
		}
	}
	return parts[0], omit, false
}

// comment turns a Go doc comment into a // comment at indent.
func comment(cg *ast.CommentGroup, indent string) string {
	if cg == nil {
		return ""
	}
	text := strings.TrimSpace(cg.Text())
	if text == "" {
		return ""
	}
	var b strings.Builder
	for _, line := range strings.Split(text, "\n") {
		b.WriteString(strings.TrimRight(indent+"// "+line, " ") + "\n")
	}
	return b.String()
}
