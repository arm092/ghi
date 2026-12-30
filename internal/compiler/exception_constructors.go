package compiler

import (
	"go/ast"
	"go/types"
	"strings"
)

func callObject(info *types.Info, c *ast.CallExpr) types.Object {
	switch f := c.Fun.(type) {
	case *ast.Ident:
		return info.Uses[f]
	case *ast.SelectorExpr:
		return info.Uses[f.Sel]
	}
	return nil
}

// A constructor used by the result path must not throw before returning
// its fresh object. Only parent initialization and generated field writes
// are accepted. All arbitrary calls keep normal unwinding.
func (p *program) safeExceptionConstructors(info *types.Info) map[types.Object]bool {
	safe := map[*classDecl]bool{}
	for _, c := range p.classes() {
		if c.Namespace == p.Runtime && c.Name == "Exception" {
			safe[c] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for _, c := range p.classes() {
			if safe[c] || !safe[c.Parent] || c.Constructor == nil {
				continue
			}
			ok := true
			ast.Inspect(c.Constructor.Node.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.FuncLit, *ast.GoStmt, *ast.DeferStmt, *ast.AssignStmt, *ast.SendStmt:
					ok = false
				case *ast.CallExpr:
					obj := callObject(info, x)
					if obj == nil {
						ok = false
						break
					}
					name := obj.Name()
					parent := info.Defs[c.Parent.Constructor.Node.Name]
					if obj == parent {
						break
					}
					sel, yes := x.Fun.(*ast.SelectorExpr)
					if !yes || !strings.HasPrefix(name, "GhiSet_") {
						ok = false
						break
					}
					id, yes := sel.X.(*ast.Ident)
					if !yes || id.Name != "this" {
						ok = false
					}
				}
				return ok
			})
			if ok {
				safe[c] = true
				changed = true
			}
		}
	}
	result := map[types.Object]bool{}
	for c := range safe {
		for _, d := range c.File.Tree.Decls {
			if f, ok := d.(*ast.FuncDecl); ok && f.Name.Name == "GhiNew_"+c.Name {
				result[info.Defs[f.Name]] = true
			}
		}
	}
	return result
}
