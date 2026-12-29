package compiler

import (
	"fmt"
	"go/ast"
	"go/parser"
	"strconv"
)

// Validate authored namespace selectors before helper generation. The Go export
// convention is deliberately not an authority for Ghi accessibility.
func (p *program) bindNamespaceAccess() error {
	for _, ns := range p.Ordered {
		for _, file := range ns.Files {
			if file.Unit.Native {
				continue
			}
			aliases := map[string]*namespace{}
			for _, spec := range file.Tree.Imports {
				path, _ := strconv.Unquote(spec.Path.Value)
				if target := p.Namespaces[path]; target != nil {
					name := target.GoName
					if spec.Name != nil {
						name = spec.Name.Name
					}
					aliases[name] = target
				}
			}
			var failure error
			var declarationLocation string
			shadowed := map[string]bool{}
			transform := func(root ast.Node) ast.Node {
				if root == nil {
					return root
				}
				if fields, ok := root.(*ast.FieldList); ok && fields == nil {
					return root
				}
				return walkNode(root, func(node ast.Node) ast.Node {
					if failure != nil {
						return node
					}
					selector, ok := node.(*ast.SelectorExpr)
					if !ok {
						return node
					}
					var alias string
					if id, ok := selector.X.(*ast.Ident); ok && id.Obj == nil {
						alias = id.Name
					}
					// Explicit construction has the parser marker new.namespace.Type.
					if marker, ok := selector.X.(*ast.SelectorExpr); ok {
						if id, ok := marker.X.(*ast.Ident); ok && id.Name == "new" {
							alias = marker.Sel.Name
						}
					}
					target := aliases[alias]
					if target == nil || shadowed[alias] {
						return node
					}
					name := selector.Sel.Name
					decl, declarationFile := target.declaration(name)
					if decl == nil {
						return node
					}
					if target != ns && !target.publicDeclaration(name) {
						location := p.Fset.Position(selector.Pos()).String()
						if declarationLocation != "" {
							location = declarationLocation
						}
						message := fmt.Errorf("%s: %s.%s is private to namespace %s", location, target.Name, name, target.Name)
						failure = sourceDiagnostic{message.Error(), message}
						return node
					}
					if ast.IsExported(name) {
						return node
					}
					if decl.Kind == "var" {
						call := &ast.CallExpr{Fun: &ast.SelectorExpr{X: selector.X, Sel: &ast.Ident{NamePos: selector.Sel.NamePos, Name: namespaceRefPrefix + name}}}
						p.Wrapped[call] = true
						star := &ast.StarExpr{Star: selector.Pos(), X: call}
						if p.CheckedDereferences == nil {
							p.CheckedDereferences = map[*ast.StarExpr]bool{}
						}
						p.CheckedDereferences[star] = true
						p.recordStaticAnalysis(selector, star)
						return star
					}
					selector.Sel.Name = namespaceExportName(name)
					if decl.Kind == "func" {
						if fn := declarationFile.Unit.Functions[name]; fn != nil {
							p.recordAnalysisMethod(selector, fn)
						}
					}
					return node
				}, false)
			}
			transform(file.Tree)
			for _, fn := range file.Unit.Functions {
				for index, value := range fn.Defaults {
					fn.Defaults[index] = transform(value).(ast.Expr)
				}
			}
			for _, class := range file.Unit.Classes {
				shadowed = map[string]bool{}
				for _, name := range classParameterNames(class) {
					shadowed[name] = true
				}
				transform(class.TypeParams)
				name := func(value string) string {
					if value == "" {
						return value
					}
					expr, err := parser.ParseExpr(value)
					if err != nil {
						return value
					}
					// These header expressions are reparsed without the project's
					// file set. Their temporary positions are not source locations.
					declarationLocation = fmt.Sprintf("%s:%d", file.Path, class.Line)
					result := expressionText(transform(expr).(ast.Expr))
					declarationLocation = ""
					return result
				}
				class.ParentName = name(class.ParentName)
				for i, value := range class.InterfaceNames {
					class.InterfaceNames[i] = name(value)
				}
				for _, field := range class.Fields {
					field.Type = transform(field.Type).(ast.Expr)
					if field.Initial != nil {
						field.Initial = transform(field.Initial).(ast.Expr)
					}
				}
				methods := append([]*functionDecl(nil), class.Methods...)
				if class.Constructor != nil {
					methods = append(methods, class.Constructor)
				}
				for _, method := range methods {
					transform(method.Node)
					for i, value := range method.Defaults {
						method.Defaults[i] = transform(value).(ast.Expr)
					}
				}
			}
			if failure != nil {
				return failure
			}
		}
	}
	return nil
}
