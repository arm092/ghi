package compiler

import (
	"go/ast"
	"go/types"
)

// Fuse new Wrapper(value).method(...) when construction is exactly one
// promoted readonly field and the method only reads that field. No object
// identity can escape, and constructor arguments retain their evaluation order.
func (p *program) specializeTemporaryReceivers(info *types.Info) {
	if p.Coverage != nil || p.AnalyzeTypes {
		return
	}
	for _, ns := range p.Ordered {
		if p.reusedNamespace(ns) {
			continue
		}
		candidates := map[types.Object]*functionDecl{}
		for _, file := range ns.Files {
			for _, c := range file.Unit.Classes {
				if c.Interface || c.Parent != nil || len(c.Fields) != 1 || !c.Fields[0].Readonly || !c.Fields[0].Promoted || len(c.Constructor.Node.Body.List) != 1 || len(c.Constructor.Node.Type.Params.List) != 2 {
					continue
				}
				for _, m := range c.Methods {
					if m.MethodParams != nil && !m.Static {
						if obj := info.Defs[m.Node.Name]; obj != nil {
							candidates[obj] = m
						}
					}
				}
			}
		}
		if len(candidates) == 0 {
			continue
		}
		fast := map[*functionDecl]*ast.FuncDecl{}
		for _, file := range ns.Files {
			for _, decl := range file.Tree.Decls {
				ast.Inspect(decl, func(n ast.Node) bool {
					call, ok := n.(*ast.CallExpr)
					if !ok || len(call.Args) == 0 {
						return true
					}
					base, _ := genericBase(call.Fun)
					id, ok := base.(*ast.Ident)
					if !ok {
						return true
					}
					m := candidates[info.Uses[id]]
					if m == nil {
						return true
					}
					ctor, ok := call.Args[0].(*ast.CallExpr)
					if !ok || len(ctor.Args) != 1 {
						return true
					}
					base, _ = genericBase(ctor.Fun)
					name, ok := base.(*ast.Ident)
					if !ok || name.Name != "GhiNew_"+m.Owner.Name {
						return true
					}
					instance, ok := info.Instances[id]
					if !ok {
						return true
					}
					// Keep the original type specialization, even if no method argument
					// mentions one of the receiver's type parameters.
					_, args := genericBase(call.Fun)
					if len(args) < len(classParameterNames(m.Owner)) || instance.TypeArgs.Len() == 0 {
						return true
					}
					clone, done := fast[m]
					if !done {
						clone = p.directFieldMethod(m, info)
						fast[m] = clone
						if clone != nil {
							m.Owner.File.Tree.Decls = append(m.Owner.File.Tree.Decls, clone)
						}
					}
					if clone != nil {
						id.Name = clone.Name.Name
						call.Args[0] = ctor.Args[0]
					}
					return true
				})
			}
		}
	}
}

func (p *program) directFieldMethod(m *functionDecl, info *types.Info) *ast.FuncDecl {
	copies := map[ast.Node]ast.Node{}
	clone := cloneSpecializationNode(m.Node, copies).(*ast.FuncDecl)
	receiver := clone.Type.Params.List[0]
	obj := info.Defs[m.Node.Type.Params.List[0].Names[0]]
	field := m.Owner.Fields[0]
	// A field type name may be shadowed by a method type parameter.
	for _, name := range classParameterNames(&classDecl{TypeParams: m.MethodParams}) {
		shadowed := false
		ast.Inspect(field.Type, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == name {
				shadowed = true
			}
			return !shadowed
		})
		if shadowed {
			return nil
		}
	}
	if obj == nil {
		return nil
	}
	getter := fieldGet(field)
	const value = "ghi_promoted_value"
	walkNode(clone.Body, func(n ast.Node) ast.Node {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 0 {
			return n
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != getter {
			return n
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok || info.Uses[copies[id].(*ast.Ident)] != obj {
			return n
		}
		return &ast.Ident{Name: value, NamePos: id.Pos()}
	}, true)
	valid := true
	ast.Inspect(clone.Body, func(n ast.Node) bool {
		if orig, ok := copies[n].(*ast.Ident); ok && info.Uses[orig] == obj {
			valid = false
		}
		return valid
	})
	if !valid {
		return nil
	}
	receiver.Names[0].Name = value
	receiver.Type = cloneSpecializationNode(field.Type, copies).(ast.Expr)
	clone.Name.Name = "ghi_direct_" + m.Node.Name.Name
	for n, original := range copies {
		p.SourceCopies[n] = original
	}
	return clone
}
