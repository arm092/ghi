package compiler

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/types"
	"strings"
)

// Export bridges are a backend detail. Keeping source declarations unchanged
// preserves lexical bindings and avoids capturing fields/map literal keys.
func (p *program) emitNamespaceExports() error {
	for _, ns := range p.Ordered {
		for _, file := range ns.Files {
			if file.Unit.Native || file.Cached != nil {
				continue
			}
			var out strings.Builder
			file.NamespaceRefs = map[string]bool{}
			fmt.Fprintf(&out, "package %s\n", ns.GoName)
			for _, decl := range file.Unit.orderedDeclarations() {
				if decl.Name == "_" {
					continue
				}
				if ast.IsExported(decl.Name) {
					continue
				}
				name := namespaceExportName(decl.Name)
				switch decl.Kind {
				case "class", "interface", "enum", "type":
					var parameters *ast.FieldList
					if spec, ok := decl.Node.(*ast.TypeSpec); ok {
						parameters = spec.TypeParams
					}
					for _, class := range file.Unit.Classes {
						if class.Name == decl.Name {
							parameters = class.TypeParams
						}
					}
					generic := &classDecl{TypeParams: parameters}
					fmt.Fprintf(&out, "type %s%s = %s%s\n", name, generic.typeParameters(), decl.Name, generic.typeArguments())
				case "const":
					fmt.Fprintf(&out, "const %s = %s\n", name, decl.Name)
				case "var":
					if decl.Type != nil {
						fmt.Fprintf(&out, "func %s%s() *%s {return &%s}\n", namespaceRefPrefix, decl.Name, expressionText(decl.Type), decl.Name)
						file.NamespaceRefs[decl.Name] = true
					}
				case "func":
					fn := file.Unit.Functions[decl.Name]
					if fn == nil || fn.Node == nil {
						continue
					}
					if decl.Name == "init" {
						if decl.Visibility == "public" {
							return fmt.Errorf("%s:%d: namespace initializer init cannot be public", file.Path, decl.Line)
						}
						continue
					}
					generic := &classDecl{TypeParams: fn.Node.Type.TypeParams}
					args := argumentNames(fn)
					if list := fn.Node.Type.Params.List; len(list) > 0 {
						if _, ok := list[len(list)-1].Type.(*ast.Ellipsis); ok {
							args += "..."
						}
					}
					ret := ""
					if fn.Node.Type.Results.NumFields() > 0 {
						ret = "return "
					}
					fmt.Fprintf(&out, "func %s%s(%s)%s {%s%s%s(%s)}\n", name, generic.typeParameters(), p.parameters(fn, file, ns), p.results(fn, file, ns), ret, decl.Name, generic.typeArguments(), args)
				}
			}
			parsed, err := parser.ParseFile(p.Fset, file.Path+".exports", out.String(), parser.SkipObjectResolution)
			if err != nil {
				return fmt.Errorf("generate namespace exports: %w", err)
			}
			ast.Inspect(parsed, func(node ast.Node) bool {
				if call, ok := node.(*ast.CallExpr); ok {
					p.Wrapped[call] = true
				}
				return true
			})
			generated := p.Fset.File(parsed.Pos())
			for _, offset := range generated.Lines() {
				generated.AddLineColumnInfo(offset, file.Path, 1, 1)
			}
			file.Tree.Decls = append(file.Tree.Decls, parsed.Decls...)
		}
	}
	return nil
}

func (p *program) emitInferredNamespaceRefs(info *types.Info) bool {
	changed := false
	for _, ns := range p.Ordered {
		for _, file := range ns.Files {
			if file.Unit.Native || file.Cached != nil {
				continue
			}
			for _, decl := range file.Unit.orderedDeclarations() {
				if decl.Name == "_" || decl.Kind != "var" || ast.IsExported(decl.Name) || decl.Type != nil || file.NamespaceRefs[decl.Name] {
					continue
				}
				spec, ok := decl.Node.(*ast.ValueSpec)
				if !ok {
					continue
				}
				var typ types.Type
				for _, id := range spec.Names {
					if id.Name == decl.Name {
						if object := info.Defs[id]; object != nil {
							typ = object.Type()
						}
					}
				}
				if typ == nil || types.Identical(typ, types.Typ[types.Invalid]) {
					continue
				}
				qualify := func(pkg *types.Package) string {
					if pkg.Path() == namespacePath(ns) {
						return ""
					}
					return p.importAlias(nil, file, pkg.Path(), pkg.Name())
				}
				text := fmt.Sprintf("package %s\nfunc %s%s() *%s {return &%s}\n", ns.GoName, namespaceRefPrefix, decl.Name, types.TypeString(typ, qualify), decl.Name)
				parsed, err := parser.ParseFile(p.Fset, file.Path+".refs", text, parser.SkipObjectResolution)
				if err != nil {
					continue
				}
				generated := p.Fset.File(parsed.Pos())
				for _, offset := range generated.Lines() {
					generated.AddLineColumnInfo(offset, file.Path, decl.Line, 1)
				}
				file.Tree.Decls = append(file.Tree.Decls, parsed.Decls...)
				file.NamespaceRefs[decl.Name] = true
				changed = true
			}
		}
	}
	return changed
}
