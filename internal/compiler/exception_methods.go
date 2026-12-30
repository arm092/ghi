package compiler

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
)

func (p *program) exceptionMethods(ns *namespace, paths map[types.Object]*resultPath, valid map[*resultPath]bool, info *types.Info) map[string]*ast.FuncType {
	result := map[string]*ast.FuncType{}
	// Keep optional dispatch bridges together, after the ordinary code.
	// This prevents unrelated virtual call sites from being split by them.
	bridges := &ast.File{Name: ast.NewIdent(ns.GoName)}
	wanted := map[string]bool{}
	for _, file := range ns.Files {
		if file.Tree == nil {
			continue
		}
		ast.Inspect(file.Tree, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || !runtimeCall(info, call, "Try") || len(call.Args) != 3 {
				return true
			}
			handler, ok := call.Args[1].(*ast.FuncLit)
			if !ok || !metadataOnly(handler, info) {
				return true
			}
			body, ok := call.Args[0].(*ast.FuncLit)
			if !ok || !resultBody(body.Body.List) {
				return true
			}
			assignment, ok := body.Body.List[0].(*ast.AssignStmt)
			if !ok || len(assignment.Rhs) != 1 {
				return true
			}
			invoke, ok := assignment.Rhs[0].(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := invoke.Fun.(*ast.SelectorExpr)
			if ok {
				wanted[strings.TrimPrefix(sel.Sel.Name, "GhiM_")] = true
			}
			return true
		})
	}
	for _, file := range ns.Files {
		for _, c := range file.Unit.Classes {
			if c.Interface || c.TypeParams != nil {
				continue
			}
			for _, m := range c.allMethods() {
				if !wanted[m.Name] || m.Static || m.Abstract || m.MethodParams != nil || m.Owner.Namespace != ns {
					continue
				}
				path := paths[info.Defs[m.Node.Name]]
				if !valid[path] {
					continue
				}
				// The bridge file must not depend on imports from the class file.
				simple := true
				for _, field := range m.Node.Type.Params.List[1:] {
					id, ok := field.Type.(*ast.Ident)
					if !ok || info.Uses[id] == nil || info.Uses[id].Pkg() != nil {
						simple = false
						break
					}
					if _, ok := info.TypeOf(id).(*types.Basic); !ok {
						simple = false
						break
					}
				}
				if !simple {
					continue
				}
				params := p.parameters(m, c.File, ns, c)
				returns := p.results(m, c.File, ns, c)
				returns = strings.TrimSpace(returns)
				returns = strings.Trim(returns, "() ")
				args := argumentNames(m)
				if args != "" {
					args = ", " + args
				}
				name := "GhiFast_" + m.Name
				source := fmt.Sprintf("package %s\nfunc (this *ghiData_%s) %s(%s) (%s,Exception) {return %s(this%s)}", ns.GoName, c.Name, name, params, returns, path.name(), args)
				tree, err := parser.ParseFile(p.Fset, "exception-method", source, parser.SkipObjectResolution)
				if err != nil {
					continue
				}
				path.emit()
				method := tree.Decls[0].(*ast.FuncDecl)
				bridges.Decls = append(bridges.Decls, method)
				// Only matching method signatures can use this bridge. Native types
				// and imported Ghi implementations simply fail the optional assertion.
				result["GhiM_"+m.Name] = method.Type
			}
		}
	}
	if len(bridges.Decls) != 0 {
		ns.Files = append(ns.Files, &sourceFile{Tree: bridges, Path: ns.Dir + "/ghi_bridges", Unit: &unit{Native: true}, Bridges: true})
	}
	return result
}

func (p *program) dynamicExceptionCall(call, original *ast.CallExpr, methods map[string]*ast.FuncType, info *types.Info) (*ast.IfStmt, *ast.CallExpr) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil, nil
	}
	ft := methods[sel.Sel.Name]
	if ft == nil {
		return nil, nil
	}
	// Restrict this first bridge to simple receivers with an identical source
	// signature. Evaluating the receiver once also preserves nil dispatch.
	receiver, ok := sel.X.(*ast.Ident)
	if !ok {
		return nil, nil
	}
	sig, ok := info.TypeOf(call.Fun).(*types.Signature)
	if !ok || sig.Results().Len() != 1 || sig.Params().Len() != len(ft.Params.List) {
		return nil, nil
	}
	// Reuse the receiver interface's own declaration type so imports and
	// parameter aliases remain those at this call site.
	selection := info.Selections[sel]
	if selection == nil {
		return nil, nil
	}
	for i, param := range ft.Params.List {
		if expressionText(param.Type) != types.TypeString(sig.Params().At(i).Type(), nil) {
			return nil, nil
		}
	}
	if expressionText(ft.Results.List[0].Type) != types.TypeString(sig.Results().At(0).Type(), nil) {
		return nil, nil
	}
	fast := "GhiFast_" + strings.TrimPrefix(sel.Sel.Name, "GhiM_")
	copy := cloneSpecializationNode(ft, map[ast.Node]ast.Node{}).(*ast.FuncType)
	iface := &ast.InterfaceType{Methods: &ast.FieldList{List: []*ast.Field{{Names: []*ast.Ident{ast.NewIdent(fast)}, Type: copy}}}}
	assertion := &ast.TypeAssertExpr{X: receiver, Type: iface}
	init := &ast.AssignStmt{Tok: token.DEFINE, Lhs: []ast.Expr{ast.NewIdent("ghi_fast"), ast.NewIdent("ghi_supported")}, Rhs: []ast.Expr{assertion}}
	next := &ast.CallExpr{Fun: &ast.SelectorExpr{X: ast.NewIdent("ghi_fast"), Sel: ast.NewIdent(fast)}, Args: call.Args, Ellipsis: call.Ellipsis}
	fallback := cloneSpecializationNode(original, map[ast.Node]ast.Node{}).(*ast.CallExpr)
	dispatch := &ast.IfStmt{Init: init, Cond: ast.NewIdent("ghi_supported"), Body: &ast.BlockStmt{}, Else: &ast.BlockStmt{List: []ast.Stmt{&ast.ExprStmt{X: fallback}}}}
	return dispatch, next
}
