package compiler

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const generatedModule = "ghi.generated"

func (p *program) resolveImports() error {
	for _, ns := range p.Ordered {
		for _, file := range ns.Files {
			for _, spec := range file.Tree.Imports {
				path, err := strconv.Unquote(spec.Path.Value)
				if err != nil {
					return err
				}
				if strings.HasPrefix(path, "go:") {
					path = strings.TrimPrefix(path, "go:")
					if path == "" {
						return fmt.Errorf("%s: empty Go import", p.Fset.Position(spec.Pos()))
					}
				} else {
					imported, ok := p.Namespaces[path]
					if !ok {
						return fmt.Errorf("%s: unknown namespace %q; use go: for Go packages", p.Fset.Position(spec.Pos()), path)
					}
					if imported.Name == "main" {
						return fmt.Errorf("%s: importing the entry namespace main is not allowed", p.Fset.Position(spec.Pos()))
					}
					if p.TestNamespaces[imported.Name] && !p.TestNamespaces[ns.Name] {
						return fmt.Errorf("%s: production namespaces cannot import test namespaces", p.Fset.Position(spec.Pos()))
					}
					ns.Imports = append(ns.Imports, path)
					path = generatedModule + "/" + strings.ReplaceAll(imported.Name, ".", "/")
				}
				spec.Path.Value = strconv.Quote(path)
			}
		}
	}
	state := map[string]int{}
	var visit func(string) error
	visit = func(name string) error {
		if state[name] == 1 {
			return fmt.Errorf("namespace import cycle involving %s", name)
		}
		if state[name] == 2 {
			return nil
		}
		state[name] = 1
		for _, dependency := range p.Namespaces[name].Imports {
			if err := visit(dependency); err != nil {
				return err
			}
		}
		state[name] = 2
		return nil
	}
	for _, ns := range p.Ordered {
		if err := visit(ns.Name); err != nil {
			return err
		}
	}
	return nil
}

func (p *program) prepareGeneration(ctx context.Context, dir, goPath string) error {
	if err := p.addTesting(); err != nil {
		return err
	}
	if err := p.addRuntime(); err != nil {
		return err
	}
	if err := p.bindTypeImports(); err != nil {
		return err
	}
	if err := p.bindNamespaceAccess(); err != nil {
		return err
	}
	if err := p.bindEnums(); err != nil {
		return err
	}
	if err := p.resolveImports(); err != nil {
		return err
	}
	if err := p.stageDependencies(ctx, dir, goPath); err != nil {
		return err
	}
	return nil
}

func (p *program) generate(ctx context.Context, dir, goPath string) error {
	origins := p.snapshotSources()
	if err := p.lower(ctx, goPath, dir); err != nil {
		return err
	}
	if ns := p.Namespaces["main"]; ns != nil {
		for _, file := range ns.Files {
			if file.Cached != nil {
				continue
			}
			if fn := file.Unit.Functions["main"]; fn != nil && fn.Node != nil && fn.Node.Body != nil {
				call, _ := parser.ParseExpr(p.runtimeSymbol("ReportPanic", file, ns) + "()")
				fn.Node.Body.List = append([]ast.Stmt{&ast.DeferStmt{Call: call.(*ast.CallExpr)}}, fn.Node.Body.List...)
			}
		}
	}
	p.rebaseSources(origins)
	// Exact names preserve user-facing stack frames for copied and static methods.
	if p.SpecializedNames == nil {
		p.SpecializedNames = map[string]string{}
	}
	for symbol, fn := range p.debugMetadata().Functions {
		if !fn.Helper && strings.Contains(symbol, ".GhiStatic_") {
			p.SpecializedNames[symbol] = fn.Name
		}
	}
	for _, file := range p.Runtime.Files {
		for _, decl := range file.Tree.Decls {
			general, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range general.Specs {
				value, ok := spec.(*ast.ValueSpec)
				if !ok || len(value.Names) != 1 || value.Names[0].Name != "specializedNames" {
					continue
				}
				literal := value.Values[0].(*ast.CompositeLit)
				names := make([]string, 0, len(p.SpecializedNames))
				for name := range p.SpecializedNames {
					names = append(names, name)
				}
				sort.Strings(names)
				for _, name := range names {
					display := p.SpecializedNames[name]
					key, _ := parser.ParseExpr(strconv.Quote(name))
					text, _ := parser.ParseExpr(strconv.Quote(display))
					literal.Elts = append(literal.Elts, &ast.KeyValueExpr{Key: key, Value: text})
				}
			}
		}
	}
	for _, ns := range p.Ordered {
		target := dir
		if ns.Name != "main" {
			target = filepath.Join(dir, filepath.FromSlash(strings.ReplaceAll(ns.Name, ".", "/")))
		}
		if err := os.MkdirAll(target, 0755); err != nil {
			return err
		}
		for index, file := range ns.Files {
			var buf bytes.Buffer
			name := fmt.Sprintf("ghi_source_%d.go", index)
			if file.Bridges {
				name = bridgeFilename
			}
			if file.Cached != nil {
				if err := os.WriteFile(filepath.Join(target, name), file.Cached, 0644); err != nil {
					return err
				}
				continue
			}
			config := printer.Config{Mode: printer.SourcePos | printer.UseSpaces | printer.TabIndent, Tabwidth: 8}
			if err := config.Fprint(&buf, p.Fset, file.Tree); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(target, name), buf.Bytes(), 0644); err != nil {
				return err
			}
		}
	}
	return nil
}
